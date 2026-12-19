package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

// GetBalancesForAdmission performs one bounded, authoritative balance read.
// It is not authorization to spend: the reservation writer still checks the
// exact wallet and its holds while owning the existing wallet lock.
func (r *userRepository) GetBalancesForAdmission(ctx context.Context, userIDs []int64) (map[int64]float64, error) {
	if len(userIDs) == 0 || len(userIDs) > service.DurableBalanceReadMaxUsers {
		return nil, errors.New("invalid primary balance read batch size")
	}
	db, ok := r.sql.(*sql.DB)
	if !ok || db == nil {
		return nil, errors.New("primary database for balance reads is unavailable")
	}
	rows, err := db.QueryContext(ctx, `SELECT id, balance FROM users WHERE id=ANY($1::bigint[]) AND deleted_at IS NULL`, pq.Array(userIDs))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	balances := make(map[int64]float64, len(userIDs))
	for rows.Next() {
		var id int64
		var balance float64
		if err := rows.Scan(&id, &balance); err != nil {
			return nil, err
		}
		balances[id] = balance
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return balances, nil
}
