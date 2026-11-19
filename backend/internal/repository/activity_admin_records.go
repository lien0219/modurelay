package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/shopspring/decimal"
)

// Every used positive balance code is exactly one gross credited transaction.
// A lateral lookup supplies metadata without multiplying credits when legacy
// payment rows share a recharge code. Current order status does not undo credit.
const activityAdminCreditedRechargesSQL = `SELECT rc.id,rc.used_by AS user_id,rc.value,
 rc.used_at AS credited_at,CASE WHEN po.id IS NULL THEN 'redeem' ELSE 'platform' END AS source,
 COALESCE(po.payment_type,'') AS payment_type,
 CASE WHEN COALESCE(po.out_trade_no,'')='' THEN '' ELSE '…'||RIGHT(po.out_trade_no,6) END AS order_no
 FROM redeem_codes rc LEFT JOIN LATERAL (
 SELECT po.id,po.payment_type,po.out_trade_no FROM payment_orders po
 WHERE po.recharge_code=rc.code AND po.recharge_code<>'' AND po.user_id=rc.used_by AND po.order_type='balance'
 ORDER BY po.id ASC LIMIT 1
 ) po ON TRUE WHERE rc.status='used' AND rc.type='balance' AND rc.value>0`

func activityAdminRecordOrder(filter service.ActivityAdminRecordFilter) (string, string, error) {
	columns := map[string][2]string{
		"": {"e.created_at", "p.created_at"}, "created_at": {"e.created_at", "p.created_at"},
		"reward_amount":        {"e.reward_amount", "p.reward_amount::numeric"},
		"balance_before":       {"(e.balance_after-e.reward_amount)", "(p.balance_after::numeric-p.reward_amount::numeric)"},
		"balance_after":        {"e.balance_after", "p.balance_after::numeric"},
		"user_total_recharged": {"u.total_recharged", "p.user_total_recharged::numeric"},
		"current_balance":      {"u.balance", "p.current_balance::numeric"}, "user_id": {"e.user_id", "p.user_id"},
	}
	column, ok := columns[filter.SortBy]
	if !ok {
		return "", "", service.ErrActivityRequestInvalid
	}
	direction := "DESC"
	switch filter.SortOrder {
	case "", "desc":
	case "asc":
		direction = "ASC"
	default:
		return "", "", service.ErrActivityRequestInvalid
	}
	return column[0] + " " + direction + " NULLS LAST, e.created_at DESC, e.id DESC", column[1] + " " + direction + " NULLS LAST, p.created_at DESC, p.id DESC", nil
}

func (r *activityRepository) ListAdminRecords(ctx context.Context, filter service.ActivityAdminRecordFilter, now time.Time) (*service.ActivityAdminRecordPage, error) {
	return r.listAdminRecords(ctx, filter, 0, now)
}

func (r *activityRepository) GetAdminRecord(ctx context.Context, kind string, id int64, now time.Time) (*service.ActivityAdminRecord, error) {
	page, err := r.listAdminRecords(ctx, service.ActivityAdminRecordFilter{Kind: kind, Page: 1, PageSize: 1}, id, now)
	if err != nil {
		return nil, err
	}
	if len(page.Items) == 0 {
		return nil, service.ErrActivityNotFound
	}
	return &page.Items[0], nil
}

