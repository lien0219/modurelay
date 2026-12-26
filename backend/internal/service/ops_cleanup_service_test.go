package service

import (
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestOpsCleanupPlan(t *testing.T) {
	now := time.Date(2026, 4, 29, 12, 0, 0, 0, time.UTC)

	cases := []struct {
		name         string
		days         int
		wantOK       bool
		wantTruncate bool
		wantCutoff   time.Time
	}{
		{name: "negative skips", days: -1, wantOK: false},
		{name: "zero truncates", days: 0, wantOK: true, wantTruncate: true},
		{name: "positive yields past cutoff", days: 7, wantOK: true, wantCutoff: now.AddDate(0, 0, -7)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cutoff, truncate, ok := opsCleanupPlan(now, tc.days)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tc.wantOK)
			}
			if !ok {
				return
			}
			if truncate != tc.wantTruncate {
				t.Fatalf("truncate = %v, want %v", truncate, tc.wantTruncate)
			}
			if !tc.wantTruncate && !cutoff.Equal(tc.wantCutoff) {
				t.Fatalf("cutoff = %v, want %v", cutoff, tc.wantCutoff)
			}
		})
	}
}

func TestIsMissingRelationError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{name: "nil is not missing", err: nil, want: false},
		{name: "match relation does not exist", err: fakeErr(`pq: relation "ops_error_logs" does not exist`), want: true},
		{name: "match case-insensitive", err: fakeErr(`ERROR: Relation "x" Does Not Exist`), want: true},
		{name: "non-matching error", err: fakeErr("connection refused"), want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isMissingRelationError(tc.err); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

type fakeErr string

func (e fakeErr) Error() string { return string(e) }

// A bounded zero-day purge must stop at the initial high water mark. The
// test trigger models a concurrent producer with an already committed batch.
func TestHoldScheduledOpsCleanupPostgres(t *testing.T) {
	dsn := os.Getenv("MODURELAY_MONITORING_TEST_DSN")
	if dsn == "" {
		t.Skip("set MODURELAY_MONITORING_TEST_DSN to a disposable PostgreSQL")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx := t.Context()
	_, err = db.ExecContext(ctx, `CREATE TEMP TABLE ops_error_logs(id bigserial PRIMARY KEY,created_at timestamptz DEFAULT now());
        CREATE TEMP TABLE ops_system_logs(id bigserial PRIMARY KEY,created_at timestamptz DEFAULT now());
        CREATE TEMP TABLE committed_batches (batch_size int);
        INSERT INTO ops_error_logs(created_at) SELECT now()-interval '3 days' FROM generate_series(1,1025);
        INSERT INTO ops_error_logs DEFAULT VALUES;
        INSERT INTO ops_system_logs(created_at) SELECT now() FROM generate_series(1,1025);
        CREATE FUNCTION pg_temp.note_batch() RETURNS trigger LANGUAGE plpgsql AS $$
        BEGIN
            INSERT INTO committed_batches SELECT count(*) FROM removed;
            INSERT INTO ops_system_logs DEFAULT VALUES;
            RETURN NULL;
        END $$;
        CREATE TRIGGER check_batches AFTER DELETE ON ops_system_logs REFERENCING OLD TABLE AS removed
        FOR EACH STATEMENT EXECUTE FUNCTION pg_temp.note_batch();`)
	require.NoError(t, err)
	n, err := opsCleanupRunOne(ctx, db, false, time.Now().Add(-24*time.Hour), "ops_error_logs", "created_at", false, 5000)
	require.NoError(t, err)
	require.EqualValues(t, 1025, n)
	n, err = opsCleanupRunOne(ctx, db, true, time.Time{}, "ops_system_logs", "created_at", false, 5000)
	require.NoError(t, err)
	require.EqualValues(t, 1025, n)
	var leftErrors, leftSystem, largest, batches int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM ops_error_logs),(SELECT count(*) FROM ops_system_logs),max(batch_size),count(DISTINCT xmin::text) FROM committed_batches`).Scan(&leftErrors, &leftSystem, &largest, &batches))
	require.Equal(t, 1, leftErrors)
	require.Equal(t, batches, leftSystem)
	require.Equal(t, 512, largest)
	require.Equal(t, 3, batches)
}
