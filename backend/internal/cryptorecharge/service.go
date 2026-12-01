package cryptorecharge

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type Options struct {
	Enabled, AcceptingOrders                     bool
	MarketAPIKey                                 string
	OKXHost, OKXAPIKey, OKXSecret, OKXPassphrase string
	Addresses, PilotUserIDs                      string
}

type PriceFunc func(context.Context, int64) (PricingTerms, error)
type InvalidateFunc func(context.Context, int64)
type LockFunc func(context.Context) (func(), bool)

type Service struct {
	store                  store
	control                *Control
	sources                *sources
	accepting, canQueryOKX bool
	addresses              []string
	poolHash               string
	pilotUsers             map[int64]bool
	price                  PriceFunc
	invalidate             InvalidateFunc
	lock                   LockFunc
	cancel                 context.CancelFunc
	done                   chan struct{}
}

func NewService(db *sql.DB, opts Options, price PriceFunc, invalidate InvalidateFunc, lock LockFunc) *Service {
	pool, validPool := parsePool(opts.Addresses)
	pilots, validPilots := parsePilotUsers(opts.PilotUserIDs)
	host := strings.TrimSpace(opts.OKXHost)
	if host == "" {
		host = "https://openapi.okx.com"
	}
	validHost := host == "https://openapi.okx.com" || host == "https://us.okx.com" || host == "https://eea.okx.com" || host == "https://www.okx.com"
	creds := providerCredentials{host: host, key: opts.OKXAPIKey, secret: opts.OKXSecret, passphrase: opts.OKXPassphrase}
	canQuery := validHost && strings.TrimSpace(creds.key) != "" && strings.TrimSpace(creds.secret) != "" && strings.TrimSpace(creds.passphrase) != ""
	accepting := opts.AcceptingOrders && canQuery && validPool && validPilots
	s := &Service{store: store{db: db, enabledByConfig: opts.Enabled}, sources: newSources(strings.TrimSpace(opts.MarketAPIKey), creds),
		accepting: accepting, canQueryOKX: canQuery, addresses: pool, pilotUsers: pilots,
		price: price, invalidate: invalidate, lock: lock}
	if accepting {
		s.poolHash = fmt.Sprintf("%x", sha256.Sum256([]byte(host+"/"+creds.key+"/"+strings.Join(pool, ","))))
	}
	if opts.AcceptingOrders && !accepting {
		slog.Warn("crypto recharge: new orders disabled by incomplete or invalid pilot configuration")
	}
	return s
}

func parsePool(raw string) ([]string, bool) {
	if strings.TrimSpace(raw) == "" {
		return nil, false
	}
	var list []string
	seen := map[string]bool{}
	for _, part := range strings.Split(raw, ",") {
		addr := strings.TrimSpace(part)
		if !validTronAddress(addr) || seen[addr] || len(list) >= 20 {
			return nil, false
		}
		seen[addr] = true
		list = append(list, addr)
	}
	slices.Sort(list)
	return list, true
}

func parsePilotUsers(raw string) (map[int64]bool, bool) {
	result := map[int64]bool{}
	for _, part := range strings.Split(raw, ",") {
		id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
		if err != nil || id <= 0 {
			return nil, false
		}
		result[id] = true
	}
	return result, true
}

type Availability struct {
	Networks        []string   `json:"networks"`
	AcceptingOrders bool       `json:"accepting_orders"`
	Provider        string     `json:"provider,omitempty"`
	Reason          string     `json:"reason,omitempty"`
	Rate            string     `json:"rate,omitempty"`
	Source          string     `json:"source"`
	RateUpdatedAt   *time.Time `json:"rate_updated_at,omitempty"`
	RateValidUntil  *time.Time `json:"rate_valid_until,omitempty"`
	MinimumUSDT     string     `json:"minimum_usdt,omitempty"`
}

func (s *Service) requireEnabled(ctx context.Context) error {
	enabled, err := s.store.enabled(ctx)
	if err != nil {
		return err
	}
	if !enabled {
		return ErrDisabled
	}
	return nil
}

