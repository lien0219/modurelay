//go:build integration || activity_postgres

package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestActivityAdminRecordsPostgresSourcesSortingAndRechargePagination(t *testing.T) {
	db := activityUSDPostgresDB(t, false)
	s := activityUSDLiveServices(t, db)
	s.config(t, "1", 0, 0)
	ctx := context.Background()
	now := time.Date(2026, time.November, 18, 8, 0, 0, 0, time.UTC)
	users := make([]int64, 4)
	for i := range users {
		users[i] = activityUSDUser(t, db)
	}
	for i, userID := range users {
		_, err := db.Exec(`UPDATE users SET email=$2,username=$3,status=$4,balance=$5,total_recharged=$6 WHERE id=$1`, userID,
			[]string{"both@example.test", "platform@example.test", "redemption@example.test", "none@example.test"}[i],
			[]string{"   ", "  Platform User  ", "", "No Recharge"}[i],
			[]string{"active", "disabled", "active", "active"}[i],
			[]string{"25", "12", "9", "2"}[i], []string{"44.25000003", "100", "20", "5"}[i])
		require.NoError(t, err)
	}
	credit := func(userID int64, code, amount string, creditedAt any) int64 {
		t.Helper()
		var id int64
		require.NoError(t, db.QueryRow(`INSERT INTO redeem_codes(code,type,value,status,used_by,used_at) VALUES($1,'balance',$2,'used',$3,$4) RETURNING id`, code, amount, userID, creditedAt).Scan(&id))
		return id
	}
	order := func(userID int64, code, orderType, status, orderNo string) {
		t.Helper()
		_, err := db.Exec(`INSERT INTO payment_orders(user_id,amount,pay_amount,recharge_code,order_type,status,expires_at,payment_type,out_trade_no,payment_trade_no)
 VALUES($1,999,999,$2,$3,$4,$5,'wxpay',$6,'provider-secret-transaction')`, userID, code, orderType, status, now.Add(time.Hour), orderNo)
		require.NoError(t, err)
	}
	platformIDs := make([]int64, 4)
	for i, amount := range []string{"0.00000001", "2.25", "10", "20"} {
		code := fmt.Sprintf("records-platform-%d", i)
		platformIDs[i] = credit(users[0], code, amount, now.Add(time.Duration(i-4)*time.Minute))
		status := "COMPLETED"
		if i == 3 {
			status = "REFUNDED"
		}
		order(users[0], code, "balance", status, fmt.Sprintf("merchant-private-%06d", i))
		if i == 1 {
			order(users[0], code, "balance", "PENDING", "")
		}
	}
	redeemIDs := make([]int64, 4)
	for i, amount := range []string{"0.00000002", "3", "4", "5"} {
		code := fmt.Sprintf("records-redeem-%d", i)
		var creditedAt any = now.Add(time.Duration(i-4) * time.Minute)
		if i == 0 {
			creditedAt = nil
		}
		redeemIDs[i] = credit(users[0], code, amount, creditedAt)
		if i == 2 {
			order(users[0], code, "subscription", "COMPLETED", "")
		}
		if i == 3 {
			order(users[1], code, "balance", "COMPLETED", "")
		}
	}
	credit(users[1], "records-platform-only", "100", now)
	order(users[1], "records-platform-only", "balance", "RECHARGING", "")
	credit(users[2], "records-redeem-only", "20", now)
	_, err := db.Exec(`INSERT INTO redeem_codes(code,type,value,status,used_by,used_at) VALUES
 ('records-admin-credit','admin_balance',5,'used',$1,$2),
 ('records-unused-credit','balance',100,'unused',$1,NULL),
 ('records-zero-credit','balance',0,'used',$1,$2)`, users[3], now)
	require.NoError(t, err)
	_, err = s.repo.PublishBenefitConfig(ctx, "limited-time-benefit", service.BenefitConfigInput{Currency: "USD", RewardAmount: "1", TotalStock: 100, PerUserLimit: 1})
	require.NoError(t, err)
	for _, kind := range []string{"lottery", "benefit"} {
		t.Run(kind, func(t *testing.T) {
			ids := make([]int64, 4)
			for i, userID := range users {
				reward := []string{"10", "2", "0", "0.00000001"}[i]
				var after any = []string{"35", "14", "9.1", "2.00000001"}[i]
				query := `INSERT INTO activity_lottery_draws(activity_id,config_id,prize_id,user_id,request_id,random_value,prize_name,reward_amount,balance_after,created_at)
 SELECT a.id,c.id,p.id,$1,$2,0,'Reward',$3,$4,$5 FROM activities a JOIN activity_lottery_configs c ON c.activity_id=a.id AND c.version=a.current_config_version
 JOIN activity_lottery_prizes p ON p.config_id=c.id WHERE a.slug='recharge-lottery' ORDER BY p.id LIMIT 1 RETURNING id`
				if kind == "lottery" && i == 2 {
					after = nil
				}
				if kind == "benefit" {
					if i == 2 {
						reward = "0.1"
					}
					query = `INSERT INTO activity_benefit_claims(activity_id,config_id,user_id,request_id,reward_amount,balance_after,created_at)
 SELECT a.id,c.id,$1,$2,$3,$4,$5 FROM activities a JOIN activity_benefit_configs c ON c.activity_id=a.id AND c.version=a.current_config_version WHERE a.slug='limited-time-benefit' RETURNING id`
				}
				require.NoError(t, db.QueryRow(query, userID, kind+fmt.Sprint(i), reward, after, now).Scan(&ids[i]))
			}
			filter := service.ActivityAdminRecordFilter{Kind: kind, Page: 1, PageSize: 20}
			page, err := s.repo.ListAdminRecords(ctx, filter, now)
			require.NoError(t, err)
			require.Equal(t, int64(4), page.Total)
			require.Equal(t, ids[3], page.Items[0].ID, "equal timestamps use descending event ID")
			detail, err := s.repo.GetAdminRecord(ctx, kind, ids[0], now)
			require.NoError(t, err)
			require.Equal(t, "both", detail.UserName, "blank usernames use the same email fallback as the UI")
			require.Equal(t, "25", *detail.BalanceBefore)
			require.Equal(t, int64(4), detail.PlatformRechargeCount)
			require.Equal(t, int64(4), detail.RedeemRechargeCount)
			require.True(t, decimal.RequireFromString(detail.PlatformRechargeAmount).Equal(decimal.RequireFromString("32.25000001")))
			require.True(t, decimal.RequireFromString(detail.RedeemRechargeAmount).Equal(decimal.RequireFromString("12.00000002")))
			require.Len(t, detail.PlatformRechargePreview, 3)
			require.Equal(t, platformIDs[3], detail.PlatformRechargePreview[0].ID)
			require.Equal(t, "wxpay", detail.PlatformRechargePreview[0].PaymentType)
			require.Equal(t, "…000003", detail.PlatformRechargePreview[0].OrderNo)
			require.Len(t, detail.RedeemRechargePreview, 3)
			require.Equal(t, redeemIDs[3], detail.RedeemRechargePreview[0].ID)
			raw, err := json.Marshal(detail)
			require.NoError(t, err)
			require.NotContains(t, string(raw), "records-platform-")
			require.NotContains(t, string(raw), "provider-secret")
			require.NotContains(t, string(raw), "merchant-private")
			for _, tc := range []struct {
				source string
				count  int64
			}{{"platform", 2}, {"redeem", 2}, {"both", 1}, {"none", 1}} {
				filter.RechargeSource = tc.source
				page, err = s.repo.ListAdminRecords(ctx, filter, now)
				require.NoError(t, err)
				require.Equal(t, tc.count, page.Total, tc.source)
			}
			filter.RechargeSource = "both"
			filter.UserStatus = "active"
			filter.MinTotalRecharged, filter.MaxTotalRecharged = "44", "45"
			filter.RewardResult = "won"
			page, err = s.repo.ListAdminRecords(ctx, filter, now)
			require.NoError(t, err)
			require.Equal(t, int64(1), page.Total)
			require.Equal(t, users[0], page.Items[0].UserID)
			filter = service.ActivityAdminRecordFilter{Kind: kind, Page: 1, PageSize: 20, UserStatus: "disabled"}
			page, err = s.repo.ListAdminRecords(ctx, filter, now)
			require.NoError(t, err)
			require.Equal(t, int64(1), page.Total)
			require.Equal(t, "Platform User", page.Items[0].UserName)
			filter = service.ActivityAdminRecordFilter{Kind: kind, Page: 1, PageSize: 20, RewardResult: "zero"}
			page, err = s.repo.ListAdminRecords(ctx, filter, now)
			require.NoError(t, err)
			if kind == "lottery" {
				require.Equal(t, int64(1), page.Total)
				require.Nil(t, page.Items[0].BalanceBefore)
			} else {
				require.Zero(t, page.Total)
			}
			for _, tc := range []struct {
				column, direction string
				userIndexes       []int
			}{
				{"reward_amount", "desc", []int{0, 1, 3, 2}},
				{"balance_before", "asc", []int{3, 1, 0, 2}},
				{"balance_after", "asc", []int{3, 1, 0, 2}},
				{"user_total_recharged", "asc", []int{3, 2, 0, 1}},
				{"current_balance", "asc", []int{3, 2, 1, 0}},
				{"user_id", "asc", []int{0, 1, 2, 3}},
			} {
				if kind == "benefit" && tc.column == "reward_amount" {
					tc.userIndexes = []int{0, 1, 2, 3}
				}
				if kind == "benefit" && (tc.column == "balance_before" || tc.column == "balance_after") {
					tc.userIndexes = []int{3, 2, 1, 0}
				}
				for pageNo := 1; pageNo <= 2; pageNo++ {
					page, err = s.repo.ListAdminRecords(ctx, service.ActivityAdminRecordFilter{Kind: kind, Page: pageNo, PageSize: 2, SortBy: tc.column, SortOrder: tc.direction}, now)
					require.NoError(t, err)
					require.Equal(t, users[tc.userIndexes[(pageNo-1)*2]], page.Items[0].UserID, tc.column)
					require.Equal(t, users[tc.userIndexes[(pageNo-1)*2+1]], page.Items[1].UserID, tc.column)
				}
			}
			for _, source := range []string{"platform", "redeem"} {
				recharges, err := s.repo.ListAdminRecordRecharges(ctx, kind, ids[0], service.ActivityAdminRechargeFilter{Source: source, Page: 2, PageSize: 2})
				require.NoError(t, err)
				require.Equal(t, int64(4), recharges.Total)
				require.Len(t, recharges.Items, 2)
				wantIDs := platformIDs
				if source == "redeem" {
					wantIDs = redeemIDs
					require.Nil(t, recharges.Items[1].CreditedAt)
				}
				require.Equal(t, wantIDs[1], recharges.Items[0].ID)
				require.Equal(t, wantIDs[0], recharges.Items[1].ID)
				wantAmount := "0.00000001"
				if source == "redeem" {
					wantAmount = "0.00000002"
				}
				require.Equal(t, wantAmount, recharges.Items[1].Amount)
				other, err := s.repo.ListAdminRecordRecharges(ctx, kind, ids[3], service.ActivityAdminRechargeFilter{Source: source, Page: 1, PageSize: 20})
				require.NoError(t, err)
				require.Zero(t, other.Total)
				require.Empty(t, other.Items, "event ID determines the user; other users' credits must never leak")
			}
			_, err = s.repo.ListAdminRecordRecharges(ctx, kind, 9999999, service.ActivityAdminRechargeFilter{Source: "platform", Page: 1, PageSize: 20})
			require.ErrorIs(t, err, service.ErrActivityNotFound)
			// A same-time, same-reward pair must not jump or repeat across pages.
			var tiedID int64
			if kind == "lottery" {
				require.NoError(t, db.QueryRow(`INSERT INTO activity_lottery_draws(activity_id,config_id,prize_id,user_id,request_id,random_value,prize_name,reward_amount,balance_after,created_at)
 SELECT activity_id,config_id,prize_id,user_id,'lottery-tied',random_value,prize_name,reward_amount,balance_after,created_at FROM activity_lottery_draws WHERE id=$1 RETURNING id`, ids[1]).Scan(&tiedID))
			} else {
				require.NoError(t, db.QueryRow(`INSERT INTO activity_benefit_claims(activity_id,config_id,user_id,request_id,reward_amount,balance_after,created_at)
 SELECT activity_id,config_id,user_id,'benefit-tied',reward_amount,balance_after,created_at FROM activity_benefit_claims WHERE id=$1 RETURNING id`, ids[1]).Scan(&tiedID))
			}
			for pageNo, wantID := range []int64{ids[0], tiedID, ids[1]} {
				page, err = s.repo.ListAdminRecords(ctx, service.ActivityAdminRecordFilter{Kind: kind, Page: pageNo + 1, PageSize: 1, SortBy: "reward_amount", SortOrder: "desc"}, now)
				require.NoError(t, err)
				require.Equal(t, wantID, page.Items[0].ID)
			}
		})
	}
}

