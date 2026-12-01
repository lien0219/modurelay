package cryptorecharge

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// The two native chain ledgers share an order ID space at the API boundary.
// Online payment orders remain in their original ledger and API.
const historyOrders = `
    SELECT id,user_id,profile_id,NULL::uuid AS invoice_id,'okx'::text AS provider,'trc20'::text AS network,
        amount_cny_cents,payable_cny_cents,credit_cents,pay_units::numeric,rate,rate_updated_at,address,status,review_reason,
        created_at,expires_at,completed_at,NULL::timestamptz AS submitted_at,NULL::timestamptz AS next_check,0 AS failures,paid_deposit_id
    FROM crypto_recharge_orders
    UNION ALL
    SELECT id,user_id,profile_id,invoice_id,'coinpayments',network,amount_cny_cents,payable_cny_cents,credit_cents,pay_units,rate,rate_updated_at,
        address,status,review_reason,created_at,expires_at,completed_at,submitted_at,next_check,failures,NULL::text
    FROM crypto_recharge_merchant_orders`
const historyFrom = ` FROM (` + historyOrders + `) o`
const displayOrderStatus = `CASE WHEN o.status='pending' AND o.expires_at<=now() THEN 'expired' ELSE o.status END`
const historyColumns = `o.id::text,o.provider,o.network,o.amount_cny_cents,o.payable_cny_cents,o.credit_cents,o.pay_units,
    o.rate::text,o.rate_updated_at,` + displayOrderStatus + `,o.review_reason,o.created_at,o.expires_at,o.completed_at`
const historySort = ` ORDER BY o.created_at DESC,o.id DESC,o.provider DESC`
const chainEvidenceJoins = `
    LEFT JOIN crypto_recharge_deposits d ON d.deposit_id=o.paid_deposit_id
    LEFT JOIN crypto_recharge_merchant_receipts r ON o.provider='coinpayments' AND r.order_id=o.id AND r.network=o.network`

var ErrOrderFilter = errors.New("invalid chain order filter")
var ErrReconcileNotAvailable = errors.New("order cannot be scheduled for reconciliation")

type HistoryFilter struct {
	Page, PageSize                     int
	Status, Network, Provider, Keyword string
	UserID                             int64
	OrderID                            uuid.UUID
}

func (f HistoryFilter) validate() error {
	switch f.Status {
	case "", StatusPreparing, StatusPending, StatusConfirming, StatusCompleted, StatusExpired, StatusReview:
	default:
		return ErrOrderFilter
	}
	if f.Network != "" {
		if _, ok := networks[f.Network]; !ok {
			return ErrOrderFilter
		}
	}
	if (f.Provider != "" && f.Provider != ProviderCoinPayments && f.Provider != ProviderOKX) || f.UserID < 0 ||
		len(f.Keyword) > 254 || strings.ContainsRune(f.Keyword, 0) || f.PageSize < 1 || f.PageSize > 1000 || f.Page < 1 || f.Page > math.MaxInt/f.PageSize {
		return ErrOrderFilter
	}
	return nil
}

type historyRow struct {
	Order
	payable, credit int64
	exactUnits      decimal.Decimal
}

func (o *historyRow) fields() []any {
	return []any{&o.ID, &o.Provider, &o.Network, &o.baseCents, &o.payable, &o.credit, &o.exactUnits, &o.Rate, &o.RateUpdatedAt,
		&o.Status, &o.ReviewReason, &o.CreatedAt, &o.ExpiresAt, &o.CompletedAt}
}

func (o *historyRow) format() {
	o.AmountCNY, o.PayableCNY, o.Credit = centsText(o.baseCents), centsText(o.payable), centsText(o.credit)
	if o.exactUnits.IsPositive() {
		amount := o.exactUnits.Shift(-networks[o.Network].decimals)
		if o.Provider == ProviderOKX {
			o.PayUSDT = amount.StringFixed(2)
		} else {
			o.PayUSDT = amount.String()
		}
	}
}

