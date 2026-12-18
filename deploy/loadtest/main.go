package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

type stringList []string

func (s *stringList) String() string         { return strings.Join(*s, ",") }
func (s *stringList) Set(value string) error { *s = append(*s, value); return nil }

func newFlags(name string) *flag.FlagSet {
	f := flag.NewFlagSet(name, flag.ContinueOnError)
	f.SetOutput(io.Discard)
	return f
}

var errAlreadyReported = errors.New("failure_or_unverified_status_is_in_json")

func checkURL(raw string, base bool) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		(u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("url_requires_http_or_https_without_credentials_query_or_fragment")
	}
	if base {
		u.Path = strings.TrimSuffix(u.Path, "/")
		u.Path = strings.TrimSuffix(u.Path, "/v1")
	}
	return strings.TrimRight(u.String(), "/"), nil
}

func partition(total uint64, shards, index int) uint64 {
	n := total / uint64(shards)
	if uint64(index) < total%uint64(shards) {
		n++
	}
	return n
}

func validate(c *Config) error {
	if c.Shards < 1 || c.Shards > 10000 || c.ShardIndex < 0 || c.ShardIndex >= c.Shards ||
		c.Concurrency < c.Shards || c.Concurrency > 500000 ||
		c.MaxLocalConcurrency < 1 || c.MaxLocalConcurrency > 20000 {
		return errors.New("invalid_concurrency_or_sharding_max_cluster_500000_max_local_20000")
	}
	c.LocalConcurrency = int(partition(uint64(c.Concurrency), c.Shards, c.ShardIndex))
	c.LocalRequests = partition(c.Requests, c.Shards, c.ShardIndex)
	if c.LocalConcurrency > c.MaxLocalConcurrency {
		return errors.New("local_concurrency_exceeds_budget_add_shards_or_explicitly_raise_max_local_concurrency")
	}
	if c.Requests > 0 && c.Requests < uint64(c.Shards) {
		return errors.New("requests_must_cover_every_shard")
	}
	if c.Duration <= 0 && c.Requests == 0 {
		return errors.New("set_a_positive_requests_or_duration_bound")
	}
	if c.BufferBudgetBytes == 0 {
		c.BufferBudgetBytes = 512 << 20
	}
	perWorker := c.MaxResponseBytes
	if c.Stream {
		perWorker = int64(c.MaxEventBytes)*3 + 4096
	} else {
		perWorker *= 2 // io.ReadAll capacity may exceed the logical body limit.
	}
	if c.BufferBudgetBytes < 1<<20 || c.BufferBudgetBytes > 64<<30 ||
		int64(c.LocalConcurrency)*perWorker > c.BufferBudgetBytes {
		return errors.New("body_buffer_budget_exceeded_lower_response_or_event_limit_add_shards_or_raise_buffer_budget_bytes")
	}
	if c.Duration < 0 || c.Duration > 24*time.Hour || c.Ramp < 0 || c.Ramp > time.Hour ||
		(c.Duration > 0 && c.Ramp >= c.Duration) || c.Timeout <= 0 || c.Timeout > time.Hour ||
		c.Rate < 0 || c.Rate > 10000000 || math.IsNaN(c.Rate) || math.IsInf(c.Rate, 0) ||
		c.MaxResponseBytes < 1024 || c.MaxResponseBytes > 1<<30 || c.MaxEventBytes < 4096 || c.MaxEventBytes > 1<<24 ||
		int64(c.MaxEventBytes) > c.MaxResponseBytes {
		return errors.New("invalid_duration_rate_timeout_or_body_budget")
	}
	if c.Endpoint != "/v1/chat/completions" && c.Endpoint != "/v1/completions" && c.Endpoint != "/v1/responses" {
		return errors.New("supported_endpoints_are_chat_completions_completions_responses")
	}
	if strings.TrimSpace(c.Model) == "" {
		return errors.New("model_required_use_model_or_LOADTEST_MODEL")
	}
	var err error
	c.BaseURL, err = checkURL(c.BaseURL, true)
	if err != nil {
		return err
	}
	for i, target := range c.MetricsTargets {
		c.MetricsTargets[i], err = checkURL(target, false)
		if err != nil {
			return err
		}
	}
	if len(c.MetricsTargets) > 16 {
		return errors.New("at_most_16_metrics_targets")
	}
	return nil
}