func TestActivityAdminRecordsPostgresTotalsFilteringAndHistory(t *testing.T) {
	db := activityUSDPostgresDB(t, false)
	s := activityUSDLiveServices(t, db)
	s.config(t, "1", 0, 0)
	ctx := context.Background()
	userID := activityUSDUser(t, db)
	orderID, _ := activityUSDOrder(t, db, userID, "30", true)
	require.NoError(t, s.payment.ExecuteBalanceFulfillment(ctx, orderID))
	_, err := s.redeem.Redeem(ctx, userID, s.code(t, 20, service.RedeemTypeBalance))
	require.NoError(t, err)
	// Administrative credit contributes to the account total, not either source.
	_, err = db.Exec(`INSERT INTO redeem_codes(code,type,value,status,used_by,used_at) VALUES('records-admin-credit','admin_balance',5,'used',$1,NOW())`, userID)
	require.NoError(t, err)
	_, err = db.Exec(`UPDATE users SET balance=balance+5,total_recharged=total_recharged+5,username='Record% User' WHERE id=$1`, userID)
	require.NoError(t, err)
	now := time.Now().UTC().Truncate(time.Microsecond)
	first, err := s.repo.DrawLottery(ctx, userID, "recharge-lottery", "records-winning-request", 0, now.Add(-time.Minute))
	require.NoError(t, err)
	last, err := s.repo.DrawLottery(ctx, userID, "recharge-lottery", "records-empty-request", 700000, now)
	require.NoError(t, err)
	// Publishing a tighter current limit must not change event configuration data.
	s.config(t, "1", 0, 1)
	filter := service.ActivityAdminRecordFilter{Kind: "lottery", Page: 1, PageSize: 1}
	page, err := s.repo.ListAdminRecords(ctx, filter, now)
	require.NoError(t, err)
	require.Equal(t, int64(2), page.Total)
	require.Len(t, page.Items, 1)
	row := page.Items[0]
	require.Equal(t, last.DrawID, row.ID)
	require.Nil(t, row.BalanceAfter, "zero reward has no historical balance snapshot")
	require.Equal(t, int64(1), row.PlatformRechargeCount)
	require.True(t, decimal.RequireFromString(row.PlatformRechargeAmount).Equal(decimal.NewFromInt(30)))
	require.Equal(t, int64(1), row.RedeemRechargeCount)
	require.True(t, decimal.RequireFromString(row.RedeemRechargeAmount).Equal(decimal.NewFromInt(20)))
	require.True(t, decimal.RequireFromString(row.UserTotalRecharged).Equal(decimal.NewFromInt(55)))
	require.True(t, decimal.RequireFromString(row.CurrentBalance).Equal(decimal.NewFromInt(56)))
	require.Equal(t, 50, row.LotteryGrantedDraws)
	require.Equal(t, 2, row.LotteryUsedDraws)
	require.Zero(t, row.LotteryAvailableDraws)
	require.True(t, decimal.RequireFromString(row.LotteryRewardTotal).Equal(decimal.NewFromInt(1)))
	require.Equal(t, 2, row.ConfigVersion)
	filter.Page = 2
	page, err = s.repo.ListAdminRecords(ctx, filter, now)
	require.NoError(t, err)
	require.Equal(t, first.DrawID, page.Items[0].ID)
	require.NotNil(t, page.Items[0].BalanceAfter)
	filter.Page = 3
	page, err = s.repo.ListAdminRecords(ctx, filter, now)
	require.NoError(t, err)
	require.Equal(t, int64(2), page.Total)
	require.Empty(t, page.Items)
	filter.Page = 1
	filter.Search = "Record%"
	page, err = s.repo.ListAdminRecords(ctx, filter, now)
	require.NoError(t, err)
	require.Equal(t, int64(2), page.Total)
	filter.Search = "' OR TRUE --"
	page, err = s.repo.ListAdminRecords(ctx, filter, now)
	require.NoError(t, err)
	require.Zero(t, page.Total)
	filter.Search = ""
	filter.MinAmount = "1"
	filter.MaxAmount = "1"
	page, err = s.repo.ListAdminRecords(ctx, filter, now)
	require.NoError(t, err)
	require.Equal(t, int64(1), page.Total)
	require.Equal(t, first.DrawID, page.Items[0].ID)
	filter.MinAmount = ""
	filter.MaxAmount = ""
	filter.StartTime = &now
	end := now.Add(time.Second)
	filter.EndTime = &end
	page, err = s.repo.ListAdminRecords(ctx, filter, now)
	require.NoError(t, err)
	require.Equal(t, int64(1), page.Total)
	require.Equal(t, last.DrawID, page.Items[0].ID)
	_, err = db.Exec(`UPDATE users SET deleted_at=NOW() WHERE id=$1`, userID)
	require.NoError(t, err)
	detail, err := s.repo.GetAdminRecord(ctx, "lottery", last.DrawID, now)
	require.NoError(t, err)
	require.Equal(t, userID, detail.UserID)
	_, err = s.repo.GetAdminRecord(ctx, "lottery", 9999999, now)
	require.ErrorIs(t, err, service.ErrActivityNotFound)

	// Claim day is China-local, including legacy null claim_day rows and versions.
	_, err = s.repo.PublishBenefitConfig(ctx, "limited-time-benefit", service.BenefitConfigInput{Currency: "USD", RewardAmount: "1", TotalStock: 100, PerUserLimit: 1})
	require.NoError(t, err)
	_, err = db.Exec(`UPDATE activities SET enabled=TRUE WHERE slug='limited-time-benefit'`)
	require.NoError(t, err)
	claimUser := activityUSDUser(t, db)
	_, err = s.repo.ClaimBenefit(ctx, claimUser, "limited-time-benefit", "records-claim-yesterday", now.AddDate(0, 0, -1))
	require.NoError(t, err)
	_, err = s.repo.PublishBenefitConfig(ctx, "limited-time-benefit", service.BenefitConfigInput{Currency: "USD", RewardAmount: "2", TotalStock: 100, PerUserLimit: 1})
	require.NoError(t, err)
	claim, err := s.repo.ClaimBenefit(ctx, claimUser, "limited-time-benefit", "records-claim-today", now)
	require.NoError(t, err)
	_, err = db.Exec(`UPDATE activity_benefit_claims SET claim_day=NULL WHERE user_id=$1 AND id<>$2`, claimUser, claim.ClaimID)
	require.NoError(t, err)
	page, err = s.repo.ListAdminRecords(ctx, service.ActivityAdminRecordFilter{Kind: "benefit", Page: 1, PageSize: 20}, now)
	require.NoError(t, err)
	require.Equal(t, int64(2), page.Total)
	require.Equal(t, int64(2), page.Items[0].BenefitClaimCount)
	require.Equal(t, int64(2), page.Items[0].BenefitClaimDays)
	require.True(t, decimal.RequireFromString(page.Items[0].BenefitRewardTotal).Equal(decimal.NewFromInt(3)))
	require.Equal(t, 3, page.Items[0].ConfigVersion)
	require.NotNil(t, page.Items[1].ClaimDay)
}

