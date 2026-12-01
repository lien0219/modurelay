package cryptorecharge

import (
	"cmp"
	"context"
	"database/sql"
	"slices"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
)

type ChainTotals struct {
	Orders       int64  `json:"orders"`
	ReceivedUSDT string `json:"received_usdt"`
	NetUSDT      string `json:"merchant_net_usdt"`
	CreditedUSD  string `json:"credited_usd"`
}

type DailyChainTotals struct {
	Date string `json:"date"`
	ChainTotals
}

type NetworkChainTotals struct {
	Network string `json:"network"`
	ChainTotals
}

type UserChainTotals struct {
	UserID int64  `json:"user_id"`
	Email  string `json:"email,omitempty"`
	ChainTotals
	credit decimal.Decimal
}

type Dashboard struct {
	Today    ChainTotals          `json:"today"`
	Period   ChainTotals          `json:"period"`
	Daily    []DailyChainTotals   `json:"daily"`
	Networks []NetworkChainTotals `json:"networks"`
	TopUsers []UserChainTotals    `json:"top_users"`
}

func (c *Control) Dashboard(ctx context.Context, days int, userTZ string) (Dashboard, error) {
	if days != 7 && days != 30 && days != 90 {
		return Dashboard{}, ErrOrderFilter
	}
	now := c.now()
	last := timezone.StartOfDayInUserLocation(now, userTZ)
	start := last.AddDate(0, 0, 1-days)
	// Compute local midnights in Go to handle daylight saving and avoid
	// requiring PostgreSQL and the application to share time zone data.
	labels := make([]string, days)
	starts := make([]time.Time, days)
	ends := make([]time.Time, days)
	zero := ChainTotals{ReceivedUSDT: "0", NetUSDT: "0", CreditedUSD: "0.00"}
	result := Dashboard{Period: zero, Today: zero, Daily: make([]DailyChainTotals, days), Networks: []NetworkChainTotals{}, TopUsers: []UserChainTotals{}}
	index := make(map[string]int, days)
	for i := range days {
		day := start.AddDate(0, 0, i)
		labels[i], starts[i], ends[i] = day.Format(time.DateOnly), day, day.AddDate(0, 0, 1)
		index[labels[i]] = i
		result.Daily[i] = DailyChainTotals{Date: labels[i], ChainTotals: zero}
	}
	// A settled ledger entry and its receipt are both required. Never sum
	// an estimate, a pending invoice, CNY face value, or a legacy payment.
	rows, err := c.db.QueryContext(ctx, `WITH paid AS (
        SELECT o.user_id,'trc20'::text AS network,o.completed_at,o.credit_cents,
            d.amount_units * 0.000001::numeric AS gross,0::numeric AS merchant_net
        FROM crypto_recharge_orders o JOIN crypto_recharge_deposits d ON d.deposit_id=o.paid_deposit_id
        WHERE o.status='completed' AND o.completed_at >= $4 AND o.completed_at <= $5
        UNION ALL
        SELECT o.user_id,o.network,o.completed_at,o.credit_cents,r.gross_units * p.scale,r.net_units * p.scale
        FROM crypto_recharge_merchant_orders o
        JOIN crypto_recharge_merchant_receipts r ON r.order_id=o.id AND r.network=o.network
        CROSS JOIN LATERAL (SELECT CASE WHEN o.network='bep20' THEN 0.000000000000000001::numeric ELSE 0.000001::numeric END AS scale) p
        WHERE o.status='completed' AND o.completed_at >= $4 AND o.completed_at <= $5
    ), aggregates AS (
        SELECT b.label,p.network,p.user_id,count(*) AS orders,sum(p.gross) AS received,sum(p.merchant_net) AS merchant_net,
            sum(p.credit_cents) * 0.01::numeric AS credit
        FROM paid p JOIN unnest($1::text[],$2::timestamptz[],$3::timestamptz[]) b(label,starts,ends)
            ON p.completed_at>=b.starts AND p.completed_at<b.ends
        GROUP BY GROUPING SETS ((b.label),(p.network),(p.user_id),())
    ), top_accounts AS (
        SELECT * FROM aggregates WHERE user_id IS NOT NULL ORDER BY credit DESC,user_id LIMIT 10
    ), report AS (
        SELECT * FROM aggregates WHERE user_id IS NULL UNION ALL SELECT * FROM top_accounts
    ) SELECT a.label,a.network,a.user_id,COALESCE(u.email,''),a.orders,COALESCE(a.received,0),COALESCE(a.merchant_net,0),COALESCE(a.credit,0)
    FROM report a LEFT JOIN users u ON u.id=a.user_id`, pq.Array(labels), pq.Array(starts), pq.Array(ends), start, now)
	if err != nil {
		return Dashboard{}, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var day, net sql.NullString
		var user sql.NullInt64
		var email string
		var totals ChainTotals
		var received, merchantNet, credit decimal.Decimal
		if err = rows.Scan(&day, &net, &user, &email, &totals.Orders, &received, &merchantNet, &credit); err != nil {
			return Dashboard{}, err
		}
		totals.ReceivedUSDT, totals.NetUSDT, totals.CreditedUSD = received.String(), merchantNet.String(), credit.StringFixed(2)
		switch {
		case day.Valid:
			result.Daily[index[day.String]].ChainTotals = totals
		case net.Valid:
			result.Networks = append(result.Networks, NetworkChainTotals{Network: net.String, ChainTotals: totals})
		case user.Valid:
			result.TopUsers = append(result.TopUsers, UserChainTotals{UserID: user.Int64, Email: email, ChainTotals: totals, credit: credit})
		default:
			result.Period = totals
		}
	}
	if err = rows.Err(); err != nil {
		return Dashboard{}, err
	}
	result.Today = result.Daily[days-1].ChainTotals
	slices.SortFunc(result.Networks, func(a, b NetworkChainTotals) int {
		if diff := cmp.Compare(b.Orders, a.Orders); diff != 0 {
			return diff
		}
		return cmp.Compare(a.Network, b.Network)
	})
	slices.SortFunc(result.TopUsers, func(a, b UserChainTotals) int {
		if diff := b.credit.Cmp(a.credit); diff != 0 {
			return diff
		}
		return cmp.Compare(a.UserID, b.UserID)
	})
	return result, nil
}
