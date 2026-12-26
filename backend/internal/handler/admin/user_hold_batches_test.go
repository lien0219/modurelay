//go:build unit

package admin

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type holdBatchAdmin struct {
	reservationSummaryAdmin
	service.AdminHoldBatches
	enabled bool
	actor   int64
}

func (s *holdBatchAdmin) HoldBatches() (service.AdminHoldBatches, bool) { return s, s.enabled }
func (s *holdBatchAdmin) ScanHoldBatch(_ context.Context, actor int64, _ service.HoldCursor) (*service.HoldScan, error) {
	s.actor = actor
	return &service.HoldScan{ID: uuid.New(), Items: []service.HoldBatchRow{{BalanceHoldReview: service.BalanceHoldReview{Disposition: "local_review", Reviewable: true}, Snapshot: "scan-fingerprint"}, {BalanceHoldReview: service.BalanceHoldReview{Disposition: "incomplete_history", WaiverSnapshot: "waiver-only-fingerprint"}}, {BalanceHoldReview: service.BalanceHoldReview{Disposition: "ambiguous_request", ExceptionSnapshot: "exception-only-fingerprint"}}}}, nil
}

func (s *holdBatchAdmin) HoldBatchReader() service.AdminHoldBatchReader { return s }
func (s *holdBatchAdmin) ListLateHoldCharges(context.Context, int) ([]service.LateHoldCharge, error) {
	return []service.LateHoldCharge{{Type: "late_charge", UserID: 42}}, nil
}
func (s *holdBatchAdmin) ListHoldBatches(context.Context, int) ([]service.HoldBatch, error) {
	return []service.HoldBatch{{ID: uuid.New(), Count: 2, CanApply: true}}, nil
}
func (s *holdBatchAdmin) GetHoldBatch(_ context.Context, actor int64, id uuid.UUID) (*service.HoldBatch, error) {
	s.actor = actor
	return &service.HoldBatch{ID: id, Count: 2, CanApply: true, Items: []service.HoldBatchRow{{Reference: "verified-case"}}}, nil
}

type batchGrantStub struct {
	service.TotpCache
	service.UserRepository
	allowed bool
}

func (s *batchGrantStub) GetByID(_ context.Context, uid int64) (*service.User, error) {
	return &service.User{ID: uid, Role: service.RoleAdmin, Status: service.StatusActive, TotpEnabled: true}, nil
}
func (s *batchGrantStub) GetUserAvatar(context.Context, int64) (*service.UserAvatar, error) {
	return nil, nil
}
func (s *batchGrantStub) HasStepUpGrant(_ context.Context, uid int64, key string) (bool, error) {
	return s.allowed && uid == 7 && key == "reviewer-session", nil
}
func (s *holdBatchAdmin) PrepareHoldBatch(_ context.Context, actor int64, req service.HoldBatchRequest) (*service.HoldBatch, error) {
	s.calls++
	s.actor = actor
	return &service.HoldBatch{ID: req.ID, PreparedBy: actor}, nil
}
func (s *holdBatchAdmin) ApplyHoldBatch(_ context.Context, actor int64, id uuid.UUID, _ service.HoldBatchConfirmation) (*service.HoldBatch, error) {
	s.calls++
	s.actor = actor
	return &service.HoldBatch{ID: id, AppliedBy: actor}, nil
}

func (s *holdBatchAdmin) CanWaiveBalanceHolds() bool { return s.enabled }
func (s *holdBatchAdmin) BalanceHoldDetails(context.Context, int64, int, bool) (*service.BalanceHoldPage, error) {
	return &service.BalanceHoldPage{Mode: "postgres", Items: []service.BalanceHoldReview{{Reviewable: s.enabled}}}, nil
}
func (s *holdBatchAdmin) ListHoldWaivers(context.Context, int64, int) ([]service.HoldWaiverReceipt, error) {
	return nil, nil
}
func (s *holdBatchAdmin) WaiveBalanceHolds(_ context.Context, actor, uid int64, w service.HoldWaiverRequest) (*service.HoldWaiverReceipt, error) {
	s.calls++
	s.actor = actor
	return &service.HoldWaiverReceipt{ID: w.ID, UserID: uid, ActorID: actor}, nil
}