func historyPage[T any](ctx context.Context, db *sql.DB, columns, from string, args []any, f HistoryFilter, scan func(rowScanner) (T, error)) ([]T, int64, error) {
	// Count and rows observe the same snapshot, including the expiry cutoff.
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = tx.Rollback() }()
	var total int64
	if err = tx.QueryRowContext(ctx, `SELECT count(*)`+from, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (f.Page - 1) * f.PageSize
	if int64(offset) >= total {
		return []T{}, total, tx.Commit()
	}
	// Append the validated integer limit/offset through bound parameters.
	paging := fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(args)+1, len(args)+2)
	rows, err := tx.QueryContext(ctx, `SELECT `+columns+from+historySort+paging, append(args, f.PageSize, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	data := make([]T, 0, f.PageSize)
	for rows.Next() {
		o, e := scan(rows)
		if e != nil {
			return nil, 0, e
		}
		data = append(data, o)
	}
	if err = rows.Err(); err != nil {
		return nil, 0, err
	}
	return data, total, tx.Commit()
}

func (s *Service) OrderHistory(ctx context.Context, user int64, f HistoryFilter) ([]Order, int64, error) {
	if user <= 0 {
		return nil, 0, ErrConfigInvalid
	}
	if err := f.validate(); err != nil {
		return nil, 0, err
	}
	from := historyFrom + ` WHERE o.user_id=$1 AND ($2='' OR (` + displayOrderStatus + `)=$2) AND ($3='' OR o.network=$3)`
	return historyPage(ctx, s.store.db, historyColumns, from, []any{user, f.Status, f.Network}, f, func(row rowScanner) (Order, error) {
		var h historyRow
		err := row.Scan(h.fields()...)
		h.format()
		return h.Order, err
	})
}

// Checkout only needs one open order and, when selected, its current snapshot.
// An active order is found even if newer terminal orders fill the history.
func (s *Service) CheckoutOrders(ctx context.Context, user int64, selected uuid.UUID) ([]Order, error) {
	if user <= 0 {
		return nil, ErrConfigInvalid
	}
	from := historyFrom + ` WHERE o.user_id=$1`
	rows, err := s.store.db.QueryContext(ctx, `WITH latest_open AS (
        SELECT o.id`+from+` AND (o.status IN ('preparing','confirming') OR (o.status='pending' AND o.expires_at>now()))`+historySort+` LIMIT 1
        ) SELECT `+historyColumns+`,o.address`+from+` AND (o.id=$2 OR o.id=(SELECT id FROM latest_open))`+historySort, user, selected)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	data := make([]Order, 0, 2)
	for rows.Next() {
		var h historyRow
		if err = rows.Scan(append(h.fields(), &h.Address)...); err != nil {
			return nil, err
		}
		h.format()
		data = append(data, h.Order)
	}
	return data, rows.Err()
}

type AdminOrder struct {
	Order
	UserID       int64        `json:"user_id"`
	Email        string       `json:"user_email,omitempty"`
	ProfileID    *uuid.UUID   `json:"profile_id,omitempty"`
	ProfileName  string       `json:"profile_name,omitempty"`
	InvoiceID    *uuid.UUID   `json:"invoice_id,omitempty"`
	TxHash       string       `json:"tx_hash,omitempty"`
	ReceivedAt   *time.Time   `json:"received_at,omitempty"`
	ReceivedUSDT string       `json:"received_usdt,omitempty"`
	NetUSDT      string       `json:"net_usdt,omitempty"`
	SubmittedAt  *time.Time   `json:"submitted_at,omitempty"`
	NextCheck    *time.Time   `json:"next_check,omitempty"`
	Failures     int          `json:"failed_checks"`
	CanReconcile bool         `json:"can_reconcile"`
	Events       []OrderEvent `json:"events,omitempty"`
}

type OrderEvent struct {
	Actor  int64     `json:"actor_id"`
	Action string    `json:"action"`
	At     time.Time `json:"created_at"`
}

// A replay starts at the authenticated lookup stage of a submitted invoice.
// Review holds require evidence outside the automatic posting workflow.
const orderCanReconcile = `o.provider='coinpayments' AND o.submitted_at IS NOT NULL AND
    (o.status IN ('preparing','pending','confirming') OR (o.status='expired' AND o.expires_at<=now()))`
const adminHistoryFrom = historyFrom + chainEvidenceJoins + ` LEFT JOIN users u ON u.id=o.user_id
    LEFT JOIN crypto_recharge_profiles p ON p.id=o.profile_id`
const adminHistoryColumns = historyColumns + `,o.user_id,COALESCE(u.email,''),o.profile_id,COALESCE(p.name,''),o.invoice_id,
    COALESCE(r.tx_hash,d.tx_id,''),COALESCE(r.received_at,d.received_at),COALESCE(r.gross_units,d.amount_units),r.net_units,
    o.submitted_at,o.next_check,o.failures,(` + orderCanReconcile + `)`

func scanAdminHistory(row rowScanner, withAddress bool) (AdminOrder, error) {
	var h historyRow
	var a AdminOrder
	var gross, net decimal.NullDecimal
	fields := append(h.fields(), &a.UserID, &a.Email, &a.ProfileID, &a.ProfileName, &a.InvoiceID, &a.TxHash, &a.ReceivedAt, &gross, &net, &a.SubmittedAt, &a.NextCheck, &a.Failures, &a.CanReconcile)
	if withAddress {
		fields = append(fields, &h.Address)
	}
	if err := row.Scan(fields...); err != nil {
		return AdminOrder{}, err
	}
	h.format()
	a.Order = h.Order
	places := networks[a.Network].decimals
	if gross.Valid {
		a.ReceivedUSDT = gross.Decimal.Shift(-places).String()
	}
	if net.Valid {
		a.NetUSDT = net.Decimal.Shift(-places).String()
	}
	return a, nil
}

func (c *Control) AdminOrderHistory(ctx context.Context, f HistoryFilter) ([]AdminOrder, int64, error) {
	f.Keyword = strings.TrimSpace(f.Keyword)
	if err := f.validate(); err != nil {
		return nil, 0, err
	}
	var exact any
	if f.OrderID != uuid.Nil {
		exact = f.OrderID
	}
	// Search known identifiers or an exact account, without wildcard scans.
	from := adminHistoryFrom + ` WHERE ($1::bigint=0 OR o.user_id=$1) AND ($2::uuid IS NULL OR o.id=$2)
        AND ($3='' OR (` + displayOrderStatus + `)=$3) AND ($4='' OR o.network=$4) AND ($5='' OR o.provider=$5)
        AND ($6='' OR o.id::text=lower($6) OR o.invoice_id::text=lower($6) OR r.tx_hash=$6 OR r.tx_hash=lower($6) AND o.network<>'solana'
        OR (o.network IN ('erc20','bep20','polygon','arbitrum') AND left(lower($6),2)='0x' AND r.tx_hash=substring(lower($6),3))
        OR lower(d.tx_id)=lower($6) OR lower(u.email)=lower($6) OR o.user_id::text=$6)`
	return historyPage(ctx, c.db, adminHistoryColumns, from, []any{f.UserID, exact, f.Status, f.Network, f.Provider, f.Keyword}, f, func(row rowScanner) (AdminOrder, error) { return scanAdminHistory(row, false) })
}

// Compatibility for existing settings clients. The order management UI uses the paginated API.
func (c *Control) AdminOrders(ctx context.Context, user int64, id uuid.UUID, status string) ([]AdminOrder, error) {
	orders, _, err := c.AdminOrderHistory(ctx, HistoryFilter{Page: 1, PageSize: 50, UserID: user, OrderID: id, Status: status})
	return orders, err
}

func (c *Control) AdminOrderDetail(ctx context.Context, id uuid.UUID) (AdminOrder, error) {
	result, err := scanAdminHistory(c.db.QueryRowContext(ctx, `SELECT `+adminHistoryColumns+`,o.address`+adminHistoryFrom+` WHERE o.id=$1`, id), true)
	if errors.Is(err, sql.ErrNoRows) {
		return AdminOrder{}, ErrNotFound
	}
	if err != nil {
		return AdminOrder{}, err
	}
	rows, err := c.db.QueryContext(ctx, `SELECT user_id,action,created_at FROM crypto_recharge_admin_events WHERE order_id=$1 ORDER BY created_at DESC,id DESC LIMIT 20`, id)
	if err != nil {
		return AdminOrder{}, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var e OrderEvent
		if err = rows.Scan(&e.Actor, &e.Action, &e.At); err != nil {
			return AdminOrder{}, err
		}
		result.Events = append(result.Events, e)
	}
	return result, rows.Err()
}

func (c *Control) ScheduleReconcile(ctx context.Context, actor int64, id uuid.UUID) error {
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var profile uuid.UUID
	err = tx.QueryRowContext(ctx, `UPDATE crypto_recharge_merchant_orders SET next_check=clock_timestamp()
        WHERE id=$1 AND submitted_at IS NOT NULL AND (status IN ('preparing','pending','confirming') OR (status='expired' AND expires_at<=now()))
        RETURNING profile_id`, id).Scan(&profile)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrReconcileNotAvailable
	}
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO crypto_recharge_admin_events(profile_id,user_id,action,order_id) VALUES($1,$2,'reconcile_requested',$3)`, profile, actor, id); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	c.signal()
	return nil
}
