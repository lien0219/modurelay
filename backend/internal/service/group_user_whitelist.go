package service

import (
	"context"
	"errors"
	"log/slog"
	"net/mail"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	MaxGroupWhitelistEmailBatch      = 2000
	MaxGroupWhitelistMembers         = 10000
	MaxGroupWhitelistGroups          = 100000
	MaxGroupWhitelistSnapshotMembers = 1000000
	GroupWhitelistPollInterval       = 250 * time.Millisecond
	GroupWhitelistFreshness          = 2 * time.Second
	groupWhitelistLoadTimeout        = time.Second
)

var (
	ErrGroupWhitelistForbidden   = infraerrors.Forbidden("GROUP_USER_WHITELIST_FORBIDDEN", "当前账户未获得该分组的使用权限，请联系管理员申请开通。")
	ErrGroupWhitelistUnavailable = infraerrors.ServiceUnavailable("GROUP_USER_WHITELIST_UNAVAILABLE", "Group authorization is temporarily unavailable. Please retry later.")
	ErrGroupWhitelistConflict    = infraerrors.Conflict("GROUP_USER_WHITELIST_CONFLICT", "The whitelist was changed by another administrator. Reload before saving.")
	ErrGroupWhitelistInvalid     = infraerrors.BadRequest("GROUP_USER_WHITELIST_INVALID", "Invalid whitelist configuration")
)

// Membership is independent of User.AllowedGroups and never grants group visibility.
type GroupWhitelistUser struct {
	ID     int64  `json:"id"`
	Email  string `json:"email"`
	Status string `json:"status"`
}

type GroupWhitelistConfig struct {
	GroupID  int64                `json:"group_id"`
	Enabled  bool                 `json:"whitelist_enabled"`
	Revision int64                `json:"revision"`
	Users    []GroupWhitelistUser `json:"users"`
}

type GroupWhitelistUpdate struct {
	Enabled  bool     `json:"whitelist_enabled"`
	Revision int64    `json:"revision"`
	UserIDs  []int64  `json:"user_ids"`
	Emails   []string `json:"emails"`
}

type GroupWhitelistSummary struct {
	GroupID     int64 `json:"group_id"`
	Enabled     bool  `json:"whitelist_enabled"`
	MemberCount int   `json:"member_count"`
}

// Snapshots and their maps are immutable after being returned by the repository.
// Disabled policies contain no member data. Missing group IDs are denied.
type GroupWhitelistPolicy struct {
	Enabled     bool
	Unavailable bool // A bounded snapshot could not load this entire policy.
	Members     map[int64]struct{}
}

type GroupWhitelistSnapshot struct {
	Revision        int64
	Identity        string // Database row version fence; compared with Revision.
	Groups          map[int64]GroupWhitelistPolicy
	GroupsTruncated bool
}

type GroupWhitelistRepository interface {
	// A matching revision returns only Revision, avoiding a membership reload.
	LoadSnapshot(ctx context.Context, knownRevision int64, knownIdentity string) (*GroupWhitelistSnapshot, error)
	Get(ctx context.Context, groupID int64) (*GroupWhitelistConfig, error)
	ResolveEmails(ctx context.Context, emails []string) ([]GroupWhitelistUser, error)
	Replace(ctx context.Context, groupID, actorID int64, input GroupWhitelistUpdate) (*GroupWhitelistConfig, error)
	Summaries(ctx context.Context, groupIDs []int64) ([]GroupWhitelistSummary, error)
}

type groupWhitelistState struct {
	snapshot   *GroupWhitelistSnapshot
	verifiedAt time.Time
}

type groupWhitelistNonInvocationKey struct{}

// WithGroupWhitelistNonInvocation is set only by authenticated HTTP middleware
// for existing result/cleanup/discovery operations. It preserves their billing
// rules without applying the new invocation restriction. Unmarked internal
// calls, asynchronous generation, and WebSocket turns remain gated by default.
func WithGroupWhitelistNonInvocation(ctx context.Context) context.Context {
	return context.WithValue(ctx, groupWhitelistNonInvocationKey{}, true)
}

func groupWhitelistInvocationRequired(ctx context.Context) bool {
	nonInvocation, _ := ctx.Value(groupWhitelistNonInvocationKey{}).(bool)
	return !nonInvocation
}

type GroupWhitelistService struct {
	repo      GroupWhitelistRepository
	state     atomic.Pointer[groupWhitelistState]
	refreshMu sync.Mutex // Only background/control-plane writes acquire this lock.
	start     sync.Once
	stop      sync.Once
	cancel    context.CancelFunc
	wg        sync.WaitGroup
}

func NewGroupWhitelistService(repo GroupWhitelistRepository) *GroupWhitelistService {
	return &GroupWhitelistService{repo: repo}
}

func (s *APIKeyService) SetGroupWhitelistService(whitelist *GroupWhitelistService) {
	s.groupWhitelist = whitelist
}

