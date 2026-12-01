package cryptorecharge

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"net/mail"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

const StatusPreparing = "preparing"

// The original expires_at is a preparation deadline only. Once CoinPayments
// issues instructions, retain its own payable deadline (normally 60 minutes).
const merchantMaxWindow = orderTTL + 65*time.Minute
const merchantColumns = orderColumns + `, user_id, profile_id, invoice_id, submitted_at, failures, payable_cny_cents, estimate_units,network`

type merchantOrder struct {
	Order
	userID, payable, estimate int64
	units                     decimal.Decimal
	profileID                 uuid.UUID
	invoice                   uuid.NullUUID
	submitted                 sql.NullTime
	failures                  int
}

func scanMerchant(row rowScanner) (merchantOrder, error) {
	var m merchantOrder
	var paidCents, creditCents int64
	err := row.Scan(&m.ID, &m.Address, &m.baseCents, &paidCents, &creditCents, &m.units, &m.Rate, &m.RateUpdatedAt,
		&m.Status, &m.ReviewReason, &m.CreatedAt, &m.ExpiresAt, &m.CompletedAt, &m.quoteID,
		&m.userID, &m.profileID, &m.invoice, &m.submitted, &m.failures, &m.payable, &m.estimate, &m.Network)
	if errors.Is(err, sql.ErrNoRows) {
		return m, ErrNotFound
	}
	if err != nil {
		return m, err
	}
	m.Provider = ProviderCoinPayments
	m.AmountCNY, m.PayableCNY, m.Credit = centsText(m.baseCents), centsText(paidCents), centsText(creditCents)
	if m.units.IsPositive() {
		m.PayUSDT = m.units.Shift(-networks[m.Network].decimals).String()
	}
	return m, nil
}

func (c *Control) merchantByID(ctx context.Context, id uuid.UUID) (merchantOrder, error) {
	return scanMerchant(c.db.QueryRowContext(ctx, `SELECT `+merchantColumns+` FROM crypto_recharge_merchant_orders WHERE id=$1`, id))
}

func (c *Control) merchantByUser(ctx context.Context, user int64, id uuid.UUID) (Order, error) {
	m, err := scanMerchant(c.db.QueryRowContext(ctx, `SELECT `+merchantColumns+` FROM crypto_recharge_merchant_orders WHERE id=$1 AND user_id=$2`, id, user))
	return m.Order, err
}

func (c *Control) userOrders(ctx context.Context, user int64) ([]Order, error) {
	rows, err := c.db.QueryContext(ctx, `SELECT `+merchantColumns+` FROM crypto_recharge_merchant_orders WHERE user_id=$1 ORDER BY created_at DESC LIMIT $2`, user, orderHistoryLimit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var orders []Order
	for rows.Next() {
		m, err := scanMerchant(rows)
		if err != nil {
			return nil, err
		}
		orders = append(orders, m.Order)
	}
	return orders, rows.Err()
}

type queryRower interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func merchantRequest(ctx context.Context, q queryRower, user int64, request uuid.UUID, quoteID string, base int64) (Order, error) {
	m, err := scanMerchant(q.QueryRowContext(ctx, `SELECT `+merchantColumns+` FROM crypto_recharge_merchant_orders WHERE user_id=$1 AND request_id=$2`, user, request))
	if err != nil {
		return Order{}, err
	}
	if m.quoteID != quoteID || m.baseCents != base {
		return Order{}, ErrIdempotencyConflict
	}
	return m.Order, nil
}

func profileQuote(user, base int64, terms PricingTerms, r marketRate, p profile, n paymentNetwork, now time.Time) (Quote, error) {
	if !slices.Contains(p.Networks, n.code) {
		return Quote{}, ErrNetworkUnavailable
	}
	if terms.PayableCents < p.minCents || terms.PayableCents > p.maxCents {
		return Quote{}, ErrInvalidAmount
	}
	q, err := makeQuote(user, base, terms, r, p.minUnits, now)
	if err != nil {
		return Quote{}, err
	}
	q.Provider = p.Provider
	q.Estimated = p.Provider == ProviderCoinPayments
	q.Network = n.code
	revision := p.ID.String() + ":" + q.ID
	if n.code != tronNetwork {
		revision += ":" + n.code
	}
	q.ID = fmt.Sprintf("%x", sha256.Sum256([]byte(revision)))
	return q, nil
}

func validPayerEmail(email string) bool {
	v, err := mail.ParseAddress(email)
	return err == nil && len(email) <= 254 && v.Address == email && !strings.HasSuffix(strings.ToLower(email), ".invalid")
}

func lockAdmission(ctx context.Context, tx *sql.Tx, expected uuid.UUID, user int64, now time.Time) (profile, error) {
	var a admission
	// An exclusive lock serializes cap accounting and changes to new-order
	// admission across replicas. No external IO occurs while this lock is held.
	if err := tx.QueryRowContext(ctx, `SELECT mode,profile_id FROM crypto_recharge_admission WHERE id=1 FOR UPDATE`).Scan(&a.mode, &a.profile); err != nil {
		return profile{}, err
	}
	if a.mode == admissionOff || !a.profile.Valid {
		return profile{}, ErrNotReady
	}
	if a.profile.UUID != expected {
		return profile{}, ErrQuoteChanged
	}
	p, err := scanProfile(tx.QueryRowContext(ctx, `SELECT `+profileFields+` FROM crypto_recharge_profiles WHERE id=$1 FOR SHARE`, expected))
	if err != nil {
		return profile{}, err
	}
	if !p.fresh(now) || (a.mode == admissionPilot && !containsPilot(p.PilotUserIDs, user)) {
		return profile{}, ErrNotReady
	}
	return p, nil
}

func containsPilot(ids []int64, id int64) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}

