package handler

import (
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/liveusage"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGatewayLiveUsageRouteScopes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		method, path string
		active       bool
	}{
		{"POST", "/v1/messages", true},
		{"POST", "/v1/systemone", true},
		{"POST", "/antigravity/v1/messages", true},
		{"POST", "/v1/responses", true},
		{"POST", "/v1/responses/compact", true},
		{"POST", "/v1/chat/completions", true},
		{"POST", "/v1/embeddings", true},
		{"POST", "/v1/images/generations", true},
		{"POST", "/v1/images/edits", true},
		{"POST", "/v1beta/models/gemini:streamGenerateContent", true},
		{"POST", "/v1beta/models/gemini:embedContent", true},
		{"GET", "/v1/responses", true},
		{"POST", "/v1/tts", true},
		{"POST", "/v1/messages/count_tokens", false},
		{"POST", "/v1/images/generations/async", false},
		{"POST", "/v1/images/batches", false},
		{"POST", "/v1/videos", false},
		{"POST", "/v1/responses/resp_123/cancel", false},
		{"POST", "/v1beta/models/gemini:countTokens", false},
		{"GET", "/v1/models", false},
		{"GET", "/v1/images/generations/async/123", false},
		{"POST", "/api/v1/auth/login", false},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			var counter liveusage.Counter
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(tc.method, tc.path, nil)
			finish := scopeGatewayLiveUsage(c, &counter)
			defer finish()
			require.Zero(t, counter.Count(), "admission and waiting must not count")
			liveusage.MarkActive(c.Request.Context())
			if tc.active {
				require.EqualValues(t, 1, counter.Count())
			} else {
				require.Zero(t, counter.Count())
			}
			finish()
			require.Zero(t, counter.Count())
		})
	}
}
