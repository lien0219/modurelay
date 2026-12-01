package cryptorecharge

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
)

const orderColumns = `id::text, address, amount_cny_cents, payable_cny_cents, credit_cents, pay_units,
rate::text, rate_updated_at, status, review_reason, created_at, expires_at, completed_at, quote_id`
const orderHistoryLimit = 30

// Order contains immutable quotes and the lifecycle of a single assigned address.
// Public queries always include user_id. No provider credentials are persisted.
type Order struct {
	ID            string     `json:"id"`
	Provider      string     `json:"provider,omitempty"`
	Network       string     `json:"network"`
	Address       string     `json:"address"`
	AmountCNY     string     `json:"amount_cny"`
	PayableCNY    string     `json:"payable_cny"`
	Credit        string     `json:"credit"`
	PayUSDT       string     `json:"pay_usdt"`
	Rate          string     `json:"rate"`
	RateUpdatedAt time.Time  `json:"rate_updated_at"`
	Status        string     `json:"status"`
	ReviewReason  string     `json:"review_reason,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	ExpiresAt     time.Time  `json:"expires_at"`
	CompletedAt   *time.Time `json:"completed_at,omitempty"`
	PayUnits      int64      `json:"-"`
	quoteID       string
	baseCents     int64
}

type rowScanner interface{ Scan(...any) error }

type runtimeState struct {
	rate      marketRate
	pool      string
	minUnits  int64
	lastCheck sql.NullTime
}

const gateMaxAge = 90 * time.Second

func (s runtimeState) ready(pool string, now time.Time) bool {
	return pool != "" && s.pool == pool && s.minUnits > 0 && s.lastCheck.Valid &&
		!s.lastCheck.Time.After(now.Add(30*time.Second)) && now.Before(s.lastCheck.Time.Add(gateMaxAge))
}

const EnabledSettingKey = "crypto_recharge_enabled"

// ResolveEnabledSetting gives an explicit admin value priority over the
// startup config. Missing or invalid settings fail closed.
func ResolveEnabledSetting(raw string, configured bool) bool {
	return raw == "true" || (raw == "inherit" && configured)
}

type store struct {
	db              *sql.DB
	enabledByConfig bool
	profileID       uuid.NullUUID
}

func (s store) checkoutEnabled(ctx context.Context, q queryRower, lock bool) (bool, error) {
	const value = `SELECT value FROM settings WHERE key=`
	clause := ""
	if lock {
		clause = " FOR SHARE"
	}
	query := "SELECT (" + value + "$1" + clause + "), (" + value + "$2" + clause + ")"
	var entry, balanceDisabled sql.NullString
	if err := q.QueryRowContext(ctx, query, EnabledSettingKey, payment.BalancePayDisabledSettingKey).Scan(&entry, &balanceDisabled); err != nil {
		return false, err
	}
	return ResolveEnabledSetting(entry.String, s.enabledByConfig) && balanceDisabled.String != "true", nil
}

func (s store) enabled(ctx context.Context) (bool, error) {
	return s.checkoutEnabled(ctx, s.db, false)
}

func scanOrder(row rowScanner) (Order, error) {
	o := Order{Provider: ProviderOKX, Network: tronNetwork}
	var paidCents, creditCents int64
	var completed sql.NullTime
	err := row.Scan(&o.ID, &o.Address, &o.baseCents, &paidCents, &creditCents, &o.PayUnits, &o.Rate, &o.RateUpdatedAt,
		&o.Status, &o.ReviewReason, &o.CreatedAt, &o.ExpiresAt, &completed, &o.quoteID)
	if errors.Is(err, sql.ErrNoRows) {
		return Order{}, ErrNotFound
	}
	if err != nil {
		return Order{}, err
	}
	o.AmountCNY, o.PayableCNY, o.Credit, o.PayUSDT = centsText(o.baseCents), centsText(paidCents), centsText(creditCents), usdtText(o.PayUnits)
	if completed.Valid {
		o.CompletedAt = &completed.Time
	}
	return o, nil
}

func (s store) runtime(ctx context.Context) (runtimeState, error) {
	return scanRuntime(s.db.QueryRowContext(ctx, `SELECT rate::text, rate_updated_at, verified_pool, min_deposit_units, checked_at FROM crypto_recharge_runtime WHERE id=1`))
}

func scanRuntime(row rowScanner) (runtimeState, error) {
	var state runtimeState
	var rate sql.NullString
	var updated sql.NullTime
	if err := row.Scan(&rate, &updated, &state.pool, &state.minUnits, &state.lastCheck); err != nil {
		return state, err
	}
	if rate.Valid && updated.Valid {
		value, err := decimal.NewFromString(rate.String)
		if err != nil {
			return state, err
		}
		state.rate = marketRate{Rate: value, UpdatedAt: updated.Time}
	}
	return state, nil
}

func (s store) saveRate(ctx context.Context, r marketRate) error {
	_, err := s.db.ExecContext(ctx, `UPDATE crypto_recharge_runtime SET rate=$1::numeric, rate_updated_at=$2
        WHERE id=1 AND (rate_updated_at IS NULL OR rate_updated_at <= $2)`, r.Rate.String(), r.UpdatedAt)
	return err
}

func (s store) saveGate(ctx context.Context, pool string, minUnits int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE crypto_recharge_runtime SET verified_pool=$1, min_deposit_units=$2, checked_at=clock_timestamp() WHERE id=1`, pool, minUnits)
	return err
}

