// Package opsretention shares the bounded log deletion protocol between
// scheduled retention and administrator-filtered cleanup.
package opsretention

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

const BatchSize = 512

// Delete accepts only an internal parameterized WHERE clause for alias l.
// Values, including all user filters, are bound separately. A fixed upper ID
// prevents an all-logs cleanup from chasing newly arriving gateway traffic.
// Each statement commits its evidence markers together with its deleted rows.
func Delete(ctx context.Context, db *sql.DB, table, where string, args []any, limit int) (int64, error) {
	if db == nil || (table != "ops_error_logs" && table != "ops_system_logs") || where == "" {
		return 0, errors.New("invalid log cleanup scope")
	}
	if limit <= 0 || limit > BatchSize {
		limit = BatchSize
	}
	var upper sql.NullInt64
	if err := db.QueryRowContext(ctx, `SELECT max(id) FROM `+table).Scan(&upper); err != nil || !upper.Valid {
		return 0, err
	}
	n := len(args)
	// DELETE obtains the necessary row locks itself. Reapply the filter to
	// the current version, without requiring UPDATE on the log table. A peer
	// may have removed some of the candidates; advance by selected IDs only.
	query := fmt.Sprintf(`WITH batch AS MATERIALIZED (
        SELECT l.id FROM %s l %s AND l.id>$%d AND l.id<=$%d
        ORDER BY l.id LIMIT $%d
    ), removed AS (
        DELETE FROM %s l USING batch b %s AND l.id=b.id RETURNING l.id
    ) SELECT count(*),coalesce(max(id),$%d),(SELECT count(*) FROM removed) FROM batch`, table, where, n+1, n+2, n+3, table, where, n+1)
	params := append(append([]any(nil), args...), int64(0), upper.Int64, limit)
	var total, cursor int64
	for {
		var count, next, deleted int64
		params[n] = cursor
		if err := db.QueryRowContext(ctx, query, params...).Scan(&count, &next, &deleted); err != nil {
			return total, err
		}
		total += deleted
		if count < int64(limit) || next >= upper.Int64 {
			return total, nil
		}
		if next <= cursor {
			return total, errors.New("log cleanup cursor did not advance")
		}
		cursor = next
	}
}