func (s *Service) Availability(ctx context.Context, userID int64) (Availability, error) {
	if err := s.requireEnabled(ctx); err != nil {
		return Availability{}, err
	}
	result := Availability{Source: RateSource, Networks: []string{tronNetwork}}
	source := *s.sources
	if s.control != nil {
		p, mode, err := s.control.active(ctx)
		if err != nil {
			return Availability{}, err
		}
		result.Provider = p.Provider
		if len(p.Networks) > 0 {
			result.Networks = p.Networks
		}
		if p.minUnits > 0 {
			result.MinimumUSDT = decimal.New(p.minUnits, -6).String()
		}
		source.marketKey, result.Reason, err = s.control.preflightCheckout(ctx, s.store, p, mode, userID)
		if err != nil {
			return Availability{}, err
		}
	} else {
		result.Provider = ProviderOKX
		result.Reason = s.legacyAdmissionReason(userID)
		if result.Reason == "" {
			state, err := s.store.runtime(ctx)
			if err != nil {
				return Availability{}, err
			}
			if state.minUnits > 0 {
				result.MinimumUSDT = decimal.New(state.minUnits, -6).String()
			}
			if !state.ready(s.poolHash, time.Now()) {
				result.Reason = "reconciliation_unavailable"
			} else if ok, err := s.store.hasAddress(ctx, s.addresses); err != nil {
				return Availability{}, err
			} else if !ok {
				result.Reason = "addresses_full"
			}
		}
	}
	if result.Reason != "" {
		return result, nil
	}

	// Only an eligible checkout may claim the shared refresh slot.
	if err := s.refreshRate(ctx, &source); err != nil && ctx.Err() == nil {
		slog.Warn("crypto recharge: quote refresh failed", "error", err)
	}
	state, err := s.store.runtime(ctx)
	if err != nil {
		return Availability{}, err
	}
	if !state.rate.fresh(time.Now()) {
		result.Reason = "rate_unavailable"
		return result, nil
	}
	result.Rate = state.rate.Rate.String()
	result.RateUpdatedAt = &state.rate.UpdatedAt
	expires := state.rate.UpdatedAt.Add(rateMaxAge)
	result.RateValidUntil = &expires
	result.AcceptingOrders = true
	return result, nil
}

func (s *Service) legacyAdmissionReason(userID int64) string {
	if !s.accepting {
		return "paused"
	}
	if !s.pilotUsers[userID] {
		return "pilot_only"
	}
	return ""
}

func (s *Service) Quote(ctx context.Context, userID int64, amount, networkCode string) (Quote, error) {
	if err := s.requireEnabled(ctx); err != nil {
		return Quote{}, err
	}
	n, err := requestedNetwork(networkCode)
	if err != nil {
		return Quote{}, err
	}
	base, err := parseUnits(amount, 2)
	if err != nil || base > maxBaseCents {
		return Quote{}, ErrInvalidAmount
	}
	state, err := s.store.runtime(ctx)
	if err != nil {
		return Quote{}, err
	}
	if !state.rate.fresh(time.Now()) {
		return Quote{}, ErrRateUnavailable
	}
	terms, err := s.price(ctx, base)
	if err != nil {
		return Quote{}, err
	}
	if s.control != nil {
		p, mode, err := s.control.active(ctx)
		if err != nil {
			return Quote{}, err
		}
		if p.ID != uuid.Nil {
			if mode == admissionOff {
				p.minCents, p.maxCents, p.minUnits = 1, maxBaseCents, 0
			}
			return profileQuote(userID, base, terms, state.rate, p, n, time.Now())
		}
	}
	if n.code != tronNetwork {
		return Quote{}, ErrNetworkUnavailable
	}
	return makeQuote(userID, base, terms, state.rate, state.minUnits, time.Now())
}

func (s *Service) CreateOrder(ctx context.Context, userID int64, amount, idempotencyKey, quoteID, networkCode string) (Order, error) {
	n, err := requestedNetwork(networkCode)
	if err != nil {
		return Order{}, err
	}
	base, err := parseUnits(amount, 2)
	if err != nil || base > maxBaseCents || len(quoteID) != 64 {
		return Order{}, ErrInvalidAmount
	}
	requestID, err := uuid.Parse(idempotencyKey)
	if err != nil || requestID == uuid.Nil {
		return Order{}, ErrInvalidAmount
	}
	existing, err := s.store.existingRequest(ctx, userID, requestID, quoteID, base)
	if !errors.Is(err, ErrNotFound) {
		return matchOrderNetwork(existing, err, n.code)
	}
	if s.control != nil {
		o, err := merchantRequest(ctx, s.store.db, userID, requestID, quoteID, base)
		if !errors.Is(err, ErrNotFound) {
			return matchOrderNetwork(o, err, n.code)
		}
	}
	if err := s.requireEnabled(ctx); err != nil {
		return Order{}, err
	}
	if s.control != nil {
		p, mode, err := s.control.active(ctx)
		if err != nil {
			return Order{}, err
		}
		if mode == admissionOff || !p.fresh(s.control.now()) || (mode == admissionPilot && !containsPilot(p.PilotUserIDs, userID)) {
			return Order{}, ErrNotReady
		}
		if !slices.Contains(p.Networks, n.code) {
			return Order{}, ErrNetworkUnavailable
		}
		sec, err := openProfile(s.control.root, p, p.sealed)
		if err != nil {
			return Order{}, err
		}
		terms, err := s.price(ctx, base)
		if err != nil {
			return Order{}, err
		}
		if p.Provider == ProviderOKX {
			return s.store.create(ctx, userID, requestID, quoteID, base, terms, sec.Addresses, "", p)
		}
		o, err := s.control.reserve(ctx, s.store, p, userID, requestID, quoteID, base, terms, n)
		if err == nil {
			s.control.signal()
		}
		return o, err
	}
	if n.code != tronNetwork {
		return Order{}, ErrNetworkUnavailable
	}
	if !s.accepting || !s.pilotUsers[userID] {
		return Order{}, ErrNotReady
	}
	terms, err := s.price(ctx, base)
	if err != nil {
		return Order{}, err
	}
	return s.store.create(ctx, userID, requestID, quoteID, base, terms, s.addresses, s.poolHash)
}