type holdLoadStub struct {
	service.ConcurrencyCache
	info *service.UserLoadInfo
	err  error
}

func (l *holdLoadStub) GetUsersLoadBatch(context.Context, []service.UserWithConcurrency) (map[int64]*service.UserLoadInfo, error) {
	return map[int64]*service.UserLoadInfo{42: l.info}, l.err
}

func TestHoldBatchAdminGuards(t *testing.T) {
	svc := &holdBatchAdmin{enabled: true}
	h := NewUserHandler(svc, nil, nil, nil, nil, nil, nil)
	const id = "10000000-0000-4000-8000-000000000001"
	digest := strings.Repeat("1", 64)
	prepare := `{"id":"` + id + `","verified":true,"items":[{"user_id":42,"reservation_id":"` + id + `","snapshot":"` + digest + `","reference":"proof-42"}]}`
	apply := `{"digest":"` + digest + `","verified":true,"confirm_drained":true}`
	uid := "42"
	waiver := `{"id":"` + id + `","reason":"legacy_holds","confirm_drained":true,"accept_cost":true,"expected_usd":"0.10000000","items":[{"reservation_id":"` + id + `","snapshot":"` + digest + `","error_id":77}]}`
	request := func(handler gin.HandlerFunc, body, role, method string, restricted bool, want int) string {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		verb := "POST"
		if body == "" {
			verb = "GET"
		}
		c.Request = httptest.NewRequest(verb, "/users/balance-reservation-batches", strings.NewReader(body))
		c.Params = gin.Params{{Key: "batch_id", Value: id}, {Key: "id", Value: uid}, {Key: "reservation_id", Value: id}}
		c.Set("auth_method", method)
		c.Set(middleware.ContextKeySessionID, "reviewer-session")
		c.Set(string(middleware.ContextKeyUserRole), role)
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7})
		if restricted {
			c.Request = c.Request.WithContext(adminaccess.WithPrincipal(t.Context(), &adminaccess.Principal{}))
		}
		handler(c)
		require.Equal(t, want, w.Code, w.Body.String())
		if want == 200 {
			require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		}
		return w.Body.String()
	}
	for _, handler := range []gin.HandlerFunc{h.ListHoldWaivers, h.WaiveBalanceHolds, h.ScanHoldBatch, h.ListLateHoldCharges, h.ListHoldBatches, h.GetHoldBatch, h.PrepareHoldBatch, h.ApplyHoldBatch} {
		request(handler, "", service.RoleUser, "jwt", false, 403)
		request(handler, "", service.RoleAdmin, "admin_api_key", false, 403)
		request(handler, "", service.RoleAdmin, "jwt", true, 403)
		request(handler, "", service.RoleAdmin, "mcp_oauth", false, 403)
	}
	require.Zero(t, svc.actor)
	request(h.ScanHoldBatch, "", service.RoleAdmin, "jwt", false, 200)
	require.EqualValues(t, 7, svc.actor)
	request(h.PrepareHoldBatch, strings.Replace(prepare, `"user_id":42`, `"user_id":7`, 1), service.RoleAdmin, "jwt", false, 403)
	request(h.PrepareHoldBatch, prepare+`{}`, service.RoleAdmin, "jwt", false, 400)
	request(h.PrepareHoldBatch, strings.Replace(prepare, `"reference"`, `"amount_usd":"1","reference"`, 1), service.RoleAdmin, "jwt", false, 400)
	request(h.ApplyHoldBatch, strings.Replace(apply, `"confirm_drained":true`, `"actor":8`, 1), service.RoleAdmin, "jwt", false, 400)
	request(h.ApplyHoldBatch, strings.Replace(apply, `"verified":true`, `"verified":false`, 1), service.RoleAdmin, "jwt", false, 400)
	// No TOTP dependency: even a full browser admin must not reach storage.
	request(h.PrepareHoldBatch, prepare, service.RoleAdmin, "jwt", false, 403)
	request(h.ApplyHoldBatch, apply, service.RoleAdmin, "jwt", false, 403)

	grants := &batchGrantStub{}
	h.userService = service.NewUserService(grants, nil, nil, nil)
	h.totpService = service.NewTotpService(grants, nil, grants, nil, nil, nil)
	request(h.PrepareHoldBatch, prepare, service.RoleAdmin, "jwt", false, 403)
	request(h.ApplyHoldBatch, apply, service.RoleAdmin, "jwt", false, 403)
	require.Zero(t, svc.calls)
	request(h.WaiveBalanceHolds, waiver, service.RoleAdmin, "jwt", false, 403)
	orphan := strings.Replace(waiver, `"error_id":77`, `"error_id":0`, 1)
	request(h.WaiveBalanceHolds, orphan, service.RoleAdmin, "jwt", false, 400)
	orphan = strings.Replace(orphan, `"reason":`, `"exception_kind":"orphan","risk_reference":"case-123","accept_unverified":true,"reason":`, 1)
	request(h.WaiveBalanceHolds, orphan, service.RoleAdmin, "jwt", false, 403)
	grants.allowed = true
	svc.enabled = false
	request(h.WaiveBalanceHolds, waiver, service.RoleAdmin, "jwt", false, 403)
	read := func(handler gin.HandlerFunc) string {
		return request(handler, "", service.RoleAdmin, "jwt", false, 200)
	}
	require.Contains(t, read(h.BalanceHoldAlerts), `"batches_enabled":false`)
	require.Contains(t, read(h.ListLateHoldCharges), `"type":"late_charge"`)
	scan := read(h.ScanHoldBatch)
	require.Contains(t, scan, `"local_review"`)
	require.NotContains(t, scan, "scan-fingerprint")
	require.NotContains(t, scan, "waiver-only-fingerprint")
	require.NotContains(t, scan, "exception-only-fingerprint")
	require.Contains(t, read(h.ListHoldBatches), `"can_apply":false`)
	detail := read(h.GetHoldBatch)
	require.Contains(t, detail, "verified-case")
	require.Contains(t, detail, `"can_apply":false`)
	request(h.PrepareHoldBatch, prepare, service.RoleAdmin, "jwt", false, 403)
	request(h.ApplyHoldBatch, apply, service.RoleAdmin, "jwt", false, 403)
	require.Zero(t, svc.calls)
	svc.enabled = true
	require.Contains(t, read(h.BalanceHoldAlerts), `"batches_enabled":true`)
	writable := read(h.ScanHoldBatch)
	require.Contains(t, writable, "scan-fingerprint")
	require.Contains(t, writable, "waiver-only-fingerprint")
	require.Contains(t, writable, "exception-only-fingerprint")
	require.Contains(t, read(h.GetHoldBatch), `"can_apply":true`)
	request(h.PrepareHoldBatch, prepare, service.RoleAdmin, "jwt", false, 200)
	require.EqualValues(t, 7, svc.actor)
	svc.actor = 0
	request(h.ApplyHoldBatch, apply, service.RoleAdmin, "jwt", false, 200)
	require.EqualValues(t, 7, svc.actor)
	require.Equal(t, 2, svc.calls)
	uid = "7"
	h.holdReads = holdReadGate{}
	self := read(h.BalanceHoldDetails)
	require.Contains(t, self, `"reviewable":true`)
	require.Contains(t, self, `"waiver_id":`)
	require.Contains(t, self, `"waiver_history":true`)
	approval := `{"kind":"confirmed_not_sent","reference":"fixture-7","amount_usd":"0.10000000","gateway_request_id":"local-7","confirm_drained":true,"error_id":77,"snapshot":"` + digest + `"}`
	selfBatch := strings.Replace(prepare, `"user_id":42`, `"user_id":7`, 1)
	grants.allowed = false
	request(h.ApproveBalanceHold, approval, service.RoleAdmin, "jwt", false, 403)
	request(h.WaiveBalanceHolds, waiver, service.RoleAdmin, "jwt", false, 403)
	request(h.PrepareHoldBatch, selfBatch, service.RoleAdmin, "jwt", false, 403)
	require.Equal(t, 2, svc.calls)
	grants.allowed = true
	request(h.ApproveBalanceHold, approval, service.RoleAdmin, "jwt", false, 200)
	request(h.PrepareHoldBatch, selfBatch, service.RoleAdmin, "jwt", false, 200)
	result := request(h.WaiveBalanceHolds, waiver, service.RoleAdmin, "jwt", false, 200)
	require.Contains(t, result, `"actor_id":7`)
	require.Contains(t, result, `"user_id":7`)
	uid = "42"
	request(h.WaiveBalanceHolds, strings.Replace(waiver, `"accept_cost":true`, `"accept_cost":false`, 1), service.RoleAdmin, "jwt", false, 400)
	request(h.WaiveBalanceHolds, strings.Replace(waiver, `"accept_cost":true`, `"actor_id":8`, 1), service.RoleAdmin, "jwt", false, 400)
	request(h.WaiveBalanceHolds, waiver, service.RoleAdmin, "jwt", false, 200)
	require.Contains(t, request(h.WaiveBalanceHolds, orphan, service.RoleAdmin, "jwt", false, 503), "HOLD_ACTIVITY_UNAVAILABLE")
	load := &holdLoadStub{info: &service.UserLoadInfo{UserID: 42, CurrentConcurrency: 1}}
	h.concurrencyService = service.NewConcurrencyService(load)
	require.Contains(t, request(h.WaiveBalanceHolds, orphan, service.RoleAdmin, "jwt", false, 409), "HOLD_ACTIVITY_BUSY")
	load.info = &service.UserLoadInfo{UserID: 42, WaitingCount: 1}
	request(h.WaiveBalanceHolds, orphan, service.RoleAdmin, "jwt", false, 409)
	load.err = context.DeadlineExceeded
	request(h.WaiveBalanceHolds, orphan, service.RoleAdmin, "jwt", false, 503)
	require.Equal(t, 6, svc.calls)
	load.err = nil
	load.info = &service.UserLoadInfo{UserID: 42}
	request(h.WaiveBalanceHolds, orphan, service.RoleAdmin, "jwt", false, 200)
	require.Equal(t, 7, svc.calls)
	require.EqualValues(t, 7, svc.actor)
}