func TestActivityAdminRecordsPostgresAcceptedTimezoneDayBoundaries(t *testing.T) {
	location, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	previousLocal := time.Local
	time.Local = location
	t.Cleanup(func() { time.Local = previousLocal })

	db := activityUSDPostgresDB(t, false)
	s := activityUSDLiveServices(t, db)
	s.config(t, "1", 0, 0)
	ctx := context.Background()
	userID := activityUSDUser(t, db)
	_, err = s.redeem.Redeem(ctx, userID, s.code(t, 20, service.RedeemTypeBalance))
	require.NoError(t, err)
	now := time.Date(2026, time.March, 8, 16, 0, 0, 0, time.UTC)
	// UTC contains three draws. New York's 23-hour day contains two, including
	// exactly its start and excluding exactly its end, regardless of DB timezone.
	for _, createdAt := range []time.Time{
		time.Date(2026, time.March, 8, 0, 30, 0, 0, time.UTC),
		time.Date(2026, time.March, 8, 4, 59, 59, 999999000, time.UTC),
		time.Date(2026, time.March, 8, 5, 0, 0, 0, time.UTC),
		time.Date(2026, time.March, 9, 3, 59, 59, 999999000, time.UTC),
		time.Date(2026, time.March, 9, 4, 0, 0, 0, time.UTC),
	} {
		_, err := s.repo.DrawLottery(ctx, userID, "recharge-lottery", "records-timezone-"+createdAt.Format(time.RFC3339Nano), 700000, createdAt)
		require.NoError(t, err)
	}
	for _, tc := range []struct {
		name          string
		timezone      string
		wantAvailable int
	}{
		{name: "empty is UTC", timezone: "", wantAvailable: 2},
		{name: "UTC", timezone: "UTC", wantAvailable: 2},
		{name: "Go Local uses DST day", timezone: "Local", wantAvailable: 3},
		{name: "IANA uses DST day", timezone: "America/New_York", wantAvailable: 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := s.repo.PublishLotteryConfig(ctx, "recharge-lottery", service.LotteryConfigInput{
				Currency: "USD", RechargeThreshold: "1", DrawsPerThreshold: 1,
				DailyDrawLimit: 5, DailyLimitTimezone: tc.timezone,
				Prizes: []service.LotteryPrizeInput{{Name: "Reward", Amount: "1", ProbabilityPPM: 500000}, {Name: "No reward", Amount: "0", ProbabilityPPM: 500000}},
			})
			require.NoError(t, err)
			activity, err := s.repo.GetActivity(ctx, "recharge-lottery", userID, false, now)
			require.NoError(t, err)
			require.Equal(t, tc.wantAvailable, activity.Participation.AvailableDraws)
			page, err := s.repo.ListAdminRecords(ctx, service.ActivityAdminRecordFilter{Kind: "lottery", Page: 1, PageSize: 20}, now)
			require.NoError(t, err)
			require.Equal(t, int64(5), page.Total)
			for _, record := range page.Items {
				require.Equal(t, tc.wantAvailable, record.LotteryAvailableDraws)
			}
			detail, err := s.repo.GetAdminRecord(ctx, "lottery", page.Items[0].ID, now)
			require.NoError(t, err)
			require.Equal(t, tc.wantAvailable, detail.LotteryAvailableDraws)
		})
	}
}
