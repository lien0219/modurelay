package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"time"
)

// This fixture exercises the generator itself. It has no database, routing,
// real model, billing or deployment behavior and cannot prove gateway capacity.
func syntheticHandler(key string, outputDelay, tailDelay time.Duration) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("Authorization") != "Bearer "+key {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if req.URL.Path == "/metrics/instance" {
			w.Header().Set("Content-Type", "text/plain")
			fmt.Fprintln(w, "go_goroutines 12\nmodurelay_db_pool_wait_total 3\nmodurelay_db_pool_open_connections 2")
			return
		}
		if req.Method != http.MethodPost || (req.URL.Path != "/v1/chat/completions" && req.URL.Path != "/v1/completions" && req.URL.Path != "/v1/responses") {
			http.NotFound(w, req)
			return
		}
		var payload map[string]any
		if json.NewDecoder(http.MaxBytesReader(w, req.Body, 1<<20)).Decode(&payload) != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		w.Header().Set("X-Request-ID", req.Header.Get("X-Request-ID"))
		stream, _ := payload["stream"].(bool)
		if !stream {
			if !waitUntil(req.Context(), time.Now().Add(outputDelay)) {
				return
			}
			w.Header().Set("Content-Type", "application/json")
			switch req.URL.Path {
			case "/v1/responses":
				fmt.Fprintln(w, `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"OK"}]}]}`)
			case "/v1/completions":
				fmt.Fprintln(w, `{"choices":[{"text":"OK","finish_reason":"stop"}]}`)
			default:
				fmt.Fprintln(w, `{"choices":[{"message":{"role":"assistant","content":"OK"},"finish_reason":"stop"}]}`)
			}
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		flush := w.(http.Flusher)
		fmt.Fprint(w, ": keepalive\n\nevent: metadata\ndata: {\"type\":\"response.created\"}\n\n")
		if req.URL.Path == "/v1/chat/completions" {
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"role\":\"assistant\",\"content\":\"\",\"reasoning_content\":\"private reasoning\"}}]}\n\n")
		}
		flush.Flush()
		if !waitUntil(req.Context(), time.Now().Add(outputDelay)) {
			return
		}
		switch req.URL.Path {
		case "/v1/responses":
			fmt.Fprint(w, "event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"OK\"}\n\n")
		case "/v1/completions":
			fmt.Fprint(w, "data: {\"choices\":[{\"text\":\"OK\"}]}\n\n")
		default:
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"OK\"}}]}\n\n")
		}
		flush.Flush()
		if !waitUntil(req.Context(), time.Now().Add(tailDelay)) {
			return
		}
		if req.URL.Path == "/v1/responses" {
			fmt.Fprint(w, "event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\"}}\n\n")
		} else {
			fmt.Fprint(w, "data: [DONE]\n\n")
		}
		flush.Flush()
	})
}

func selftestCommand(args []string) error {
	f := newFlags("selftest")
	directory := f.String("out-dir", "", "new result directory")
	requests := f.Uint64("requests", 96, "requests per endpoint/mode")
	concurrency := f.Int("concurrency", 8, "simultaneous synthetic requests")
	delay := f.Duration("output-delay", 25*time.Millisecond, "delay from initial SSE metadata to output")
	tail := f.Duration("tail-delay", 10*time.Millisecond, "SSE delay from output to completion")
	if f.Parse(args) != nil || f.NArg() != 0 || *directory == "" || *requests < 1 || *requests > 100000 ||
		*concurrency < 1 || *concurrency > 128 || *delay < 0 || *delay > time.Second || *tail < 0 || *tail > time.Second {
		return errors.New("invalid_selftest_arguments_requires_new_out_dir_and_bounded_local_load")
	}
	if err := os.MkdirAll(filepath.Dir(*directory), 0700); err != nil {
		return errors.New("cannot_create_selftest_parent_directory")
	}
	if err := os.Mkdir(*directory, 0700); err != nil {
		return errors.New("selftest_out_dir_must_not_exist_and_parent_must_exist")
	}
	key := "synthetic-local-fixture"
	server := httptest.NewServer(syntheticHandler(key, *delay, *tail))
	defer server.Close()
	type caseResult struct {
		File      string    `json:"file"`
		Summary   Summary   `json:"summary"`
		Generator Generator `json:"generator"`
	}
	suite := struct {
		Evidence      string       `json:"evidence"`
		OutputDelayMS float64      `json:"configured_first_output_delay_ms"`
		TailDelayMS   float64      `json:"configured_tail_delay_ms"`
		Results       []caseResult `json:"results"`
		Status        string       `json:"status"`
		Capacity      string       `json:"capacity_verification"`
	}{Evidence: "synthetic_local_generator_protocol_check", OutputDelayMS: float64(*delay) / float64(time.Millisecond),
		TailDelayMS: float64(*tail) / float64(time.Millisecond), Status: "pass", Capacity: "unverified_no_real_gateway_database_billing_or_upstream"}
	for _, endpoint := range []string{"chat/completions", "completions", "responses"} {
		for _, stream := range []bool{true, false} {
			c := Config{BaseURL: server.URL, Endpoint: "/v1/" + endpoint, Model: "synthetic-model", Stream: stream,
				Concurrency: *concurrency, Requests: *requests, Shards: 1, MaxLocalConcurrency: 128,
				Timeout: 5 * time.Second, MaxResponseBytes: 1 << 20, MaxEventBytes: 64 << 10,
				EnvironmentLabel: "synthetic-local", MetricsTargets: []string{server.URL + "/metrics/instance"}}
			if err := validate(&c); err != nil {
				return err
			}
			payload, err := makePayload(c, "", 32)
			if err != nil {
				return err
			}
			hash := sha256.Sum256(payload)
			c.PayloadSHA256 = hex.EncodeToString(hash[:])
			name := map[string]string{"chat/completions": "chat", "completions": "completions", "responses": "responses"}[endpoint]
			if stream {
				name += "-sse"
			} else {
				name += "-json"
			}
			r := runLoad(context.Background(), c, payload, []string{key}, key, defaultRunID(), "synthetic_local", nil)
			if r.Summary.Failed > 0 || r.Summary.Succeeded != *requests {
				suite.Status = "fail"
			}
			if err := writeJSON(filepath.Join(*directory, name+".json"), r); err != nil {
				return err
			}
			suite.Results = append(suite.Results, caseResult{File: name + ".json", Summary: r.Summary, Generator: r.Generator})
		}
	}
	if err := writeJSON(filepath.Join(*directory, "suite.json"), suite); err != nil {
		return err
	}
	if suite.Status != "pass" {
		return errAlreadyReported
	}
	return nil
}
