package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGatewayPerformanceWriterPreservesBytesAndFlushes(t *testing.T) {
	for _, payload := range []string{
		`{"type":"response.output_text.delta","delta":"hello"}`,
		`{"type":"content_block_delta","delta":{"type":"text_delta","text":"hello"}}`,
		`{"choices":[{"delta":{"content":"hello"}}]}`,
		`{"candidates":[{"content":{"parts":[{"text":"hello"}]}}]}`,
	} {
		t.Run(payload, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			raw := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(raw)
			p := service.NewGatewayPerformance(time.Now().Add(-time.Second), true)
			w := &gatewayPerformanceWriter{ResponseWriter: c.Writer, performance: p}
			w.Header().Set("Content-Type", "text/event-stream")
			prefix := ": ping\n\nevent: ping\ndata: {\"type\":\"ping\"}\n\ndata: {\"type\":\"response.created\"}\n\n"
			_, err := w.WriteString(prefix)
			require.NoError(t, err)
			w.Flush()
			require.False(t, w.outputFlushed)
			sse := "data: " + payload + "\n\n"
			for _, part := range []string{sse[:5], sse[5 : len(sse)-1], sse[len(sse)-1:]} {
				_, err = w.Write([]byte(part))
				require.NoError(t, err)
			}
			require.False(t, w.outputFlushed, "writing is distinct from flushing")
			w.Flush()
			require.True(t, w.outputFlushed)
			require.Equal(t, prefix+sse, raw.Body.String())
			require.True(t, raw.Flushed)
		})
	}
}

type gatewayPerformanceFailWriter struct{ gin.ResponseWriter }

func (w gatewayPerformanceFailWriter) Write([]byte) (int, error) {
	return 0, errors.New("client disconnected")
}
func (w gatewayPerformanceFailWriter) WriteString(string) (int, error) {
	return 0, errors.New("client disconnected")
}

func TestGatewayPerformanceWriterRejectsFailedWritesAndHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	w := &gatewayPerformanceWriter{ResponseWriter: gatewayPerformanceFailWriter{c.Writer}, performance: service.NewGatewayPerformance(time.Now(), true)}
	w.Header().Set("Content-Type", "text/event-stream")
	_, err := w.WriteString("data: {\"type\":\"response.output_text.delta\",\"delta\":\"hello\"}\n\n")
	require.Error(t, err)
	w.Flush()
	require.False(t, w.outputFlushed)
}

func TestGatewayPerformanceWriterBoundedProbeRecoversAfterOversizedMetadata(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	w := &gatewayPerformanceWriter{ResponseWriter: c.Writer, performance: service.NewGatewayPerformance(time.Now(), true)}
	w.Header().Set("Content-Type", "text/event-stream")
	for i := 0; i < 100; i++ {
		_, _ = w.WriteString(": " + string(make([]byte, 4096)))
	}
	require.LessOrEqual(t, len(w.line), gatewayPerformanceProbeLimit)
	_, _ = w.WriteString("\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"hello\"}}]}\n\n")
	w.Flush()
	require.True(t, w.outputFlushed)
}

func TestGatewayPerformanceWriterLargeFragmentedOutput(t *testing.T) {
	for _, data := range []string{
		`{"type":"response.output_text.delta","delta":"` + strings.Repeat("hello", 40000) + `"}`,
		`{"candidates":[{"content":{"parts":[{"inlineData":{"data":"` + strings.Repeat("a", 200000) + `"}}]}}]}`,
	} {
		gin.SetMode(gin.TestMode)
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		w := &gatewayPerformanceWriter{ResponseWriter: c.Writer, performance: service.NewGatewayPerformance(time.Now(), true)}
		w.Header().Set("Content-Type", "text/event-stream")
		wire := "data: " + data + "\n\n"
		for len(wire) > 0 {
			n := min(len(wire), 4096)
			_, err := w.WriteString(wire[:n])
			require.NoError(t, err)
			require.LessOrEqual(t, len(w.line), gatewayPerformanceProbeLimit)
			wire = wire[n:]
		}
		w.Flush()
		if !w.outputFlushed {
			t.Logf("line=%q discard=%v pending=%v data=%q", w.line, w.discardLine, w.pendingOutput, w.data)
		}
		require.True(t, w.outputFlushed, "large fragmented model content must not be mistaken for an empty stream")
	}
}

func TestGatewayPerformanceMiddlewareBeforeAuthAndNonApplicableRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(GatewayPerformanceMiddleware(nil))
	router.POST("/v1/messages", func(c *gin.Context) {
		require.NotNil(t, service.GatewayPerformanceFromContext(c.Request.Context()))
		c.Header("Content-Type", "text/event-stream")
		_, _ = c.Writer.WriteString("data: {\"type\":\"content_block_delta\",\"delta\":{\"text\":\"hello\"}}\n\n")
		c.Writer.Flush()
	})
	router.GET("/v1/responses", func(c *gin.Context) {
		require.Nil(t, service.GatewayPerformanceFromContext(c.Request.Context()))
		c.Status(101)
	})
	router.POST("/v1/images/generations", func(c *gin.Context) {
		require.Nil(t, service.GatewayPerformanceFromContext(c.Request.Context()))
		c.Status(200)
	})
	for _, tc := range []struct {
		method, path string
		code         int
	}{{"POST", "/v1/messages", 200}, {"GET", "/v1/responses", 101}, {"POST", "/v1/images/generations", 200}} {
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, httptest.NewRequest(tc.method, tc.path, nil))
		require.Equal(t, tc.code, resp.Code)
	}
}

func TestGatewayPerformanceUsageContextSurvivesWorkerQueue(t *testing.T) {
	parent := service.WithGatewayPerformance(context.Background(), service.NewGatewayPerformance(time.Now(), true))
	base, cancel := context.WithCancel(context.Background())
	defer cancel()
	task, _ := wrapUsageRecordTaskContext(parent, func(ctx context.Context) {
		require.Equal(t, base.Done(), ctx.Done())
		require.NotSame(t, base, ctx, "the immutable metrics snapshot must be copied into the independent worker context")
	})
	task(base)
}

var _ http.Flusher = (*gatewayPerformanceWriter)(nil)