func (s store) hasAddress(ctx context.Context, pool []string) (bool, error) {
	var found bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM unnest($1::text[]) AS pool(address)
        WHERE NOT EXISTS (SELECT 1 FROM crypto_recharge_orders o WHERE o.address=pool.address)
          AND NOT EXISTS (SELECT 1 FROM crypto_recharge_deposits d WHERE d.address=pool.address)
          AND NOT EXISTS (SELECT 1 FROM crypto_recharge_merchant_orders m WHERE m.address=pool.address))`, pq.Array(pool)).Scan(&found)
	return found, err
}

func (s store) userOrders(ctx context.Context, userID int64) ([]Order, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+orderColumns+` FROM crypto_recharge_orders WHERE user_id=$1 ORDER BY created_at DESC LIMIT $2`, userID, orderHistoryLimit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	result := make([]Order, 0)
	for rows.Next() {
		order, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, order)
	}
	return result, rows.Err()
}

func (s store) userOrder(ctx context.Context, userID int64, id uuid.UUID) (Order, error) {
	return scanOrder(s.db.QueryRowContext(ctx, `SELECT `+orderColumns+` FROM crypto_recharge_orders WHERE user_id=$1 AND id=$2`, userID, id))
}

func (s store) existingRequest(ctx context.Context, userID int64, requestID uuid.UUID, quoteID string, base int64) (Order, error) {
	return matchExistingRequest(s.db.QueryRowContext(ctx, `SELECT `+orderColumns+` FROM crypto_recharge_orders WHERE user_id=$1 AND request_id=$2`, userID, requestID), quoteID, base)
}

func matchExistingRequest(row rowScanner, quoteID string, base int64) (Order, error) {
	order, err := scanOrder(row)
	if err != nil {
		return Order{}, err
	}
	if order.quoteID != quoteID || order.baseCents != base {
		return Order{}, ErrIdempotencyConflict
	}
	return order, nil
}

func (s store) create(ctx context.Context, userID int64, requestID uuid.UUID, quoteID string, base int64, terms PricingTerms, pool []string, poolHash string, managed ...profile) (Order, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Order{}, err
	}
	defer func() { _ = tx.Rollback() }()

	// Serialize all order creation attempts for this user, not just the exact
	// idempotency key. Settlement also takes the user lock first.
	var userStatus string
	err = tx.QueryRowContext(ctx, `SELECT status FROM users WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, userID).Scan(&userStatus)
	if errors.Is(err, sql.ErrNoRows) {
		return Order{}, ErrDisabled
	}
	if err != nil {
		return Order{}, err
	}
	existing, err := matchExistingRequest(tx.QueryRowContext(ctx, `SELECT `+orderColumns+` FROM crypto_recharge_orders WHERE user_id=$1 AND request_id=$2`, userID, requestID), quoteID, base)
	if !errors.Is(err, ErrNotFound) {
		return existing, err
	}
	if userStatus != "active" {
		return Order{}, ErrDisabled
	}

	// Serialize new order publication with the admin settings write. A quote
	// or a readiness check made before the switch closed cannot open an order.
	enabled, err := s.checkoutEnabled(ctx, tx, true)
	if err != nil {
		return Order{}, err
	}
	if !enabled {
		return Order{}, ErrDisabled
	}

	var now time.Time
	if err := tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return Order{}, err
	}
	var p profile
	if len(managed) != 0 {
		p, err = lockAdmission(ctx, tx, managed[0].ID, userID, now)
		if err != nil {
			return Order{}, err
		}
		if p.Provider != ProviderOKX {
			return Order{}, ErrQuoteChanged
		}
		existing, err = merchantRequest(ctx, tx, userID, requestID, quoteID, base)
		if !errors.Is(err, ErrNotFound) {
			return existing, err
		}
		if err = checkManagedLimits(ctx, tx, p, userID, now, terms.PayableCents); err != nil {
			return Order{}, err
		}
	}
	state, err := scanRuntime(tx.QueryRowContext(ctx, `SELECT rate::text, rate_updated_at, verified_pool, min_deposit_units, checked_at FROM crypto_recharge_runtime WHERE id=1`))
	if err != nil {
		return Order{}, err
	}
	var quote Quote
	if p.ID != uuid.Nil {
		quote, err = profileQuote(userID, base, terms, state.rate, p, networks[tronNetwork], now)
	} else {
		if !state.ready(poolHash, now) {
			return Order{}, ErrNotReady
		}
		quote, err = makeQuote(userID, base, terms, state.rate, state.minUnits, now)
	}
	if err != nil {
		return Order{}, err
	}
	if quoteID != quote.ID {
		return Order{}, ErrQuoteChanged
	}

	var active bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM crypto_recharge_orders WHERE user_id=$1 AND
        ((status='pending' AND expires_at>$2) OR status='confirming'))`, userID, now).Scan(&active)
	if err != nil {
		return Order{}, err
	}
	if active {
		return Order{}, ErrActiveOrder
	}

	for _, address := range pool {
		// A merchant invoice and an OKX order cannot issue the same address.
		if err := lockAddress(ctx, tx, address); err != nil {
			return Order{}, err
		}
		o, err := scanOrder(tx.QueryRowContext(ctx, `INSERT INTO crypto_recharge_orders
            (id,user_id,request_id,quote_id,amount_cny_cents,payable_cny_cents,credit_cents,pay_units,rate,rate_updated_at,address,status,created_at,expires_at,profile_id)
            SELECT $1,$2,$3,$4,$5,$6,$7,$8,$9::numeric,$10,$11,'pending',$12,$13,$14
            WHERE NOT EXISTS (SELECT 1 FROM crypto_recharge_deposits WHERE address=$11 UNION ALL SELECT 1 FROM crypto_recharge_merchant_orders WHERE address=$11)
            ON CONFLICT (address) DO NOTHING RETURNING `+orderColumns,
			uuid.New(), userID, requestID, quoteID, base, terms.PayableCents, terms.CreditCents, quote.PayUnits, quote.Rate, quote.RateUpdatedAt, address, now, now.Add(orderTTL), uuid.NullUUID{UUID: p.ID, Valid: p.ID != uuid.Nil}))
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return Order{}, err
		}
		if err := tx.Commit(); err != nil {
			return Order{}, err
		}
		return o, nil
	}
	return Order{}, ErrAddressesFull
}

const okxPreOrderOverlap = 15 * time.Minute

func (s store) trackedAddresses(ctx context.Context, pool []string, poolSince, now time.Time) (map[string]bool, time.Time, error) {
	result := make(map[string]bool)
	for _, address := range pool {
		result[address] = true
	}
	unused := len(result)
	since := now
	rows, err := s.db.QueryContext(ctx, `SELECT address,created_at,status FROM crypto_recharge_orders WHERE profile_id IS NOT DISTINCT FROM $1::uuid`, s.profileID)
	if err != nil {
		return nil, time.Time{}, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var address, status string
		var created time.Time
		if err := rows.Scan(&address, &created, &status); err != nil {
			return nil, time.Time{}, err
		}
		if result[address] {
			unused-- // Orders have unique addresses.
		}
		result[address] = true
		if status != StatusCompleted && created.Before(since) {
			since = created
		}
	}
	// Completed orders still receive new duplicate/late evidence. Their
	// original allocation date does not define the initial scan window.
	if unused > 0 {
		if poolSince.IsZero() {
			return result, time.Time{}, rows.Err() // Unverified legacy pool.
		}
		if poolSince.Before(since) {
			since = poolSince
		}
	}
	return result, since.Add(-okxPreOrderOverlap), rows.Err()
}

func (s store) recordDeposits(ctx context.Context, deposits []deposit) error {
	if len(deposits) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := recordOKXDeposits(ctx, tx, deposits); err != nil {
		return err
	}
	return tx.Commit()
}

func recordOKXDeposits(ctx context.Context, tx *sql.Tx, deposits []deposit) error {
	for _, d := range deposits {
		result, err := tx.ExecContext(ctx, `INSERT INTO crypto_recharge_deposits AS previous
            (deposit_id,address,tx_id,amount_units,provider_state,received_at) VALUES ($1,$2,$3,$4,$5,$6)
            ON CONFLICT (deposit_id) DO UPDATE SET provider_state=excluded.provider_state, observed_at=now()
            WHERE previous.address=excluded.address AND previous.tx_id=excluded.tx_id
              AND previous.amount_units=excluded.amount_units AND previous.received_at=excluded.received_at`, d.ID, d.Address, d.TxID, d.Units, d.State, d.Time)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return errProviderData
		}
	}
	return nil
}

func (s store) expire(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `UPDATE crypto_recharge_orders SET status='expired' WHERE status='pending' AND expires_at<=clock_timestamp()`)
	return err
}

type settlementCandidate struct {
	orderID string
	userID  int64
}

func (s store) candidates(ctx context.Context) ([]settlementCandidate, error) {
	// Completed orders can only get a review note for duplicate money, never
	// another credit. A manual review is sticky; it is never auto-released.
	rows, err := s.db.QueryContext(ctx, `SELECT o.id::text,o.user_id FROM crypto_recharge_orders o
        WHERE o.profile_id IS NOT DISTINCT FROM $1::uuid AND ((o.status IN ('pending','confirming','expired') AND EXISTS
            (SELECT 1 FROM crypto_recharge_deposits d WHERE d.address=o.address AND (o.status <> 'confirming' OR d.provider_state NOT IN ('0','1'))))
            OR (o.status='confirming' AND 1 < (SELECT COUNT(*) FROM crypto_recharge_deposits d WHERE d.address=o.address))
            OR (o.status='completed' AND o.review_reason='' AND EXISTS
                (SELECT 1 FROM crypto_recharge_deposits d WHERE d.address=o.address AND d.deposit_id<>o.paid_deposit_id)))
        ORDER BY o.created_at LIMIT 100`, s.profileID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var result []settlementCandidate
	for rows.Next() {
		var c settlementCandidate
		if err := rows.Scan(&c.orderID, &c.userID); err != nil {
			return nil, err
		}
		result = append(result, c)
	}
	return result, rows.Err()
}

func (s store) settle(ctx context.Context, c settlementCandidate) (credited bool, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	var active bool
	err = tx.QueryRowContext(ctx, `SELECT (status='active' AND deleted_at IS NULL) FROM users WHERE id=$1 FOR UPDATE`, c.userID).Scan(&active)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	o, err := scanOrder(tx.QueryRowContext(ctx, `SELECT `+orderColumns+` FROM crypto_recharge_orders WHERE id=$1 AND user_id=$2 AND profile_id IS NOT DISTINCT FROM $3::uuid FOR UPDATE`, c.orderID, c.userID, s.profileID))
	if err != nil {
		return false, err
	}
	if o.Status == StatusReview {
		return false, nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT deposit_id,amount_units,provider_state,received_at,tx_id FROM crypto_recharge_deposits
        WHERE address=$1 ORDER BY received_at,deposit_id LIMIT 2`, o.Address)
	if err != nil {
		return false, err
	}
	var items []deposit
	for rows.Next() {
		var d deposit
		if err := rows.Scan(&d.ID, &d.Units, &d.State, &d.Time, &d.TxID); err != nil {
			_ = rows.Close()
			return false, err
		}
		items = append(items, d)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return false, err
	}
	_ = rows.Close()

	if o.Status == StatusCompleted {
		if len(items) < 2 {
			return false, nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE crypto_recharge_orders SET review_reason='additional_receipt' WHERE id=$1`, o.ID); err != nil {
			return false, err
		}
		return false, tx.Commit()
	}
	next, reason := decideDeposit(o, items)
	if next == StatusCompleted && !active {
		next, reason = StatusReview, "user_unavailable"
	}
	if next == StatusCompleted && !txIDPattern.MatchString(items[0].TxID) {
		next, reason = StatusReview, "invalid_receipt_reference"
	}
	if next == StatusCompleted {
		if err = lockReceipt(ctx, tx, items[0].TxID); err != nil {
			return false, err
		}
		var claimed bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM crypto_recharge_merchant_receipts WHERE network='trc20' AND tx_hash=lower($1))`, items[0].TxID).Scan(&claimed); err != nil {
			return false, err
		}
		if claimed {
			next, reason = StatusReview, "receipt_already_claimed"
		}
	}
	if next != StatusCompleted {
		if next == o.Status {
			return false, nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE crypto_recharge_orders SET status=$2,review_reason=$3 WHERE id=$1`, o.ID, next, reason); err != nil {
			return false, err
		}
		return false, tx.Commit()
	}

	// The unique paid_deposit_id and the locked order guard the credit
	// against retries. The balance and audit receipt commit together.
	// Keep legacy recharge aggregates untouched: cryptocurrency totals
	// come from the independent completed-order ledger.
	if _, err := tx.ExecContext(ctx, `UPDATE crypto_recharge_orders SET status='completed', paid_deposit_id=$2, completed_at=clock_timestamp() WHERE id=$1`, o.ID, items[0].ID); err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, `UPDATE users u SET balance=u.balance+o.credit_cents::numeric/100,updated_at=now()
        FROM crypto_recharge_orders o WHERE o.id=$1 AND u.id=o.user_id`, o.ID)
	if err != nil {
		return false, err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return false, fmt.Errorf("crypto order user credit was not applied")
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}
