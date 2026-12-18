package service

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/google/uuid"
)

var (
	ErrGatewayAdmissionBusy           = errors.New("gateway admission capacity is busy")
	ErrGatewayAdmissionTenantBusy     = errors.New("gateway admission per-user limit is busy")
	ErrGatewayAdmissionUnavailable    = errors.New("gateway admission is unavailable")
	ErrGatewayAdmissionCapacity       = errors.New("gateway site has insufficient ungranted capacity")
	ErrGatewayAdmissionPolicyMismatch = errors.New("gateway admission policy differs from a live allocation")
	ErrGatewayAdmissionNotDrained     = errors.New("gateway admission is not drained")
)

// GatewayAdmissionStore manages process-lifetime grants. It is only used on
// startup and drained shutdown. A cache eviction or elapsed time never grants
// another process slots which might still be serving long requests.
type GatewayAdmissionStore interface {
	ClaimGatewayAdmission(ctx context.Context, ownerID, ownerLabel string, cfg config.GatewayAdmissionConfig) error
	ReleaseGatewayAdmission(ctx context.Context, ownerID string) error
}

type admissionUserShard struct {
	mu    sync.Mutex
	users map[int64]int
}

type GatewayAdmission struct {
	cfg   config.GatewayAdmissionConfig
	store GatewayAdmissionStore
	id    string

	mu       sync.RWMutex
	closed   bool
	returned bool
	regular  atomic.Int64
	reserved atomic.Int64
	burst    atomic.Int64
	users    [64]admissionUserShard

	regularBusy  atomic.Uint64
	reservedBusy atomic.Uint64
	burstBusy    atomic.Uint64
	tenantBusy   atomic.Uint64
}

type GatewayAdmissionSnapshot struct {
	RegularLimit, ReservedLimit, BurstLimit    int
	RegularActive, ReservedActive, BurstActive int64
	RegularBusy, ReservedBusy, BurstBusy       uint64
	TenantBusy                                 uint64
}

func NewGatewayAdmission(ctx context.Context, cfg config.GatewayAdmissionConfig, store GatewayAdmissionStore, ownerLabel string) (*GatewayAdmission, error) {
	if !cfg.Enabled {
		return nil, nil
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if store == nil {
		return nil, ErrGatewayAdmissionUnavailable
	}
	id := uuid.NewString()
	if err := store.ClaimGatewayAdmission(ctx, id, ownerLabel, cfg); err != nil {
		return nil, fmt.Errorf("register gateway admission grant %s: %w", id, err)
	}
	return &GatewayAdmission{cfg: cfg, id: id, store: store}, nil
}

func (g *GatewayAdmission) GrantID() string { return g.id }

func (g *GatewayAdmission) Snapshot() GatewayAdmissionSnapshot {
	return GatewayAdmissionSnapshot{
		RegularLimit:  g.cfg.InstanceRegularLimit - g.cfg.InstanceBurstLimit,
		ReservedLimit: g.cfg.InstanceReservedLimit, BurstLimit: g.cfg.InstanceBurstLimit,
		RegularActive: g.regular.Load(), ReservedActive: g.reserved.Load(), BurstActive: g.burst.Load(),
		RegularBusy: g.regularBusy.Load(), ReservedBusy: g.reservedBusy.Load(), BurstBusy: g.burstBusy.Load(), TenantBusy: g.tenantBusy.Load(),
	}
}

// Acquire is queue-free and purely local. One admission covers the complete
// HTTP handler or upgraded session, including any cancellation finalization.
// Existing user/key/account limits still apply and must not be bypassed.
func (g *GatewayAdmission) Acquire(userID int64, userConcurrency int) (func(), error) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	if g.closed || userID <= 0 {
		return nil, ErrGatewayAdmissionUnavailable
	}
	if userID == g.cfg.ReservedUserID {
		if !takeGatewayAdmissionSlot(&g.reserved, g.cfg.InstanceReservedLimit) {
			g.reservedBusy.Add(1)
			return nil, ErrGatewayAdmissionBusy
		}
		return sync.OnceFunc(func() { g.reserved.Add(-1) }), nil
	}
	active, busy := &g.regular, &g.regularBusy
	limit, userLimit := g.cfg.InstanceRegularLimit-g.cfg.InstanceBurstLimit, g.cfg.RegularUserInstanceLimit
	if g.cfg.UsesBurstLane(userConcurrency) {
		active, busy = &g.burst, &g.burstBusy
		limit, userLimit = g.cfg.InstanceBurstLimit, g.cfg.BurstUserInstanceLimit
	}
	shard := &g.users[uint64(userID)%uint64(len(g.users))]
	shard.mu.Lock()
	defer shard.mu.Unlock()
	if shard.users[userID] >= userLimit {
		g.tenantBusy.Add(1)
		return nil, ErrGatewayAdmissionTenantBusy
	}
	if !takeGatewayAdmissionSlot(active, limit) {
		busy.Add(1)
		return nil, ErrGatewayAdmissionBusy
	}
	if shard.users == nil {
		shard.users = make(map[int64]int)
	}
	shard.users[userID]++
	return sync.OnceFunc(func() {
		shard.mu.Lock()
		if shard.users[userID] == 1 {
			delete(shard.users, userID)
		} else {
			shard.users[userID]--
		}
		active.Add(-1)
		shard.mu.Unlock()
	}), nil
}

func takeGatewayAdmissionSlot(active *atomic.Int64, maxSlots int) bool {
	for n := active.Load(); n < int64(maxSlots); n = active.Load() {
		if active.CompareAndSwap(n, n+1) {
			return true
		}
	}
	return false
}

// Close stops new work before checking the active counters. If finalization is
// incomplete, keep the durable grant; an early release can double-sell slots.
// The caller invokes this after the server drains handlers and connections.
func (g *GatewayAdmission) Close(ctx context.Context) error {
	if g == nil {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.closed = true
	if g.regular.Load() != 0 || g.reserved.Load() != 0 || g.burst.Load() != 0 {
		return ErrGatewayAdmissionNotDrained
	}
	if g.returned {
		return nil
	}
	if err := g.store.ReleaseGatewayAdmission(ctx, g.id); err != nil {
		return fmt.Errorf("return gateway admission grant %s: %w", g.id, err)
	}
	g.returned = true
	return nil
}