func matchOrderNetwork(o Order, err error, network string) (Order, error) {
	if err == nil && o.Network != network {
		return Order{}, ErrIdempotencyConflict
	}
	return o, err
}

func (s *Service) Orders(ctx context.Context, userID int64) ([]Order, error) {
	orders, err := s.store.userOrders(ctx, userID)
	if err != nil || s.control == nil {
		return orders, err
	}
	merchants, err := s.control.userOrders(ctx, userID)
	if err != nil {
		return nil, err
	}
	orders = append(orders, merchants...)
	slices.SortFunc(orders, func(a, b Order) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return orders[:min(len(orders), orderHistoryLimit)], nil
}

func (s *Service) Order(ctx context.Context, userID int64, id string) (Order, error) {
	orderID, err := uuid.Parse(id)
	if err != nil {
		return Order{}, ErrNotFound
	}
	o, err := s.store.userOrder(ctx, userID, orderID)
	if !errors.Is(err, ErrNotFound) || s.control == nil {
		return o, err
	}
	return s.control.merchantByUser(ctx, userID, orderID)
}

const (
	reconcileInterval    = 15 * time.Second
	marketInterval       = time.Minute
	upstreamCheckTimeout = 45 * time.Second
)

// Start is called once from the application wiring. Assigned addresses still
// need reconciliation after the entry or new-order acceptance is switched off.
func (s *Service) Start() {
	if (!s.canQueryOKX && s.control == nil) || s.lock == nil || s.done != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel, s.done = cancel, make(chan struct{})
	go s.run(ctx)
}

func (s *Service) Stop() {
	if s.cancel != nil {
		s.cancel()
		<-s.done
	}
}

func (s *Service) run(ctx context.Context) {
	defer close(s.done)
	ticker := time.NewTicker(reconcileInterval)
	defer ticker.Stop()
	var wake <-chan struct{}
	if s.control != nil {
		wake = s.control.wake
	}
	for {
		cycle, cancel := context.WithTimeout(ctx, upstreamCheckTimeout)
		release, acquired := s.lock(cycle)
		if acquired {
			if s.control != nil {
				if err := s.control.reconcile(cycle, s); err != nil && ctx.Err() == nil {
					slog.Warn("chain recharge: managed reconciliation needs attention")
				}
			}
			if s.canQueryOKX {
				if err := s.reconcile(cycle); err != nil && ctx.Err() == nil {
					slog.Warn("chain recharge: legacy reconciliation needs attention")
				}
			}
			release()
		}
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-wake:
		}
	}
}

func (s *Service) refreshRate(ctx context.Context, chosen ...*sources) error {
	source := s.sources
	if len(chosen) != 0 {
		source = chosen[0]
	}
	// The refresh interval is shared by every replica, including after an
	// upstream error. Page refreshes cannot multiply upstream traffic.
	result, err := s.store.db.ExecContext(ctx, `UPDATE crypto_recharge_runtime SET rate_requested_at=clock_timestamp()
        WHERE id=1 AND (rate_requested_at IS NULL OR rate_requested_at < clock_timestamp()-$1::integer*interval '1 second')`, int(marketInterval.Seconds()))
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil || n == 0 {
		return err
	}
	marketCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	rate, err := source.fetchRate(marketCtx)
	if err != nil {
		return err
	}
	return s.store.saveRate(ctx, rate)
}

func (s *Service) reconcile(ctx context.Context) (err error) {
	// A failed/partial check closes the new-order gate without changing any
	// legacy payment or clearing a committed receipt.
	defer func() {
		if err == nil || !s.accepting {
			return
		}
		recovery, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		if gateErr := s.store.saveGate(recovery, "", 0); gateErr != nil {
			slog.Warn("crypto recharge: readiness reset failed; gate will expire", "error", gateErr)
		}
	}()
	if err = s.store.expire(ctx); err != nil {
		return
	}
	// While closed, only scan addresses already assigned to an order. A
	// failed switch read must not stop reconciliation for those addresses.
	var liveErr error
	var pool []string
	if s.accepting {
		var enabled bool
		enabled, liveErr = s.store.enabled(ctx)
		if enabled {
			pool = s.addresses
		}
	}
	if err = s.store.collectOKXDeposits(ctx, s.sources, pool, time.Time{}); err != nil {
		return err
	}
	if err = s.settleOKX(ctx, s.store); err != nil {
		return err
	}
	if len(pool) == 0 {
		return liveErr
	}
	available, minimum, err := s.sources.verifiedPool(ctx, pool)
	if err != nil {
		return err
	}
	verified := ""
	if available {
		verified = s.poolHash
	}
	return s.store.saveGate(ctx, verified, minimum)
}
