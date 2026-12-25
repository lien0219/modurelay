//go:build unit

package admin

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type reservationSummaryAdmin struct {
	stubAdminService
	calls int
	err   error
}

func (s *reservationSummaryAdmin) GetBalanceReservationSummary(context.Context, int64) (*service.BalanceReservationSummary, error) {
	s.calls++
	return &service.BalanceReservationSummary{Balance: "5.49749626", Reserved: "5.49750833", Available: "-0.00001207", Count: 150, OlderThan2h: 150}, s.err
}

func TestAdminBalanceHistoryReservationSummary(t *testing.T) {
	svc := &reservationSummaryAdmin{}
	h := NewUserHandler(svc, nil, nil, nil, nil, nil, nil)
	get := func(withSummary, restricted bool) string {
		path := "/users/138/balance-history"
		if withSummary {
			path += "?include_reservations=true"
		}
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Params = gin.Params{{Key: "id", Value: "138"}}
		c.Request = httptest.NewRequest("GET", path, nil)
		if restricted {
			c.Request = c.Request.WithContext(adminaccess.WithPrincipal(c.Request.Context(), &adminaccess.Principal{}))
		}
		h.GetBalanceHistory(c)
		require.Equal(t, 200, w.Code)
		require.Contains(t, w.Body.String(), `"total_recharged":100`)
		return w.Body.String()
	}
	require.NotContains(t, get(false, false), "reservation_summary")
	require.NotContains(t, get(true, true), "reservation_summary")
	require.Zero(t, svc.calls)
	require.Contains(t, get(true, false), `"available":"-0.00001207"`)
	svc.err = context.DeadlineExceeded
	require.Contains(t, get(true, false), `"reservation_summary":null`)
}

func (s *reservationSummaryAdmin) BalanceHoldAlerts(context.Context, service.HoldAlertQuery) ([]service.HoldAlert, error) {
	return []service.HoldAlert{{UserID: 42}}, nil
}
func (s *reservationSummaryAdmin) BalanceHoldDetails(context.Context, int64, int, bool) (*service.BalanceHoldPage, error) {
	s.calls++
	return &service.BalanceHoldPage{Mode: "postgres", Items: []service.BalanceHoldReview{{ReservationID: "one"}}}, nil
}
func (s *reservationSummaryAdmin) ApproveBalanceHold(context.Context, int64, uuid.UUID, int64, service.BalanceHoldApproval) error {
	s.calls++
	return nil
}
func TestHoldManagementAdminScope(t *testing.T) {
	for _, tt := range []struct {
		name, role, method string
		restricted, write  bool
		want               int
	}{
		{"guest", "", "", false, false, 403}, {"ordinary", service.RoleUser, "jwt", false, false, 403}, {"scoped", service.RoleAdmin, "jwt", true, false, 403},
		{"machine", service.RoleAdmin, "admin_api_key", false, true, 403}, {"admin", service.RoleAdmin, "jwt", false, false, 200},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc := &reservationSummaryAdmin{}
			h := NewUserHandler(svc, nil, nil, nil, nil, nil, nil)
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("GET", "/users/42/balance-reservations", nil)
			c.Params = gin.Params{{Key: "id", Value: "42"}}
			c.Set("auth_method", tt.method)
			c.Set(string(middleware.ContextKeyUserRole), tt.role)
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7})
			if tt.restricted {
				c.Request = c.Request.WithContext(adminaccess.WithPrincipal(t.Context(), &adminaccess.Principal{}))
			}
			if tt.write {
				h.ApproveBalanceHold(c)
			} else {
				h.BalanceHoldDetails(c)
			}
			require.Equal(t, tt.want, w.Code)
			require.Equal(t, tt.want == 200, svc.calls == 1)
		})
	}
}