func checkManagedLimits(ctx context.Context, tx *sql.Tx, p profile, user int64, now time.Time, amount int64) error {
	var active bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM crypto_recharge_orders WHERE user_id=$1 AND ((status='pending' AND expires_at>$2) OR status='confirming')
		UNION ALL SELECT 1 FROM crypto_recharge_merchant_orders WHERE user_id=$1 AND
		((status='pending' AND expires_at>$2) OR status IN ('preparing','confirming')))`, user, now).Scan(&active)
	if err != nil {
		return err
	}
	if active {
		return ErrActiveOrder
	}
	day := now.UTC().Truncate(24 * time.Hour)
	var used int64
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(sum(payable_cny_cents),0) FROM (
		SELECT payable_cny_cents FROM crypto_recharge_merchant_orders WHERE created_at>=$1
		UNION ALL SELECT payable_cny_cents FROM crypto_recharge_orders WHERE created_at>=$1) o`, day).Scan(&used)
	if err != nil {
		return err
	}
	if amount > p.dailyCents-used {
		return ErrDailyLimit
	}
	return nil
}

func (c *Control) reserve(ctx context.Context, s store, p profile, user int64, request uuid.UUID, quoteID string, base int64, terms PricingTerms, n paymentNetwork) (Order, error) {
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return Order{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var status, email string
	err = tx.QueryRowContext(ctx, `SELECT status,email FROM users WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, user).Scan(&status, &email)
	if errors.Is(err, sql.ErrNoRows) {
		return Order{}, ErrDisabled
	}
	if err != nil {
		return Order{}, err
	}
	if status != "active" {
		return Order{}, ErrDisabled
	}
	existing, err := merchantRequest(ctx, tx, user, request, quoteID, base)
	if !errors.Is(err, ErrNotFound) {
		return matchOrderNetwork(existing, err, n.code)
	}
	existing, err = matchExistingRequest(tx.QueryRowContext(ctx, `SELECT `+orderColumns+` FROM crypto_recharge_orders WHERE user_id=$1 AND request_id=$2`, user, request), quoteID, base)
	if !errors.Is(err, ErrNotFound) {
		return matchOrderNetwork(existing, err, n.code)
	}
	if !validPayerEmail(email) {
		return Order{}, ErrPayerEmail
	}
	enabled, err := s.checkoutEnabled(ctx, tx, true)
	if err != nil {
		return Order{}, err
	}
	if !enabled {
		return Order{}, ErrDisabled
	}
	var now time.Time
	if err = tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return Order{}, err
	}
	p, err = lockAdmission(ctx, tx, p.ID, user, now)
	if err != nil {
		return Order{}, err
	}
	if p.Provider != ProviderCoinPayments {
		return Order{}, ErrQuoteChanged
	}
	state, err := scanRuntime(tx.QueryRowContext(ctx, `SELECT rate::text,rate_updated_at,verified_pool,min_deposit_units,checked_at FROM crypto_recharge_runtime WHERE id=1`))
	if err != nil {
		return Order{}, err
	}
	q, err := profileQuote(user, base, terms, state.rate, p, n, now)
	if err != nil {
		return Order{}, err
	}
	if q.ID != quoteID {
		return Order{}, ErrQuoteChanged
	}
	if err = checkManagedLimits(ctx, tx, p, user, now, terms.PayableCents); err != nil {
		return Order{}, err
	}
	m, err := scanMerchant(tx.QueryRowContext(ctx, `INSERT INTO crypto_recharge_merchant_orders
		(id,user_id,request_id,quote_id,profile_id,amount_cny_cents,payable_cny_cents,credit_cents,estimate_units,rate,rate_updated_at,status,created_at,expires_at,next_check,network)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::numeric,$11,'preparing',$12,$13,$12,$14) RETURNING `+merchantColumns,
		uuid.New(), user, request, quoteID, p.ID, base, terms.PayableCents, terms.CreditCents, q.PayUnits, q.Rate, q.RateUpdatedAt, now, now.Add(orderTTL), n.code))
	if err != nil {
		return Order{}, err
	}
	return m.Order, tx.Commit()
}

// claimSubmission commits the only permission to POST this invoice. A crash
// after the claim always recovers by authenticated lookup, never by another POST.
func (c *Control) claimSubmission(ctx context.Context, s store, id uuid.UUID) (string, error) {
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()
	m, err := scanMerchant(tx.QueryRowContext(ctx, `SELECT `+merchantColumns+` FROM crypto_recharge_merchant_orders WHERE id=$1`, id))
	if err != nil {
		return "", err
	}
	if m.submitted.Valid || m.Status != StatusPreparing {
		return "", ErrNotFound
	}
	enabled, err := s.checkoutEnabled(ctx, tx, true)
	if err != nil {
		return "", err
	}
	if !enabled {
		return "", ErrDisabled
	}
	p, err := lockAdmission(ctx, tx, m.profileID, m.userID, c.now())
	if err != nil {
		return "", err
	}
	if !slices.Contains(p.Networks, m.Network) {
		return "", ErrQuoteChanged
	}
	var email string
	err = tx.QueryRowContext(ctx, `SELECT email FROM users WHERE id=$1 AND status='active' AND deleted_at IS NULL`, m.userID).Scan(&email)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrPayerEmail
	}
	if err != nil {
		return "", err
	}
	if !validPayerEmail(email) {
		return "", ErrPayerEmail
	}
	res, err := tx.ExecContext(ctx, `UPDATE crypto_recharge_merchant_orders SET submitted_at=clock_timestamp(),next_check=clock_timestamp()+interval '15 seconds'
		WHERE id=$1 AND status='preparing' AND submitted_at IS NULL AND expires_at>clock_timestamp()`, id)
	if err != nil {
		return "", err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return "", err
	}
	if n != 1 {
		return "", ErrNotFound
	}
	return email, tx.Commit()
}

func (c *Control) rememberInvoice(ctx context.Context, m merchantOrder) error {
	res, err := c.db.ExecContext(ctx, `UPDATE crypto_recharge_merchant_orders SET invoice_id=$2
		WHERE id=$1 AND submitted_at IS NOT NULL AND (invoice_id IS NULL OR invoice_id=$2)`, m.ID, m.invoice.UUID)
	return changedOne(res, err)
}

func changedOne(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrNotReady
	}
	return nil
}

func (c *Control) publishInstructions(ctx context.Context, m merchantOrder, address string, units decimal.Decimal, expiry time.Time) error {
	if !m.invoice.Valid || address == "" || networks[m.Network].address(address) != address || !units.IsPositive() || !expiry.After(m.CreatedAt) || expiry.After(m.CreatedAt.Add(merchantMaxWindow)) {
		return errProviderData
	}
	// Reject address reuse across our two lanes. Two merchant invoices may
	// never expose the same address in this deployment.
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err = lockAddress(ctx, tx, address); err != nil {
		return err
	}
	var used bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM crypto_recharge_orders WHERE address=$1 UNION ALL
		SELECT 1 FROM crypto_recharge_deposits WHERE address=$1 UNION ALL
		SELECT 1 FROM crypto_recharge_merchant_orders WHERE address=$1 AND id<>$2)`, address, m.ID).Scan(&used); err != nil {
		return err
	}
	if used {
		return ErrAddressesFull
	}
	res, err := tx.ExecContext(ctx, `UPDATE crypto_recharge_merchant_orders SET status='pending',address=$2,pay_units=$3,expires_at=$4,failures=0,
		next_check=clock_timestamp()+interval '15 seconds' WHERE id=$1 AND status='preparing' AND invoice_id=$5 AND network=$6 AND address='' AND expires_at>clock_timestamp() AND $4>clock_timestamp()`,
		m.ID, address, units, expiry, m.invoice.UUID, m.Network)
	if err = changedOne(res, err); err != nil {
		return err
	}
	return tx.Commit()
}