func TestHoldReadGate(t *testing.T) {
	var g holdReadGate
	acquire := func(want bool) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		require.Equal(t, want, g.acquire(c))
		if !want {
			require.Equal(t, 429, w.Code)
			require.Equal(t, "1", w.Header().Get("Retry-After"))
		}
	}
	acquire(true)
	acquire(true)
	acquire(false)
	g.release()
	g.release()
	for range 6 {
		acquire(true)
		g.release()
	}
	acquire(false)
	g.window = time.Time{}
	acquire(true)
	g.release()
}

type holdInventoryAdmin struct {
	reservationSummaryAdmin
	query service.HoldAlertQuery
}

func (s *holdInventoryAdmin) BalanceHoldAlerts(_ context.Context, q service.HoldAlertQuery) ([]service.HoldAlert, error) {
	s.query = q
	return []service.HoldAlert{{UserID: 42, Count: 1, AgedCount: 0, TotalUsers: 1}}, nil
}

func TestHoldInventoryAdminFilter(t *testing.T) {
	svc := &holdInventoryAdmin{}
	h := NewUserHandler(svc, nil, nil, nil, nil, nil, nil)
	request := func(query string, want int) string {
		t.Helper()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/users/balance-reservation-alerts"+query, nil)
		c.Set("auth_method", service.AuditAuthMethodJWT)
		c.Set(string(middleware.ContextKeyUserRole), service.RoleAdmin)
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7})
		h.BalanceHoldAlerts(c)
		require.Equal(t, want, w.Code)
		return w.Body.String()
	}
	request("?page=2", 200)
	require.Equal(t, service.HoldAlertQuery{Offset: 20}, svc.query)
	result := request("?scope=all&user_id=42", 200)
	require.Equal(t, service.HoldAlertQuery{IncludeRecent: true, UserID: 42}, svc.query)
	require.Contains(t, result, `"total_users":1`)
	require.Contains(t, result, `"aged_count":0`)
	for _, bad := range []string{"?scope=wrong", "?user_id=0", "?user_id=abc", "?scope=all&user_id=-1"} {
		request(bad, 400)
	}
}
