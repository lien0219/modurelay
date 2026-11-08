// Package billingpool associates a primary database with a small writer pool
// used only for billing audit and observation work. Monetary transactions keep
// using the primary business pool and PostgreSQL remains the lock authority.
package billingpool

import (
	"database/sql"
	"errors"
	"sync"
)

var pools sync.Map // map[*sql.DB]*sql.DB; owned by the managed database driver

// Register transfers ownership of background to the returned idempotent cleanup.
// The background pool must connect to the writer, never a reporting replica.
func Register(primary, background *sql.DB) (func() error, error) {
	if primary == nil || background == nil || primary == background {
		return nil, errors.New("billing background work requires a distinct primary connection pool")
	}
	if _, loaded := pools.LoadOrStore(primary, background); loaded {
		return nil, errors.New("billing background pool already registered for primary")
	}
	var once sync.Once
	var closeErr error
	return func() error {
		once.Do(func() {
			pools.CompareAndDelete(primary, background)
			closeErr = background.Close()
		})
		return closeErr
	}, nil
}

// PoolFor returns the background writer pool, or primary for callers that do
// not use application initialization, including repository test doubles.
func PoolFor(primary *sql.DB) *sql.DB {
	if pool, ok := pools.Load(primary); ok {
		if registered, ok := pool.(*sql.DB); ok {
			return registered
		}
	}
	return primary
}
