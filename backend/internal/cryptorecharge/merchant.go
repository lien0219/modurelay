package cryptorecharge

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
)

const merchantLateGrace = 24 * time.Hour

func (c *Control) signal() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// preflightCheckout verifies admission without requesting a market rate.
func (c *Control) preflightCheckout(ctx context.Context, repo store, p profile, mode string, user int64) (marketKey, reason string, err error) {
	switch {
	case mode == admissionOff || p.ID == uuid.Nil:
		return "", "paused", nil
	case mode == admissionPilot && !containsPilot(p.PilotUserIDs, user):
		return "", "pilot_only", nil
	case !p.fresh(c.now()):
		return "", "reconciliation_unavailable", nil
	}
	sec, err := openProfile(c.root, p, p.sealed)
	if err != nil {
		return "", "reconciliation_unavailable", nil
	}
	if p.Provider == ProviderOKX {
		ok, err := repo.hasAddress(ctx, sec.Addresses)
		if err != nil {
			return "", "", err
		}
		if !ok {
			return "", "addresses_full", nil
		}
	}
	return sec.MarketKey, "", nil
}

func (c *Control) processMerchant(ctx context.Context, repo store, m merchantOrder) error {
	id := uuid.MustParse(m.ID)
	now := c.now()
	if !m.submitted.Valid && !now.Before(m.ExpiresAt) {
		return c.updateMerchant(ctx, id, StatusExpired, "", 0)
	}
	p, err := c.profile(ctx, m.profileID)
	if err != nil {
		return err
	}
	sec, err := openProfile(c.root, p, p.sealed)
	if err != nil {
		return err
	}
	n, ok := networks[m.Network]
	if !ok || p.Provider != ProviderCoinPayments || !slices.Contains(p.Networks, m.Network) {
		return errProviderData
	}
	cp := c.cp(p, sec)
	if !m.submitted.Valid {
		email, err := c.claimSubmission(ctx, repo, id)
		switch {
		case errors.Is(err, ErrDisabled), errors.Is(err, ErrQuoteChanged):
			return c.updateMerchant(ctx, id, StatusExpired, "", 0)
		case errors.Is(err, ErrPayerEmail):
			return c.updateMerchant(ctx, id, StatusReview, "payer_email_required", 0)
		case errors.Is(err, ErrNotReady):
			return c.updateMerchant(ctx, id, StatusPreparing, "", 30)
		case errors.Is(err, ErrNotFound):
			return nil
		case err != nil:
			return err
		}
		invoice, err := cp.create(ctx, id, m.payable, email, n)
		if err != nil {
			return err
		}
		m.invoice = uuid.NullUUID{UUID: invoice, Valid: true}
		// The create response is only a candidate; authenticated invoice
		// lookup below must establish ownership before persisting the ID.
	}
	if !m.invoice.Valid {
		invoice, err := cp.recoverInvoice(ctx, id, m.CreatedAt)
		if errors.Is(err, errNoInvoice) {
			if now.After(m.CreatedAt.Add(24 * time.Hour)) {
				return c.updateMerchant(ctx, id, StatusReview, "invoice_creation_unknown", 0)
			}
			return c.updateMerchant(ctx, id, StatusPreparing, "invoice_creation_unknown", 60)
		}
		if err != nil {
			return err
		}
		m.invoice = uuid.NullUUID{UUID: invoice, Valid: true}
		// Persist a recovered identifier only after the direct GET checks its
		// ownership and terms below. Never recreate this invoice by POST.
	}
	inv, err := cp.invoice(ctx, m.invoice.UUID)
	if err != nil {
		return err
	}
	if err = validateCPInvoice(inv, sec.ClientID, id, m.invoice.UUID, m.payable, m.CreatedAt); err != nil {
		return c.updateMerchant(ctx, id, StatusReview, "invoice_mismatch", 0)
	}
	if err = c.rememberInvoice(ctx, m); err != nil {
		return err
	}
	state := strings.ToLower(inv.Status)
	if state == "cancelled" || state == "timedout" || state == "deleted" {
		if hasMerchantPayment(inv) {
			return c.updateMerchant(ctx, id, StatusReview, "terminal_invoice_with_payment", 0)
		}
		// Retain a grace window for delayed provider data even after timeout.
		delay := 0
		if now.Before(m.ExpiresAt.Add(merchantLateGrace)) {
			delay = 300
		}
		return c.updateMerchant(ctx, id, StatusExpired, "", delay)
	}
	if m.Address == "" {
		if state == "draft" && now.Before(m.ExpiresAt) && len(inv.Payments) == 0 {
			return c.updateMerchant(ctx, id, StatusPreparing, "", 15)
		}
		if state != "unpaid" || len(inv.Payments) != 1 || !now.Before(m.ExpiresAt) {
			return c.updateMerchant(ctx, id, StatusReview, "payment_instructions_unavailable", 0)
		}
		pay := inv.Payments[0]
		units, err := n.units(pay.Expected)
		address := n.address(pay.Address)
		// A merchant converts the CNY invoice independently. Require its
		// payable amount within 5% of the displayed market estimate before
		// publishing the exact address, amount and expiry for this invoice.
		if err != nil || pay.CurrencyID != n.currency || address == "" || !pay.Active || !amountNearEstimate(units.Shift(-n.decimals), m.estimate) {
			return c.updateMerchant(ctx, id, StatusReview, "payment_instructions_mismatch", 0)
		}
		exp := inv.PaymentExpiry
		if exp.IsZero() {
			exp, err = cp.expiry(ctx, m.invoice.UUID, n)
			if err != nil {
				return err
			}
		}

		if !exp.After(now) {
			return c.updateMerchant(ctx, id, StatusReview, "payment_instructions_expired", 0)
		}
		if err = c.publishInstructions(ctx, m, address, units, exp); errors.Is(err, ErrAddressesFull) {
			return c.updateMerchant(ctx, id, StatusReview, "reused_payment_address", 0)
		}
		return err
	}
	if len(inv.Payments) != 1 || n.address(inv.Payments[0].Address) != m.Address || inv.Payments[0].CurrencyID != n.currency {
		return c.updateMerchant(ctx, id, StatusReview, "invoice_mismatch", 0)
	}
	switch state {
	case "completed":
		payout, err := cp.payout(ctx, m.invoice.UUID)
		if err != nil {
			return err
		}
		// Payout details can lag an authenticated Completed invoice.
		if len(payout.Paid) == 0 || len(payout.Items) == 0 || payout.CompletedID == "" {
			if m.failures < 8 {
				return errProviderData
			}
			return c.updateMerchant(ctx, id, StatusReview, missingPayoutReason, 0)
		}
		r, err := cpSettlement(n, inv, payout, m.Address, m.units, m.CreatedAt, m.ExpiresAt)
		if err != nil || inv.Payments[0].Completed.After(now.Add(30*time.Second)) {
			return c.updateMerchant(ctx, id, StatusReview, "settlement_mismatch", 0)
		}
		return c.credit(ctx, m, r)
	case "pending", "paid", "scheduledforpayout":
		return c.updateMerchant(ctx, id, StatusConfirming, "", 30)
	case "unpaid":
		if m.Status == StatusConfirming {
			return errProviderData
		}
		if !now.Before(m.ExpiresAt) {
			if now.Before(m.ExpiresAt.Add(merchantLateGrace)) {
				return c.updateMerchant(ctx, id, StatusExpired, "", 60)
			}
			if hasMerchantPayment(inv) {
				return c.updateMerchant(ctx, id, StatusReview, "terminal_invoice_with_payment", 0)
			}
			return c.updateMerchant(ctx, id, StatusExpired, "", 0)
		}
		return c.updateMerchant(ctx, id, StatusPending, "", 15)
	default:
		return errProviderData
	}
}