// GetGroupUserWhitelistAccess adds request-local authorization results to lists
// after their existing visibility rules have run. Unconfigured legacy services
// omit the optional result; production injects the whitelist service at startup.
func (s *APIKeyService) GetGroupUserWhitelistAccess(ctx context.Context, userID int64, groupIDs []int64) map[int64]bool {
	if s.groupWhitelist == nil {
		return nil
	}
	return s.groupWhitelist.UserAccess(ctx, userID, groupIDs)
}

// UserAccess evaluates the entire visible list against one immutable snapshot.
// It performs no repository/Redis calls and returns only authorization results,
// never policy configuration or members. Unknown/stale state remains visible
// but unavailable for selection, matching invocation's fail-closed behavior.
func (s *GroupWhitelistService) UserAccess(ctx context.Context, userID int64, groupIDs []int64) map[int64]bool {
	allowed := make(map[int64]bool, len(groupIDs))
	var snapshot *GroupWhitelistSnapshot
	if s != nil && userID > 0 && ctx.Err() == nil {
		state := s.state.Load()
		if state != nil && time.Since(state.verifiedAt) < GroupWhitelistFreshness {
			snapshot = state.snapshot
		}
	}
	for _, groupID := range groupIDs {
		access := false
		if snapshot != nil {
			policy, exists := snapshot.Groups[groupID]
			if exists && !policy.Unavailable {
				access = !policy.Enabled
				if policy.Enabled {
					_, access = policy.Members[userID]
				}
			}
		}
		allowed[groupID] = access
	}
	return allowed
}

// CheckGroupUserWhitelist uses only the authenticated key identity. Request
// headers, bodies, query parameters, and scheduling account groups are ignored.
func (s *APIKeyService) CheckGroupUserWhitelist(ctx context.Context, key *APIKey) error {
	if s.groupWhitelist == nil || key == nil || key.GroupID == nil {
		return nil
	}
	if key.User == nil || key.Group == nil || key.Group.ID != *key.GroupID || key.User.ID != key.UserID {
		return ErrGroupWhitelistForbidden
	}
	return s.groupWhitelist.Check(ctx, *key.GroupID, key.User.ID)
}

// Check performs no I/O, allocation, or locking. A freshness lease is required
// even for disabled policies: an old auth snapshot must not bypass enablement.
func (s *GroupWhitelistService) Check(ctx context.Context, groupID, userID int64) error {
	if err := ctx.Err(); err != nil {
		return ErrGroupWhitelistUnavailable.WithCause(err)
	}
	if s == nil {
		return ErrGroupWhitelistUnavailable
	}
	state := s.state.Load()
	if state == nil || time.Since(state.verifiedAt) >= GroupWhitelistFreshness {
		return ErrGroupWhitelistUnavailable
	}
	policy, exists := state.snapshot.Groups[groupID]
	if (!exists && state.snapshot.GroupsTruncated) || policy.Unavailable {
		return ErrGroupWhitelistUnavailable
	}
	if !exists || userID <= 0 {
		return ErrGroupWhitelistForbidden
	}
	if !policy.Enabled {
		return nil
	}
	if _, allowed := policy.Members[userID]; !allowed {
		return ErrGroupWhitelistForbidden
	}
	return nil
}

// Refresh publishes a consistent database snapshot. Using the load's START time
// for the lease prevents a slow/stalled read from making old state fresh again.
func (s *GroupWhitelistService) Refresh(parent context.Context) error {
	if s == nil || s.repo == nil {
		return ErrGroupWhitelistUnavailable
	}
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	verifiedAt := time.Now()
	ctx, cancel := context.WithTimeout(parent, groupWhitelistLoadTimeout)
	defer cancel()
	current := s.state.Load()
	known := int64(-1)
	knownIdentity := ""
	if current != nil {
		known = current.snapshot.Revision
		knownIdentity = current.snapshot.Identity
	}
	snapshot, err := s.repo.LoadSnapshot(ctx, known, knownIdentity)
	if err != nil {
		return err
	}
	if snapshot == nil || snapshot.Revision < 0 || (snapshot.Revision < known && snapshot.Identity == knownIdentity) {
		return errors.New("invalid group whitelist revision")
	}
	unchanged := snapshot.Revision == known && snapshot.Identity == knownIdentity
	if unchanged {
		snapshot = current.snapshot
	} else if snapshot.Groups == nil {
		return errors.New("group whitelist snapshot missing policies")
	}
	if len(snapshot.Groups) > MaxGroupWhitelistGroups {
		return errors.New("group whitelist snapshot group capacity exceeded")
	}
	if !unchanged {
		members := 0
		for _, policy := range snapshot.Groups {
			members += len(policy.Members)
		}
		if members > MaxGroupWhitelistSnapshotMembers {
			return errors.New("group whitelist snapshot member capacity exceeded")
		}
	}
	if time.Since(verifiedAt) >= GroupWhitelistFreshness {
		return ErrGroupWhitelistUnavailable
	}
	s.state.Store(&groupWhitelistState{snapshot: snapshot, verifiedAt: verifiedAt})
	return nil
}