func lockAddress(ctx context.Context, tx *sql.Tx, address string) error {
	_, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,198631))`, address)
	return err
}

func lockReceipt(ctx context.Context, tx *sql.Tx, hash string) error {
	_, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,198632))`, strings.ToLower(hash))
	return err
}

func (c *Control) credit(ctx context.Context, m merchantOrder, r merchantReceipt) error {
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var active bool
	err = tx.QueryRowContext(ctx, `SELECT status='active' AND deleted_at IS NULL FROM users WHERE id=$1 FOR UPDATE`, m.userID).Scan(&active)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	current, err := scanMerchant(tx.QueryRowContext(ctx, `SELECT `+merchantColumns+` FROM crypto_recharge_merchant_orders WHERE id=$1 AND user_id=$2 FOR UPDATE`, m.ID, m.userID))
	if err != nil {
		return err
	}
	if current.Status == StatusCompleted {
		return nil
	}
	if current.Status == StatusReview || current.Address == "" || !m.invoice.Valid || current.invoice != m.invoice || current.Address != m.Address ||
		current.Network != m.Network || !current.units.Equal(r.units) || r.txHash == "" || networks[m.Network].hash(r.txHash) != r.txHash || !r.net.IsPositive() || r.net.GreaterThan(r.units) || r.received.Before(current.CreatedAt) || !r.received.Before(current.ExpiresAt) {
		return errProviderData
	}
	reason := ""
	if !active {
		reason = "user_unavailable"
	}
	if active {
		if err = lockReceipt(ctx, tx, r.txHash); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO crypto_recharge_merchant_receipts(tx_hash,order_id,gross_units,net_units,received_at,network)
            SELECT $1,$2,$3,$4,$5,$6 WHERE $6!='trc20' OR NOT EXISTS(SELECT 1 FROM crypto_recharge_deposits d
              JOIN crypto_recharge_orders o ON o.paid_deposit_id=d.deposit_id WHERE lower(d.tx_id)=$1)
            ON CONFLICT(network,tx_hash) DO NOTHING`, r.txHash, m.ID, r.units, r.net, r.received, m.Network)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			reason = "receipt_already_claimed"
		}
	}
	if reason != "" {
		if _, err = tx.ExecContext(ctx, `UPDATE crypto_recharge_merchant_orders SET status='needs_review',review_reason=$2,next_check=NULL WHERE id=$1`, m.ID, reason); err != nil {
			return err
		}
		return tx.Commit()
	}
	if _, err = tx.ExecContext(ctx, `UPDATE users SET balance=balance+$2::numeric,updated_at=clock_timestamp() WHERE id=$1`, m.userID, current.Credit); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE crypto_recharge_merchant_orders SET status='completed',completed_at=clock_timestamp(),next_check=NULL WHERE id=$1`, m.ID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO crypto_recharge_credit_outbox(order_id,user_id) VALUES($1,$2)`, m.ID, m.userID); err != nil {
		return err
	}
	return tx.Commit()
}
