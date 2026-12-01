package handler

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/cryptorecharge"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestCryptoRechargeCreateOrderRejectsClosedAdminSwitch(t *testing.T) {
	for _, tc := range []struct {
		name, entry, balanceDisabled string
	}{
		{"chain recharge disabled", "false", "false"},
		{"site balance recharge disabled", "true", "true"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })
			const requestID = "11111111-1111-4111-8111-111111111111"
			mock.ExpectQuery(`FROM crypto_recharge_orders WHERE user_id=\$1 AND request_id=\$2`).
				WithArgs(int64(1), requestID).WillReturnError(sql.ErrNoRows)
			mock.ExpectQuery(`SELECT value FROM settings WHERE key=\$1`).
				WithArgs(cryptorecharge.EnabledSettingKey, payment.BalancePayDisabledSettingKey).
				WillReturnRows(sqlmock.NewRows([]string{"entry", "balance_disabled"}).AddRow(tc.entry, tc.balanceDisabled))
			svc := cryptorecharge.NewService(db, cryptorecharge.Options{Enabled: true}, nil, nil, nil)
			h := NewCryptoRechargeHandler(svc, nil, nil)

			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 1})
			c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/crypto-recharge/orders", strings.NewReader(
				`{"amount_cny":"50.00","request_id":"`+requestID+`","quote_id":"`+strings.Repeat("a", 64)+`"}`))
			c.Request.Header.Set("Content-Type", "application/json")
			h.CreateOrder(c)

			require.Equal(t, http.StatusForbidden, rec.Code)
			var body struct {
				Reason string `json:"reason"`
			}
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			require.Equal(t, "crypto_disabled", body.Reason)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestCryptoRechargeAdminCannotBypassSessionAndStepUp(t *testing.T) {
	svc := cryptorecharge.NewService(nil, cryptorecharge.Options{}, nil, nil, nil)
	svc.AttachControl(nil, nil)
	h := NewCryptoRechargeHandler(svc, nil, nil)
	for _, tc := range []struct {
		role, method string
		status       int
		reason       string
	}{
		{"user", "jwt", http.StatusForbidden, "chain_admin_session_required"},
		{"admin", "admin_api_key", http.StatusForbidden, "chain_admin_session_required"},
		{"admin", "jwt", http.StatusServiceUnavailable, "STEP_UP_UNAVAILABLE"},
	} {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 1})
		c.Set(string(middleware.ContextKeyUserRole), tc.role)
		c.Set("auth_method", tc.method)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/crypto-recharge/profiles", strings.NewReader(`{"client_secret":"fixture-that-must-never-echo"}`))
		c.Request.Header.Set("Content-Type", "application/json")
		h.SaveProfile(c)
		require.Equal(t, tc.status, rec.Code)
		require.Contains(t, rec.Body.String(), tc.reason)
		require.NotContains(t, rec.Body.String(), "fixture-that-must-never-echo")
	}
}

func TestCryptoRechargeAdminHistoryRequiresAdminSessionAndRecheckRequiresStepUp(t *testing.T) {
	svc := cryptorecharge.NewService(nil, cryptorecharge.Options{}, nil, nil, nil)
	svc.AttachControl(nil, nil)
	h := NewCryptoRechargeHandler(svc, nil, nil)
	for _, method := range []string{"", "admin_api_key"} {
		for _, handler := range []gin.HandlerFunc{h.AdminOrderHistory, h.AdminOrderDetail, h.AdminDashboard, h.ReconcileOrder} {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/crypto-recharge/orders/history", nil)
			if method != "" {
				c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 1})
				c.Set(string(middleware.ContextKeyUserRole), "admin")
				c.Set("auth_method", method)
			}
			handler(c)
			want := http.StatusForbidden
			if method == "" {
				want = http.StatusUnauthorized
			}
			require.Equal(t, want, rec.Code)
			require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		}
	}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 1})
	c.Set(string(middleware.ContextKeyUserRole), "admin")
	c.Set("auth_method", "jwt")
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/crypto-recharge/orders/11111111-1111-4111-8111-111111111111/reconcile", nil)
	h.ReconcileOrder(c)
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	require.Contains(t, rec.Body.String(), "STEP_UP_UNAVAILABLE")
}