func makePayload(c Config, file string, maxTokens int) ([]byte, error) {
	var payload map[string]any
	if file != "" {
		f, err := os.Open(file)
		if err != nil {
			return nil, errors.New("cannot_open_payload_file")
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
		if err != nil || len(data) > 1<<20 || json.Unmarshal(data, &payload) != nil || payload == nil {
			return nil, errors.New("payload_requires_json_object_under_1MiB")
		}
	} else {
		payload = map[string]any{}
		switch c.Endpoint {
		case "/v1/responses":
			payload["input"], payload["max_output_tokens"] = "Return the single word OK.", maxTokens
		case "/v1/completions":
			payload["prompt"], payload["max_tokens"] = "Return the single word OK.", maxTokens
		default:
			payload["messages"] = []any{map[string]string{"role": "user", "content": "Return the single word OK."}}
			payload["max_tokens"] = maxTokens
		}
	}
	payload["model"], payload["stream"] = c.Model, c.Stream
	return json.Marshal(payload)
}

func defaultRunID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return time.Now().UTC().Format("20060102T150405") + "-" + hex.EncodeToString(b)
}

func runCommand(args []string) error {
	f := newFlags("run")
	c := Config{}
	f.StringVar(&c.BaseURL, "base-url", os.Getenv("LOADTEST_BASE_URL"), "gateway root or /v1 root")
	f.StringVar(&c.Endpoint, "endpoint", "/v1/chat/completions", "full /v1 endpoint")
	f.StringVar(&c.Model, "model", os.Getenv("LOADTEST_MODEL"), "gateway model")
	f.BoolVar(&c.Stream, "stream", true, "use SSE")
	f.IntVar(&c.Concurrency, "concurrency", 8, "cluster simultaneous-request target")
	f.Uint64Var(&c.Requests, "requests", 64, "cluster total request cap; zero requires duration")
	f.DurationVar(&c.Duration, "duration", 0, "stop all requests at elapsed duration (includes ramp)")
	f.DurationVar(&c.Ramp, "ramp", 0, "linearly start workers over this period")
	f.StringVar(&c.DrainFile, "drain-file", "", "optional local marker file: stop new starts, keep active requests until their existing deadlines")
	f.Float64Var(&c.Rate, "rate", 0, "cluster maximum request starts/sec; zero is closed loop")
	f.IntVar(&c.Shards, "shards", 1, "generator count")
	f.IntVar(&c.ShardIndex, "shard-index", 0, "zero based generator index")
	f.IntVar(&c.MaxLocalConcurrency, "max-local-concurrency", 2000, "explicit local resource budget (max 20000)")
	f.DurationVar(&c.Timeout, "timeout", 2*time.Minute, "per request timeout")
	f.Int64Var(&c.MaxResponseBytes, "max-response-bytes", 16<<20, "max streamed or JSON response bytes")
	f.IntVar(&c.MaxEventBytes, "max-event-bytes", 64<<10, "max SSE line/event bytes")
	f.Int64Var(&c.BufferBudgetBytes, "buffer-budget-bytes", 512<<20, "budget for local worst-case body/event buffers (excludes JSON tree, transport, runtime)")
	f.StringVar(&c.EnvironmentLabel, "environment", "unspecified", "same environment label for baseline/candidate")
	var metrics stringList
	f.Var(&metrics, "metrics-url", "repeat for each direct Pod/exporter scrape URL")
	apiKeyEnv := f.String("api-key-env", "LOADTEST_API_KEY", "environment variable holding gateway key")
	apiKeyFile := f.String("api-key-file", "", "restricted one-API-key-per-line file; requires at least one unique key per concurrent request")
	metricsKeyEnv := f.String("metrics-token-env", "LOADTEST_METRICS_TOKEN", "environment variable holding metrics bearer token")
	out := f.String("out", "-", "JSON report file (must not exist), or - for stdout")
	auditPath := f.String("audit-log", "", "optional new NDJSON request audit file")
	payloadFile := f.String("payload-file", "", "custom JSON object; model and stream are set from flags")
	maxTokens := f.Int("max-output-tokens", 32, "default payload output-token limit")
	runID := f.String("run-id", defaultRunID(), "shared across shards, unique per baseline/candidate")
	startAt := f.String("start-at", "", "shared UTC RFC3339 start (sync generator clocks)")
	if err := f.Parse(args); err != nil || f.NArg() != 0 {
		return errors.New("invalid_run_arguments_use_help")
	}
	if safeID(*runID) != *runID || len(*runID) > 80 || len(*runID) == 0 {
		return errors.New("run_id_requires_1_to_80_identifier_characters")
	}
	if *maxTokens < 1 || *maxTokens > 32768 {
		return errors.New("max_output_tokens_requires_1_to_32768")
	}
	c.MetricsTargets = metrics
	c.AuditEnabled = *auditPath != ""
	if *startAt != "" {
		var err error
		c.StartAt, err = time.Parse(time.RFC3339, *startAt)
		if err != nil || time.Until(c.StartAt) < -time.Second || time.Until(c.StartAt) > time.Hour {
			return errors.New("start_at_requires_RFC3339_within_the_next_hour")
		}
	}
	if err := validate(&c); err != nil {
		return err
	}
	apiKeys, err := loadAPIKeyPool(os.Getenv(*apiKeyEnv), *apiKeyFile)
	if err != nil {
		return err
	}
	if *apiKeyFile != "" {
		if err := validateAPIKeyPool(apiKeys, c.Concurrency); err != nil {
			return err
		}
	}
	payload, err := makePayload(c, *payloadFile, *maxTokens)
	if err != nil {
		return err
	}
	hash := sha256.Sum256(payload)
	c.PayloadSHA256 = hex.EncodeToString(hash[:])
	var audit *os.File
	var output *os.File
	if *out != "" && *out != "-" {
		output, err = os.OpenFile(*out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return errors.New("cannot_create_output_use_a_new_path")
		}
		defer output.Close()
	}
	if *auditPath != "" {
		audit, err = os.OpenFile(*auditPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return errors.New("cannot_create_audit_log_use_a_new_path")
		}
		defer audit.Close()
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	report := runLoad(ctx, c, payload, apiKeys, os.Getenv(*metricsKeyEnv), *runID, "authenticated_gateway", audit)
	if audit != nil && audit.Sync() != nil {
		report.Summary.Errors["audit_sync_error"]++
		report.Interrupted = true
	}
	if output != nil {
		encoder := json.NewEncoder(output)
		encoder.SetIndent("", "  ")
		if encoder.Encode(report) != nil || output.Sync() != nil {
			return errors.New("cannot_write_output")
		}
	} else if err := writeJSON(*out, report); err != nil {
		return err
	}
	if report.Interrupted || report.Summary.Failed > 0 || report.Summary.Errors["audit_write_error"] > 0 {
		return errAlreadyReported
	}
	return nil
}

const help = `ModuRelay capacity harness (Go standard library)

Commands:
  run       Authenticated gateway SSE/JSON load; API key only from environment.
  merge     Merge --in shard.json (repeat) into --out cluster.json.
  check-mixed-sse  --ordinary ordinary.json --reserved reserved.json
                   --window-start 2026-12-16T09:10:00Z --hold 10m --out overlap.json
                   Defaults: --site-min 400000 --ordinary-min 340000 --reserved-min 60000
                   --require-no-errors also checks both full runs (including ramp and drain).
  compare   --baseline a.json --candidate b.json --out comparison.json
            [--billing-audit external-audit.json]
  selftest  Local authenticated synthetic server, six API/mode cases.
            --out-dir results/new-synthetic-directory [--requests 96 --concurrency 8]
  fault-proxy  Optional loopback TCP delay/disconnect fixture for isolated DB/Redis.
            --upstream 127.0.0.1:15432 --listen 127.0.0.1:15433
            --mode delay --latency 100ms --fault-after 10s --fault-duration 10s
            --duration 1m --max-connections 64 --out fault.json

Run example:
  capacity-loadtest run --base-url http://127.0.0.1:8080 --model MODEL
    --endpoint /v1/responses --stream=true --concurrency 8 --requests 64
    --api-key-env LOADTEST_API_KEY --out run.json

Run options: --duration 10m --requests 0 --ramp 1m --rate 1000
  --shards 10 --shard-index 0 --start-at 2026-11-07T12:00:00Z
  --run-id unique-id --max-local-concurrency 2000 --timeout 2m
  --drain-file /private/run/stop (optional marker; existing requests drain)
  --max-response-bytes 16777216 --max-event-bytes 65536
  --buffer-budget-bytes 536870912
  --payload-file request.json --max-output-tokens 32 --audit-log requests.ndjson
  --metrics-url http://pod:8080/metrics/instance (repeat, <=16 targets)
  --metrics-token-env LOADTEST_METRICS_TOKEN --environment staging-spec-v1

--concurrency/--requests/--rate are CLUSTER totals partitioned across shards.
--duration is a hard deadline including ramp; cancellations are failures and
may already have been billed. This is a bounded closed-loop generator with
an optional start-rate ceiling; it does not correct coordinated omission.
No retries. No keys, prompts, bodies or upstream error text in output.
Read deploy/loadtest/README.md before target-scale or fault-injection runs.
`

func main() {
	if len(os.Args) < 2 || os.Args[1] == "help" || os.Args[1] == "--help" || os.Args[1] == "-h" ||
		(len(os.Args) > 2 && (os.Args[2] == "--help" || os.Args[2] == "-h")) {
		fmt.Print(help)
		return
	}
	var err error
	switch os.Args[1] {
	case "run":
		err = runCommand(os.Args[2:])
	case "merge":
		err = mergeCommand(os.Args[2:])
	case "check-mixed-sse":
		err = checkMixedSSECommand(os.Args[2:])
	case "compare":
		err = compareCommand(os.Args[2:])
	case "selftest":
		err = selftestCommand(os.Args[2:])
	case "fault-proxy":
		err = faultProxyCommand(os.Args[2:])
	default:
		err = errors.New("unknown_command_use_help")
	}
	if err != nil {
		if !errors.Is(err, errAlreadyReported) {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(1)
	}
}
