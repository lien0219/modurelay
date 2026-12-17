package repository

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"

	"github.com/lib/pq"
)

// Fixed-width typed arrays avoid transmitting and parsing ~9k bind variables
// for a 128-row batch. The input columns, projection values, and append-only
// conflict policy are exactly the same as the legacy VALUES insert.
var durableUsageProjectionInsertSQL = func() string {
	var binds strings.Builder
	for i, typ := range usageLogInsertArgTypes {
		// strings.Builder writes cannot return an error.
		if i > 0 {
			_ = binds.WriteByte(',')
		}
		_ = binds.WriteByte('$')
		_, _ = binds.WriteString(strconv.Itoa(i + 1))
		_, _ = binds.WriteString("::" + typ + "[]")
	}
	return `INSERT INTO usage_logs (` + usageLogBestEffortColumns + `)
    SELECT ` + usageLogBestEffortColumns + ` FROM unnest(` + binds.String() + `) WITH ORDINALITY AS input (` + usageLogBestEffortColumns + `, input_order)
    ORDER BY input_order ON CONFLICT (request_id, api_key_id) DO NOTHING`
}()

func insertDurableUsageProjections(ctx context.Context, tx *sql.Tx, logs []usageLogInsertPrepared) error {
	if len(logs) == 0 {
		return nil
	}
	if len(logs) > 128 {
		return errors.New("durable usage projection batch exceeds bound")
	}
	ncol, nrows := len(usageLogInsertArgTypes), len(logs)
	values := make([]any, ncol*nrows)
	for row, log := range logs {
		if len(log.args) != ncol {
			return errors.New("invalid durable usage projection column count")
		}
		for col, val := range log.args {
			values[col*nrows+row] = val
		}
	}
	args := make([]any, ncol)
	for col := range ncol {
		args[col] = pq.Array(values[col*nrows : (col+1)*nrows])
	}
	_, err := tx.ExecContext(ctx, durableUsageProjectionInsertSQL, args...)
	return err
}
