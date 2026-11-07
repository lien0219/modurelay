package repository

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func runAccountProjectionBudgetTest(t *testing.T, db *sql.DB, now time.Time) {
	t.Helper()
	tx, err := db.BeginTx(context.Background(), nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = tx.Rollback() })
	require.NoError(t, reconcileAccountProjections(context.Background(), tx, now))
	require.NoError(t, tx.Commit())
}

func TestBillingAccountProjectionBoundsInitialSourceDiscoveryPostgres(t *testing.T) {
	db := monitoringFinancialTestDB(t)
	_, err := db.Exec(`INSERT INTO users(id,balance) SELECT id,1 FROM generate_series(2,1201) id;
 INSERT INTO user_subscriptions(id) SELECT id FROM generate_series(2,801) id;
 CREATE TABLE projection_budget_events(operation TEXT NOT NULL);
 CREATE FUNCTION projection_budget_event() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN INSERT INTO projection_budget_events VALUES(TG_OP); RETURN NEW; END $$;
 CREATE TRIGGER projection_budget_event AFTER INSERT OR UPDATE ON ops_account_ledger_heads
 FOR EACH ROW EXECUTE FUNCTION projection_budget_event()`)
	require.NoError(t, err)
	runAccountProjectionBudgetTest(t, db, time.Now().UTC())
	var inserted, updated int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FILTER(WHERE operation='INSERT'),COUNT(*) FILTER(WHERE operation='UPDATE') FROM projection_budget_events`).Scan(&inserted, &updated))
	require.Positive(t, inserted)
	require.LessOrEqual(t, inserted, 2500, "one pass discovers at most 500 user and 500 subscription accounts")
	require.LessOrEqual(t, updated, 1000, "one pass verifies at most 1000 existing head fields")
	var users, subscriptions, balance int64
	require.NoError(t, db.QueryRow(`SELECT COUNT(*),SUM(balance)::bigint FROM users`).Scan(&users, &balance))
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM user_subscriptions`).Scan(&subscriptions))
	require.EqualValues(t, 1201, users)
	require.EqualValues(t, 1210, balance)
	require.EqualValues(t, 801, subscriptions)
}

func TestBillingAccountProjectionDoesNotRewriteHeadsDuringSettlementCatchupPostgres(t *testing.T) {
	db := monitoringFinancialTestDB(t)
	now := time.Now().UTC()
	runAccountProjectionBudgetTest(t, db, now)
	var firstChecked time.Time
	require.NoError(t, db.QueryRow(`SELECT checked_at FROM ops_account_ledger_heads WHERE account_type='user' AND account_id=1 AND field='balance'`).Scan(&firstChecked))
	runAccountProjectionBudgetTest(t, db, now.Add(250*time.Millisecond))
	var checked time.Time
	require.NoError(t, db.QueryRow(`SELECT checked_at FROM ops_account_ledger_heads WHERE account_type='user' AND account_id=1 AND field='balance'`).Scan(&checked))
	require.True(t, checked.Equal(firstChecked), "250ms settlement catchup must not rewrite unchanged account observations")
}