func (s *GroupWhitelistService) Start(ctx context.Context) {
	s.start.Do(func() {
		workerCtx, cancel := context.WithCancel(ctx)
		s.cancel = cancel
		if err := s.Refresh(workerCtx); err != nil {
			slog.Warn("group whitelist initial snapshot unavailable", "error", err)
		}
		s.wg.Go(func() {
			ticker := time.NewTicker(GroupWhitelistPollInterval)
			defer ticker.Stop()
			lastLog := time.Time{}
			for {
				select {
				case <-workerCtx.Done():
					return
				case <-ticker.C:
					if err := s.Refresh(workerCtx); err != nil && workerCtx.Err() == nil && time.Since(lastLog) >= 10*time.Second {
						slog.Warn("group whitelist snapshot refresh failed", "error", err)
						lastLog = time.Now()
					}
				}
			}
		})
	})
}

func (s *GroupWhitelistService) Stop() {
	if s == nil {
		return
	}
	s.stop.Do(func() {
		if s.cancel != nil {
			s.cancel()
		}
		s.wg.Wait()
	})
}

func NormalizeGroupWhitelistEmails(input []string) ([]string, error) {
	result := make([]string, 0)
	seen := make(map[string]struct{})
	for _, batch := range input {
		for _, raw := range strings.FieldsFunc(batch, func(r rune) bool { return r == ',' || r == '\n' || r == '\r' }) {
			email := strings.ToLower(strings.TrimSpace(raw))
			if email == "" {
				continue
			}
			address, err := mail.ParseAddress(email)
			if err != nil || address.Address != email || address.Name != "" || len(email) > 320 {
				return nil, infraerrors.BadRequest(ErrGroupWhitelistInvalid.Reason, "Enter valid registered email addresses")
			}
			if _, exists := seen[email]; exists {
				continue
			}
			seen[email] = struct{}{}
			result = append(result, email)
			if len(result) > MaxGroupWhitelistEmailBatch {
				return nil, infraerrors.BadRequest(ErrGroupWhitelistInvalid.Reason, "Too many email addresses in one batch")
			}
		}
	}
	return result, nil
}

func (s *GroupWhitelistService) Get(ctx context.Context, groupID int64) (*GroupWhitelistConfig, error) {
	return s.repo.Get(ctx, groupID)
}

func (s *GroupWhitelistService) ResolveEmails(ctx context.Context, emails []string) ([]GroupWhitelistUser, error) {
	normalized, err := NormalizeGroupWhitelistEmails(emails)
	if err != nil {
		return nil, err
	}
	if len(normalized) == 0 {
		return nil, infraerrors.BadRequest(ErrGroupWhitelistInvalid.Reason, "Enter at least one registered email address")
	}
	return s.repo.ResolveEmails(ctx, normalized)
}

func NormalizeGroupWhitelistUpdate(input GroupWhitelistUpdate) (GroupWhitelistUpdate, error) {
	if input.Revision < 0 {
		return GroupWhitelistUpdate{}, ErrGroupWhitelistInvalid
	}
	emails, err := NormalizeGroupWhitelistEmails(input.Emails)
	if err != nil {
		return GroupWhitelistUpdate{}, err
	}
	input.Emails = emails
	ids := make([]int64, 0, len(input.UserIDs))
	seen := make(map[int64]struct{}, len(input.UserIDs))
	for _, id := range input.UserIDs {
		if id <= 0 {
			return GroupWhitelistUpdate{}, ErrGroupWhitelistInvalid
		}
		if _, exists := seen[id]; !exists {
			ids = append(ids, id)
			seen[id] = struct{}{}
		}
	}
	input.UserIDs = ids
	if len(ids)+len(emails) > MaxGroupWhitelistMembers {
		return GroupWhitelistUpdate{}, infraerrors.BadRequest(ErrGroupWhitelistInvalid.Reason, "Whitelist member limit exceeded")
	}
	if input.Enabled && len(ids)+len(emails) == 0 {
		return GroupWhitelistUpdate{}, infraerrors.BadRequest(ErrGroupWhitelistInvalid.Reason, "Add at least one user before enabling the whitelist")
	}
	return input, nil
}

func (s *GroupWhitelistService) Replace(ctx context.Context, groupID, actorID int64, input GroupWhitelistUpdate) (*GroupWhitelistConfig, error) {
	input, err := NormalizeGroupWhitelistUpdate(input)
	if err != nil {
		return nil, err
	}
	saved, err := s.repo.Replace(ctx, groupID, actorID, input)
	if err != nil {
		return nil, err
	}
	// The write is committed. Failure to refresh cannot undo it; the freshness
	// lease fences this instance while the background worker retries.
	if err := s.Refresh(ctx); err != nil {
		slog.Warn("group whitelist saved; local refresh pending", "group_id", groupID, "error", err)
	}
	return saved, nil
}

func (s *GroupWhitelistService) Summaries(ctx context.Context, groupIDs []int64) ([]GroupWhitelistSummary, error) {
	if len(groupIDs) > MaxGroupWhitelistEmailBatch {
		return nil, ErrGroupWhitelistInvalid
	}
	return s.repo.Summaries(ctx, groupIDs)
}
