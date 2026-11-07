package main

import (
	"bufio"
	"context"
	"io"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

type MetricSnapshot struct {
	Status      string             `json:"status"`
	CapturedAt  time.Time          `json:"captured_at"`
	Values      map[string]float64 `json:"values"`
	Unavailable []string           `json:"unavailable"`
	Error       string             `json:"error,omitempty"`
}

type MetricPair struct {
	Target string         `json:"target"`
	Before MetricSnapshot `json:"before"`
	After  MetricSnapshot `json:"after"`
}

var metricCategories = map[string][]string{
	"gateway_cpu":        {"process_cpu_seconds_total", "modurelay_cluster_cpu_usage_percent"},
	"gateway_memory":     {"process_resident_memory_bytes", "go_memstats_heap_alloc_bytes", "go_memory_classes_heap_objects_bytes", "modurelay_cluster_memory_"},
	"gateway_goroutines": {"go_goroutines", "modurelay_cluster_goroutines"},
	"gateway_active":     {"modurelay_instance_active_"},
	"database_pool":      {"modurelay_db_pool_", "modurelay_database_pool_"},
	"redis_pool":         {"modurelay_redis_pool_"},
	"billing_background": {"modurelay_billing_", "modurelay_ops_billing_"},
	"database_cpu":       {"pg_cpu_", "postgres_cpu_"},
	"database_qps":       {"pg_stat_database_xact_commit", "pg_stat_database_xact_rollback"},
	"database_locks":     {"pg_locks_count", "pg_stat_activity_waiting"},
	"redis_latency":      {"redis_commands_duration_seconds_total", "redis_commands_processed_total"},
}

func selectedMetric(name string) bool {
	for _, prefixes := range metricCategories {
		for _, prefix := range prefixes {
			if strings.HasPrefix(name, prefix) {
				return true
			}
		}
	}
	return false
}

func scrape(parent context.Context, target, key string) MetricSnapshot {
	s := MetricSnapshot{Status: "unavailable", CapturedAt: time.Now().UTC(), Values: make(map[string]float64)}
	finish := func() MetricSnapshot {
		for category, prefixes := range metricCategories {
			present := false
			for name := range s.Values {
				for _, prefix := range prefixes {
					present = present || strings.HasPrefix(name, prefix)
				}
			}
			if !present {
				s.Unavailable = append(s.Unavailable, category)
			}
		}
		sort.Strings(s.Unavailable)
		return s
	}
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		s.Error = "metrics_transport_error"
		return finish()
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		s.Error = "metrics_http_error"
		return finish()
	}
	const maxBytes = 4 << 20
	reader := &io.LimitedReader{R: resp.Body, N: maxBytes + 1}
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 4096), 128<<10)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// Parse the metric name separately: label values may contain spaces.
		nameEnd := strings.IndexAny(line, "{ \t")
		if nameEnd < 0 {
			continue
		}
		name := line[:nameEnd]
		if !selectedMetric(name) {
			continue
		}
		rest := strings.TrimSpace(line[nameEnd:])
		if strings.HasPrefix(rest, "{") {
			quoted, escaped, end := false, false, -1
			for i, c := range rest {
				if escaped {
					escaped = false
					continue
				}
				if c == '\\' && quoted {
					escaped = true
					continue
				}
				if c == '"' {
					quoted = !quoted
				}
				if c == '}' && !quoted {
					end = i
					break
				}
			}
			if end < 0 {
				continue
			}
			rest = strings.TrimSpace(rest[end+1:])
		}
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			continue
		}
		v, err := strconv.ParseFloat(fields[0], 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		if _, exists := s.Values[name]; !exists && len(s.Values) >= 512 {
			s.Error = "metrics_selection_limit"
			break
		}
		// Deliberately discard labels: no request IDs, emails or keys in reports.
		s.Values[name] += v
	}
	if reader.N == 0 {
		s.Error = "metrics_body_limit"
	}
	if scanner.Err() != nil {
		s.Error = "metrics_parse_error"
	}
	if len(s.Values) > 0 {
		s.Status = "ok"
	}
	if s.Error != "" && len(s.Values) > 0 {
		s.Status = "partial"
	}
	return finish()
}