func amountNearEstimate(amount decimal.Decimal, estimate int64) bool {
	return estimate > 0 && amount.GreaterThanOrEqual(decimal.New(estimate-estimate/20, -6)) &&
		amount.LessThanOrEqual(decimal.New(estimate+estimate/20, -6))
}

func hasMerchantPayment(i cpInvoice) bool {
	for _, pay := range i.Payments {
		if pay.Actual == "" {
			continue
		}
		if len(pay.Actual) > 30 || !numericText.MatchString(pay.Actual) {
			return true
		}
		amount, err := decimal.NewFromString(pay.Actual)
		if err != nil || !amount.IsZero() {
			return true
		}
	}
	return false
}

func (c *Control) updateMerchant(ctx context.Context, id uuid.UUID, status, reason string, seconds int) error {
	_, err := c.db.ExecContext(ctx, `UPDATE crypto_recharge_merchant_orders SET status=$2,review_reason=$3,failures=0,
		next_check=CASE WHEN $4::integer>0 THEN clock_timestamp()+$4::integer*interval '1 second' ELSE NULL END
		WHERE id=$1 AND status NOT IN ('completed','needs_review')`, id, status, reason, seconds)
	return err
}

func (c *Control) dueMerchant(ctx context.Context) ([]merchantOrder, error) {
	rows, err := c.db.QueryContext(ctx, `SELECT `+merchantColumns+` FROM crypto_recharge_merchant_orders
		WHERE next_check<=clock_timestamp() ORDER BY next_check,id LIMIT 16`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var result []merchantOrder
	for rows.Next() {
		m, err := scanMerchant(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, m)
	}
	return result, rows.Err()
}

func (c *Control) reconcileMerchant(ctx context.Context, s *Service, p profile, mode string) error {
	orders, err := c.dueMerchant(ctx)
	if err != nil {
		return err
	}
	for _, m := range orders {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err = c.processMerchant(ctx, s.store, m); err != nil {
			maint, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
			isolated, e := c.deferMerchant(maint, m, err)
			cancel()
			if e != nil {
				return e
			}
			if isolated {
				slog.Warn("chain recharge: missing merchant order evidence needs manual review", "order_id", m.ID)
			} else {
				slog.Warn("chain recharge: merchant lookup needs retry", "order_id", m.ID)
			}
		}
	}
	if mode != admissionOff && p.Provider == ProviderCoinPayments && (p.CheckedAt == nil || c.now().Sub(*p.CheckedAt) >= time.Minute) {
		incident, err := c.merchantIncident(ctx, p.ID)
		if err != nil {
			return err
		}
		if incident {
			_, err = c.db.ExecContext(ctx, `UPDATE crypto_recharge_profiles SET healthy=false WHERE id=$1`, p.ID)
			return err
		}
		return c.check(ctx, p)
	}
	return nil
}

func (c *Control) merchantIncident(ctx context.Context, profileID uuid.UUID) (bool, error) {
	var incident bool
	err := c.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM crypto_recharge_merchant_orders WHERE profile_id=$1 AND next_check IS NOT NULL
		AND (failures>0 OR next_check < clock_timestamp()-interval '2 minutes'
		  OR (status='preparing' AND submitted_at < clock_timestamp()-interval '2 minutes' AND invoice_id IS NULL)))`, profileID).Scan(&incident)
	return incident, err
}

const (
	missingInvoiceReason    = "invoice_not_found"
	missingPayoutReason     = "settlement_evidence_missing"
	missingEvidenceAttempts = 3
)

func (c *Control) deferMerchant(ctx context.Context, m merchantOrder, cause error) (bool, error) {
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	// Only a direct 404 for a bound, expired order can be isolated. The
	// payout endpoint is reached only after validating the Completed invoice.
	var reason string
	if m.invoice.Valid && !c.now().Before(m.ExpiresAt) {
		switch {
		case errors.Is(cause, errCPInvoiceMissing):
			reason = missingInvoiceReason
		case errors.Is(cause, errCPPayoutMissing):
			reason = missingPayoutReason
		}
	}
	var status string
	if reason != "" {
		err = tx.QueryRowContext(ctx, `UPDATE crypto_recharge_merchant_orders
			SET failures=CASE WHEN review_reason=$3 THEN LEAST(failures+1,100) ELSE 1 END,
			    status=CASE WHEN review_reason=$3 AND failures+1 >= $4 THEN 'needs_review' ELSE status END,
			    next_check=CASE WHEN review_reason=$3 AND failures+1 >= $4 THEN NULL ELSE clock_timestamp()+interval '30 seconds' END,
			    review_reason=$3
			WHERE id=$1 AND invoice_id=$2 AND next_check IS NOT NULL AND status NOT IN ('completed','needs_review')
			RETURNING status`, m.ID, m.invoice.UUID, reason, missingEvidenceAttempts).Scan(&status)
	} else {
		err = tx.QueryRowContext(ctx, `UPDATE crypto_recharge_merchant_orders
			SET failures=CASE WHEN review_reason IN ($2,$3) THEN 1 ELSE LEAST(failures+1,100) END,
			    next_check=clock_timestamp()+(CASE WHEN review_reason IN ($2,$3) THEN 15 ELSE LEAST(300,15*(1+failures)) END)*interval '1 second',
			    review_reason=CASE WHEN review_reason IN ($2,$3) THEN '' ELSE review_reason END
			WHERE id=$1 AND next_check IS NOT NULL AND status NOT IN ('completed','needs_review') RETURNING status`,
			m.ID, missingInvoiceReason, missingPayoutReason).Scan(&status)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// Clearing the single-order incident is not proof of merchant health.
	// Recovery still requires a fresh provider check and no other incidents.
	if _, err = tx.ExecContext(ctx, `UPDATE crypto_recharge_profiles SET healthy=false WHERE id=$1`, m.profileID); err != nil {
		return false, err
	}
	return status == StatusReview, tx.Commit()
}

func (c *Control) flushCredits(ctx context.Context) error {
	if c.invalidate == nil {
		return nil
	}
	rows, err := c.db.QueryContext(ctx, `SELECT order_id,user_id FROM crypto_recharge_credit_outbox WHERE next_try<=clock_timestamp() ORDER BY next_try LIMIT 32`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	type entry struct {
		id   uuid.UUID
		user int64
	}
	var due []entry
	for rows.Next() {
		var e entry
		if err = rows.Scan(&e.id, &e.user); err != nil {
			return err
		}
		due = append(due, e)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	_ = rows.Close()
	for _, e := range due {
		call, cancel := context.WithTimeout(ctx, 2*time.Second)
		err = c.invalidate(call, e.user)
		cancel()
		if err != nil {
			_, err = c.db.ExecContext(ctx, `UPDATE crypto_recharge_credit_outbox SET next_try=clock_timestamp()+interval '1 minute' WHERE order_id=$1`, e.id)
		} else {
			_, err = c.db.ExecContext(ctx, `DELETE FROM crypto_recharge_credit_outbox WHERE order_id=$1`, e.id)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (c *Control) Webhook(ctx context.Context, profileID uuid.UUID, headers http.Header, raw []byte) error {
	p, err := c.profile(ctx, profileID)
	if errors.Is(err, ErrNotFound) {
		return ErrInvalidWebhook
	}
	if err != nil {
		return err
	}
	if p.Provider != ProviderCoinPayments || p.WebhookURL == "" {
		return ErrInvalidWebhook
	}
	s, err := openProfile(c.root, p, p.sealed)
	if err != nil {
		return err
	}
	stamp := headers.Get("X-CoinPayments-Timestamp")
	t, err := time.Parse(cpTimestamp, stamp)
	if err != nil || c.now().Sub(t).Abs() > 5*time.Minute || headers.Get("X-CoinPayments-Client") != s.ClientID {
		return ErrInvalidWebhook
	}
	expected := coinPaymentsSignature(http.MethodPost, p.WebhookURL, s.ClientID, stamp, s.ClientSecret, raw)
	if !hmac.Equal([]byte(expected), []byte(headers.Get("X-CoinPayments-Signature"))) {
		return ErrInvalidWebhook
	}
	var event struct {
		Invoice struct {
			ID          string `json:"id"`
			PO          string `json:"poNumber"`
			Integration string `json:"merchantClientId"`
		} `json:"invoice"`
	}
	if json.Unmarshal(raw, &event) != nil || event.Invoice.Integration != s.ClientID {
		return ErrInvalidWebhook
	}
	order, e1 := uuid.Parse(event.Invoice.PO)
	invoice, e2 := uuid.Parse(event.Invoice.ID)
	if e1 != nil || e2 != nil || order == uuid.Nil || invoice == uuid.Nil {
		return ErrInvalidWebhook
	}
	// Coalesce wakeups for a known bound order. Callbacks cannot establish an
	// invoice association, update payment evidence, or grant a balance credit.
	digest := sha256.Sum256(raw)
	res, err := c.db.ExecContext(ctx, `WITH accepted AS (
		INSERT INTO crypto_recharge_merchant_wakes(profile_id,digest)
		SELECT $1,$4 WHERE EXISTS(SELECT 1 FROM crypto_recharge_merchant_orders
		  WHERE profile_id=$1 AND id=$2 AND invoice_id=$3 AND failures=0 AND
		  (next_check IS NOT NULL OR (status='expired' AND expires_at>clock_timestamp()-interval '7 days')))
		ON CONFLICT DO NOTHING RETURNING profile_id)
		UPDATE crypto_recharge_merchant_orders SET next_check=LEAST(next_check,clock_timestamp())
		WHERE id=$2 AND profile_id IN (SELECT profile_id FROM accepted) AND invoice_id=$3 AND failures=0
		AND status NOT IN ('completed','needs_review')`, profileID, order, invoice, digest[:])
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n > 0 {
		c.signal()
	}
	return err
}

func (c *Control) AdoptLegacyOKX(ctx context.Context, actor int64, id uuid.UUID) error {
	p, err := c.profile(ctx, id)
	if err != nil {
		return err
	}
	if p.Provider != ProviderOKX {
		return ErrConfigInvalid
	}
	sec, err := openProfile(c.root, p, p.sealed)
	if err != nil {
		return err
	}
	read, accepted, err := c.okx(p, sec).verifiedPool(ctx, sec.Addresses)
	if err != nil || !read || accepted <= 0 {
		return ErrVerificationRequired
	}
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var mode string
	if err = tx.QueryRowContext(ctx, `SELECT mode FROM crypto_recharge_admission WHERE id=1 FOR UPDATE`).Scan(&mode); err != nil {
		return err
	}
	if mode != admissionOff {
		return ErrConfigInvalid
	}
	res, err := tx.ExecContext(ctx, `UPDATE crypto_recharge_orders SET profile_id=$1 WHERE profile_id IS NULL AND address=ANY($2)`, id, pq.Array(sec.Addresses))
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO crypto_recharge_admin_events(profile_id,user_id,action) VALUES($1,$2,'legacy_okx_adopted')`, id, actor); err != nil {
		return err
	}
	return tx.Commit()
}