func (r *activityRepository) listAdminRecords(ctx context.Context, filter service.ActivityAdminRecordFilter, id int64, now time.Time) (*service.ActivityAdminRecordPage, error) {
	if filter.Kind != "lottery" && filter.Kind != "benefit" {
		return nil, service.ErrActivityRequestInvalid
	}
	if filter.Page < 1 || filter.Page > 1_000_000 || filter.PageSize < 1 || filter.PageSize > 100 {
		return nil, service.ErrActivityRequestInvalid
	}
	innerOrder, outerOrder, err := activityAdminRecordOrder(filter)
	if err != nil {
		return nil, err
	}
	table, configTable := "activity_lottery_draws", "activity_lottery_configs"
	extra := "e.prize_name, NULL::text AS claim_day"
	if filter.Kind == "benefit" {
		table, configTable = "activity_benefit_claims", "activity_benefit_configs"
		extra = "''::text AS prize_name, COALESCE(e.claim_day, (e.created_at AT TIME ZONE 'Asia/Shanghai')::date)::text AS claim_day"
	}
	args := []any{}
	bind := func(value any) string { args = append(args, value); return fmt.Sprintf("$%d", len(args)) }
	conditions := []string{"TRUE"}
	if id > 0 {
		conditions = append(conditions, "e.id = "+bind(id))
	}
	if filter.ActivityID > 0 {
		conditions = append(conditions, "e.activity_id = "+bind(filter.ActivityID))
	}
	if filter.Search != "" {
		// Search is literal text, never a SQL/ILIKE wildcard expression.
		literal := strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(filter.Search)
		pattern := bind("%" + literal + "%")
		exact := bind(filter.Search)
		conditions = append(conditions, "(u.email ILIKE "+pattern+" OR u.username ILIKE "+pattern+" OR u.id::text = "+exact+")")
	}
	if filter.StartTime != nil {
		conditions = append(conditions, "e.created_at >= "+bind(*filter.StartTime))
	}
	if filter.EndTime != nil {
		conditions = append(conditions, "e.created_at < "+bind(*filter.EndTime))
	}
	if filter.MinAmount != "" {
		conditions = append(conditions, "e.reward_amount >= "+bind(filter.MinAmount)+"::numeric")
	}
	if filter.MaxAmount != "" {
		conditions = append(conditions, "e.reward_amount <= "+bind(filter.MaxAmount)+"::numeric")
	}
	if filter.UserStatus != "" {
		conditions = append(conditions, "u.status = "+bind(filter.UserStatus))
	}
	switch filter.RewardResult {
	case "":
	case "won":
		conditions = append(conditions, "e.reward_amount > 0")
	case "zero":
		conditions = append(conditions, "e.reward_amount = 0")
	default:
		return nil, service.ErrActivityRequestInvalid
	}
	if filter.MinTotalRecharged != "" {
		conditions = append(conditions, "u.total_recharged >= "+bind(filter.MinTotalRecharged)+"::numeric")
	}
	if filter.MaxTotalRecharged != "" {
		conditions = append(conditions, "u.total_recharged <= "+bind(filter.MaxTotalRecharged)+"::numeric")
	}
	// Source filters describe the user's credited lifetime history, independently
	// of whether an individual recharge granted this particular event.
	platformMatch := "EXISTS(SELECT 1 FROM payment_orders po WHERE po.recharge_code=rc.code AND po.recharge_code<>'' AND po.user_id=rc.used_by AND po.order_type='balance')"
	credited := "SELECT 1 FROM redeem_codes rc WHERE rc.used_by=u.id AND rc.status='used' AND rc.type='balance' AND rc.value>0"
	platformExists := "EXISTS(" + credited + " AND " + platformMatch + ")"
	redeemExists := "EXISTS(" + credited + " AND NOT " + platformMatch + ")"
	switch filter.RechargeSource {
	case "":
	case "platform":
		conditions = append(conditions, platformExists)
	case "redeem":
		conditions = append(conditions, redeemExists)
	case "both":
		conditions = append(conditions, platformExists, redeemExists)
	case "none":
		conditions = append(conditions, "NOT "+platformExists, "NOT "+redeemExists)
	default:
		return nil, service.ErrActivityRequestInvalid
	}
	from := " FROM " + table + " e JOIN users u ON u.id=e.user_id JOIN activities a ON a.id=e.activity_id JOIN " + configTable + " ecfg ON ecfg.id=e.config_id WHERE " + strings.Join(conditions, " AND ")
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	page := &service.ActivityAdminRecordPage{Items: []service.ActivityAdminRecord{}, Page: filter.Page, PageSize: filter.PageSize}
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*)"+from, args...).Scan(&page.Total); err != nil {
		return nil, err
	}
	limit, offset, requestNow := bind(filter.PageSize), bind((filter.Page-1)*filter.PageSize), bind(now)
	// Go accepts "" as UTC and "Local" as the application's location. PostgreSQL
	// accepts neither name, so bind Go's Local day window (including DST) and
	// normalize the empty name in SQL without changing persisted configuration.
	localDayStart, localDayEnd := activityDayWindow(now, "Local")
	localStart, localEnd := bind(localDayStart), bind(localDayEnd)
	query := `WITH page_events AS (
 SELECT e.id, e.activity_id, e.user_id, e.reward_amount::text AS reward_amount,
 e.balance_after::text AS balance_after, e.created_at, e.request_id, ` + extra + `,
 a.slug AS activity_slug, a.title AS activity_title, ecfg.version AS config_version,
	 u.email AS user_email, COALESCE(NULLIF(BTRIM(u.username),''),NULLIF(SPLIT_PART(u.email,'@',1),''),'#'||u.id::text) AS user_name, u.status AS user_status,
 u.balance::text AS current_balance, u.total_recharged::text AS user_total_recharged
	 ` + from + ` ORDER BY ` + innerOrder + ` LIMIT ` + limit + ` OFFSET ` + offset + `
), page_users AS (SELECT DISTINCT user_id FROM page_events),
page_accounts AS (SELECT DISTINCT user_id, activity_id FROM page_events),
credited AS (
 ` + activityAdminCreditedRechargesSQL + ` AND rc.used_by IN(SELECT user_id FROM page_users)
), ranked_credits AS (
 SELECT c.*,ROW_NUMBER() OVER(PARTITION BY user_id,source ORDER BY credited_at DESC NULLS LAST,id DESC) AS credit_rank FROM credited c
), recharge AS (
 SELECT user_id, COUNT(*) FILTER(WHERE source='platform') AS platform_count,
 COALESCE(SUM(value) FILTER(WHERE source='platform'),0)::text AS platform_amount,
 COUNT(*) FILTER(WHERE source='redeem') AS redeem_count,
 COALESCE(SUM(value) FILTER(WHERE source='redeem'),0)::text AS redeem_amount,
 COALESCE(jsonb_agg(jsonb_build_object('id',id,'source',source,'amount',value::text,'credited_at',credited_at,'payment_type',payment_type,'order_no',order_no) ORDER BY credited_at DESC NULLS LAST,id DESC) FILTER(WHERE source='platform' AND credit_rank<=3),'[]'::jsonb) AS platform_preview,
 COALESCE(jsonb_agg(jsonb_build_object('id',id,'source',source,'amount',value::text,'credited_at',credited_at,'payment_type',payment_type,'order_no',order_no) ORDER BY credited_at DESC NULLS LAST,id DESC) FILTER(WHERE source='redeem' AND credit_rank<=3),'[]'::jsonb) AS redeem_preview
 FROM ranked_credits GROUP BY user_id
), lottery AS (
 SELECT p.user_id, p.activity_id, COUNT(d.id) AS used_count,
 COALESCE(SUM(d.reward_amount),0)::text AS reward_total,
 COUNT(d.id) FILTER(WHERE CASE WHEN cfg.daily_limit_timezone='Local' THEN
 d.created_at >= ` + localStart + `::timestamptz AND d.created_at < ` + localEnd + `::timestamptz
 ELSE (d.created_at AT TIME ZONE COALESCE(NULLIF(cfg.daily_limit_timezone,''),'UTC'))::date =
 (` + requestNow + `::timestamptz AT TIME ZONE COALESCE(NULLIF(cfg.daily_limit_timezone,''),'UTC'))::date END) AS drawn_today
 FROM page_accounts p JOIN activities a ON a.id=p.activity_id
 LEFT JOIN activity_lottery_configs cfg ON cfg.activity_id=a.id AND cfg.version=a.current_config_version
 LEFT JOIN activity_lottery_draws d ON d.activity_id=p.activity_id AND d.user_id=p.user_id
 GROUP BY p.user_id,p.activity_id
), benefits AS (
 SELECT p.user_id,p.activity_id,COUNT(c.id) AS claim_count,
 COALESCE(SUM(c.reward_amount),0)::text AS reward_total,
 COUNT(DISTINCT COALESCE(c.claim_day,(c.created_at AT TIME ZONE 'Asia/Shanghai')::date)) AS claim_days
 FROM page_accounts p LEFT JOIN activity_benefit_claims c ON c.activity_id=p.activity_id AND c.user_id=p.user_id
 GROUP BY p.user_id,p.activity_id
)
SELECT to_jsonb(p) || jsonb_build_object(
 'kind','` + filter.Kind + `',
 'platform_recharge_count',COALESCE(r.platform_count,0), 'platform_recharge_amount',COALESCE(r.platform_amount,'0'),
 'redeem_recharge_count',COALESCE(r.redeem_count,0), 'redeem_recharge_amount',COALESCE(r.redeem_amount,'0'),
 'platform_recharge_preview',COALESCE(r.platform_preview,'[]'::jsonb),'redeem_recharge_preview',COALESCE(r.redeem_preview,'[]'::jsonb),
 'lottery_granted_draws',COALESCE(ac.granted_draws,0), 'lottery_used_draws',COALESCE(ac.used_draws,0),
 'lottery_reward_total',COALESCE(l.reward_total,'0'),
 'benefit_claim_count',COALESCE(b.claim_count,0),'benefit_reward_total',COALESCE(b.reward_total,'0'),
 'benefit_claim_days',COALESCE(b.claim_days,0)),
 COALESCE(cfg.per_user_draw_limit,0),COALESCE(cfg.daily_draw_limit,0),COALESCE(l.drawn_today,0),cfg.id IS NOT NULL
FROM page_events p LEFT JOIN recharge r ON r.user_id=p.user_id
LEFT JOIN activity_lottery_draw_accounts ac ON ac.user_id=p.user_id AND ac.activity_id=p.activity_id
LEFT JOIN lottery l ON l.user_id=p.user_id AND l.activity_id=p.activity_id
LEFT JOIN benefits b ON b.user_id=p.user_id AND b.activity_id=p.activity_id
LEFT JOIN activities a ON a.id=p.activity_id
LEFT JOIN activity_lottery_configs cfg ON cfg.activity_id=a.id AND cfg.version=a.current_config_version
ORDER BY ` + outerOrder
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var raw []byte
		var perUser, daily, drawnToday int
		var currentLotteryConfig bool
		if err := rows.Scan(&raw, &perUser, &daily, &drawnToday, &currentLotteryConfig); err != nil {
			return nil, err
		}
		var row service.ActivityAdminRecord
		if err := json.Unmarshal(raw, &row); err != nil {
			return nil, err
		}
		if row.BalanceAfter != nil {
			after, err := decimal.NewFromString(*row.BalanceAfter)
			if err != nil {
				return nil, fmt.Errorf("activity record balance snapshot: %w", err)
			}
			reward, err := decimal.NewFromString(row.RewardAmount)
			if err != nil {
				return nil, fmt.Errorf("activity record reward amount: %w", err)
			}
			before := after.Sub(reward).String()
			row.BalanceBefore = &before
		}
		if row.PlatformRechargePreview == nil {
			row.PlatformRechargePreview = []service.ActivityAdminRecharge{}
		}
		if row.RedeemRechargePreview == nil {
			row.RedeemRechargePreview = []service.ActivityAdminRecharge{}
		}
		if currentLotteryConfig {
			row.LotteryAvailableDraws = lotteryAvailableDraws(row.LotteryGrantedDraws, row.LotteryUsedDraws, drawnToday, &service.LotteryConfig{PerUserDrawLimit: perUser, DailyDrawLimit: daily})
		}
		page.Items = append(page.Items, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return page, nil
}

