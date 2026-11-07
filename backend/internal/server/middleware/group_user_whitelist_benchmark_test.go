//go:build unit

package middleware

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type whitelistBenchmarkRepository struct {
	service.GroupWhitelistRepository
	enabled bool
}

func (r *whitelistBenchmarkRepository) LoadSnapshot(_ context.Context, known int64, _ string) (*service.GroupWhitelistSnapshot, error) {
	if known == 1 {
		return &service.GroupWhitelistSnapshot{Revision: 1}, nil
	}
	members := make(map[int64]struct{}, service.MaxGroupWhitelistMembers)
	if r.enabled {
		for id := int64(1); id <= service.MaxGroupWhitelistMembers; id++ {
			members[id] = struct{}{}
		}
	}
	return &service.GroupWhitelistSnapshot{Revision: 1, Groups: map[int64]service.GroupWhitelistPolicy{
		20: {Enabled: r.enabled, Members: members},
	}}, nil
}

// BenchmarkGroupWhitelistHTTP compares the existing authentication/billing
// admission pipeline with a loopback simulated upstream. It is deliberately
// separate from a full gateway/provider performance or real SSE acceptance.
// Run with -benchtime=10000x -count=3 -cpu=8 on an otherwise idle machine.
func BenchmarkGroupWhitelistHTTP(b *testing.B) {
	gin.SetMode(gin.TestMode)
	for _, stream := range []bool{false, true} {
		protocol := "json"
		if stream {
			protocol = "sse"
		}
		for _, mode := range []string{"baseline", "disabled", "enabled_10000"} {
			b.Run(protocol+"/"+mode, func(b *testing.B) {
				var whitelist *service.GroupWhitelistService
				if mode != "baseline" {
					whitelist = service.NewGroupWhitelistService(&whitelistBenchmarkRepository{enabled: mode == "enabled_10000"})
					whitelist.Start(context.Background())
					b.Cleanup(whitelist.Stop)
				}
				cfg := &config.Config{RunMode: config.RunModeSimple}
				group := &service.Group{ID: 20, Platform: service.PlatformOpenAI, Status: service.StatusActive, Hydrated: true}
				user := &service.User{ID: 42, Status: service.StatusActive}
				key := &service.APIKey{ID: 100, Key: "benchmark-key", UserID: user.ID, User: user, GroupID: &group.ID, Group: group, Status: service.StatusActive}
				auth := service.NewAPIKeyService(&stubApiKeyRepo{getByKey: func(context.Context, string) (*service.APIKey, error) { return key, nil }}, nil, nil, nil, nil, nil, cfg)
				auth.SetGroupWhitelistService(whitelist)
				billing := service.ProvideBillingCacheService(nil, nil, nil, nil, nil, nil, cfg, nil, whitelist)
				b.Cleanup(billing.Stop)
				upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					if stream {
						firstChunk := "data: {\"delta\":\"token\"}\n\n"
						secondChunk := ": heartbeat\n\ndata: [DONE]\n\n"
						w.Header().Set("Content-Type", "text/event-stream")
						// A known length keeps the loopback stream reusable across
						// repeated benchmark iterations while retaining the first-byte
						// flush point used by the measurement.
						w.Header().Set("Content-Length", strconv.Itoa(len(firstChunk)+len(secondChunk)))
						_, _ = io.WriteString(w, firstChunk)
						if flusher, ok := w.(http.Flusher); ok {
							flusher.Flush()
						}
						_, _ = io.WriteString(w, secondChunk)
					} else {
						w.Header().Set("Content-Type", "application/json")
						_, _ = io.WriteString(w, `{"id":"local-simulated","output":[{"text":"token"}],"usage":{"total_tokens":1}}`)
					}
				}))
				defer upstream.Close()
				// Use an explicit loopback client instead of httputil's default
				// ReverseProxy transport. The latter can close a streamed upstream
				// connection while the benchmark client is still draining it on
				// Windows, which makes the harness measure transport churn rather
				// than admission latency.
				upstreamTransport := &http.Transport{
					MaxIdleConns:        128,
					MaxIdleConnsPerHost: 128,
					IdleConnTimeout:     30 * time.Second,
				}
				upstreamClient := &http.Client{Transport: upstreamTransport, Timeout: 10 * time.Second}
				defer upstreamTransport.CloseIdleConnections()
				router := gin.New()
				router.Use(gin.HandlerFunc(NewAPIKeyAuthMiddleware(auth, nil, cfg)))
				router.POST("/v1/responses", func(c *gin.Context) {
					if err := billing.CheckBillingEligibility(c.Request.Context(), user, key, group, nil, service.PlatformOpenAI); err != nil {
						c.Status(http.StatusForbidden)
						return
					}
					upstreamRequest, err := http.NewRequestWithContext(c.Request.Context(), c.Request.Method, upstream.URL, c.Request.Body)
					if err != nil {
						c.Status(http.StatusBadGateway)
						return
					}
					for name, values := range c.Request.Header {
						upstreamRequest.Header[name] = append([]string(nil), values...)
					}
					upstreamResponse, err := upstreamClient.Do(upstreamRequest)
					if err != nil {
						c.Status(http.StatusBadGateway)
						return
					}
					defer upstreamResponse.Body.Close()
					for name, values := range upstreamResponse.Header {
						c.Writer.Header()[name] = append([]string(nil), values...)
					}
					c.Status(upstreamResponse.StatusCode)
					buffer := make([]byte, 32*1024)
					for {
						n, readErr := upstreamResponse.Body.Read(buffer)
						if n > 0 {
							if _, writeErr := c.Writer.Write(buffer[:n]); writeErr != nil {
								return
							}
							if flusher, ok := c.Writer.(http.Flusher); ok {
								flusher.Flush()
							}
						}
						if readErr == io.EOF {
							return
						}
						if readErr != nil {
							return
						}
					}
				})
				server := httptest.NewServer(router)
				defer server.Close()
				transport := &http.Transport{MaxIdleConns: 32, MaxIdleConnsPerHost: 32}
				defer transport.CloseIdleConnections()
				client := &http.Client{Transport: transport, Timeout: 10 * time.Second}
				request := func() (time.Duration, time.Duration, bool) {
					req, err := http.NewRequest(http.MethodPost, server.URL+"/v1/responses", strings.NewReader(`{"model":"local-simulated","input":"test"}`))
					if err != nil {
						return 0, 0, false
					}
					req.Header.Set("Authorization", "Bearer benchmark-key")
					req.Header.Set("Content-Type", "application/json")
					start := time.Now()
					response, err := client.Do(req)
					if err != nil {
						return 0, 0, false
					}
					var first [1]byte
					_, firstErr := io.ReadFull(response.Body, first[:])
					firstByte := time.Since(start)
					_, readErr := io.Copy(io.Discard, response.Body)
					closeErr := response.Body.Close()
					return time.Since(start), firstByte, response.StatusCode == http.StatusOK && firstErr == nil && readErr == nil && closeErr == nil
				}
				for range 100 {
					_, _, ok := request()
					require.True(b, ok, "warmup must be authorized")
				}
				latencies, firstBytes := make([]time.Duration, b.N), make([]time.Duration, b.N)
				var index, failed atomic.Int64
				b.ReportAllocs()
				b.ResetTimer()
				b.RunParallel(func(pb *testing.PB) {
					for pb.Next() {
						i := index.Add(1) - 1
						latency, firstByte, ok := request()
						latencies[i], firstBytes[i] = latency, firstByte
						if !ok {
							failed.Add(1)
						}
					}
				})
				b.StopTimer()
				require.Zero(b, failed.Load(), "all measured requests must reach the simulated upstream")
				sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
				sort.Slice(firstBytes, func(i, j int) bool { return firstBytes[i] < firstBytes[j] })
				b.ReportMetric(float64(latencies[(len(latencies)-1)*95/100].Nanoseconds())/1000, "p95-us")
				b.ReportMetric(float64(latencies[(len(latencies)-1)*99/100].Nanoseconds())/1000, "p99-us")
				b.ReportMetric(float64(firstBytes[(len(firstBytes)-1)*99/100].Nanoseconds())/1000, "first-byte-p99-us")
				b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "requests/s")
			})
		}
	}
}