func (r *activityRepository) ListAdminRecordRecharges(ctx context.Context, kind string, id int64, filter service.ActivityAdminRechargeFilter) (*service.ActivityAdminRechargePage, error) {
	if (kind != "lottery" && kind != "benefit") || id <= 0 || (filter.Source != "platform" && filter.Source != "redeem") || filter.Page < 1 || filter.Page > 1_000_000 || filter.PageSize < 1 || filter.PageSize > 100 {
		return nil, service.ErrActivityRequestInvalid
	}
	table := "activity_lottery_draws"
	if kind == "benefit" {
		table = "activity_benefit_claims"
	}
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	var userID int64
	if err := tx.QueryRowContext(ctx, "SELECT user_id FROM "+table+" WHERE id=$1", id).Scan(&userID); err != nil {
		if err == sql.ErrNoRows {
			return nil, service.ErrActivityNotFound
		}
		return nil, err
	}
	page := &service.ActivityAdminRechargePage{Items: []service.ActivityAdminRecharge{}, Page: filter.Page, PageSize: filter.PageSize}
	cte := "WITH credited AS (" + activityAdminCreditedRechargesSQL + " AND rc.used_by=$1) "
	if err := tx.QueryRowContext(ctx, cte+"SELECT COUNT(*) FROM credited WHERE source=$2", userID, filter.Source).Scan(&page.Total); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, cte+"SELECT id,source,value::text,credited_at,payment_type,order_no FROM credited WHERE source=$2 ORDER BY credited_at DESC NULLS LAST,id DESC LIMIT $3 OFFSET $4", userID, filter.Source, filter.PageSize, (filter.Page-1)*filter.PageSize)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var row service.ActivityAdminRecharge
		if err := rows.Scan(&row.ID, &row.Source, &row.Amount, &row.CreditedAt, &row.PaymentType, &row.OrderNo); err != nil {
			return nil, err
		}
		page.Items = append(page.Items, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return page, nil
}
