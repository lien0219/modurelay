package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"time"
)

// All errors are fixed codes. Upstream bodies and error strings can contain keys.
func hasText(v any) bool {
	s, ok := v.(string)
	return ok && strings.TrimSpace(s) != ""
}

func object(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func array(v any) []any {
	a, _ := v.([]any)
	return a
}

func messageContent(v any) bool {
	if hasText(v) {
		return true
	}
	for _, item := range array(v) {
		part := object(item)
		if (part["type"] == "text" || part["type"] == "output_text") && hasText(part["text"]) {
			return true
		}
		if part["type"] == "refusal" && hasText(part["refusal"]) {
			return true
		}
	}
	return false
}

func functionArguments(v any) bool {
	for _, item := range array(v) {
		if hasText(object(object(item)["function"])["arguments"]) {
			return true
		}
	}
	return false
}

// Returns semantic output and a terminal signal. Role, reasoning, usage,
// lifecycle events and arbitrary metadata never start the semantic TTFT clock.
func streamEvent(data []byte, event string) (output, terminal bool, code string) {
	if bytes.Equal(bytes.TrimSpace(data), []byte("[DONE]")) {
		return false, true, ""
	}
	var payload map[string]any
	if json.Unmarshal(data, &payload) != nil || payload == nil {
		switch event {
		case "ping", "pong", "keepalive", "heartbeat", "metadata", "meta":
			return false, false, ""
		}
		switch string(bytes.TrimSpace(data)) {
		case "ping", "pong", "keepalive", "heartbeat":
			return false, false, ""
		}
		return false, false, "invalid_sse_json"
	}
	typ, _ := payload["type"].(string)
	if typ == "" {
		typ = event
	}
	response := object(payload["response"])
	if payload["error"] != nil || typ == "error" || typ == "response.error" || typ == "response.failed" || typ == "response.incomplete" ||
		response["error"] != nil || response["status"] == "failed" || response["status"] == "incomplete" {
		return false, false, "upstream_error"
	}
	switch typ {
	case "response.output_text.delta", "response.refusal.delta", "response.function_call_arguments.delta":
		return hasText(payload["delta"]), false, ""
	case "response.completed":
		return false, true, ""
	}
	for _, item := range array(payload["choices"]) {
		choice := object(item)
		delta := object(choice["delta"])
		output = output || messageContent(delta["content"]) || hasText(delta["refusal"]) || hasText(choice["text"]) ||
			functionArguments(delta["tool_calls"]) || hasText(object(delta["function_call"])["arguments"])
		if hasText(choice["finish_reason"]) {
			terminal = true
		}
	}
	return output, terminal, ""
}

func nonstreamOutput(data []byte) string {
	var payload map[string]any
	if json.Unmarshal(data, &payload) != nil || payload == nil {
		return "invalid_json"
	}
	if payload["error"] != nil || payload["status"] == "failed" || payload["status"] == "incomplete" {
		return "upstream_error"
	}
	for _, item := range array(payload["choices"]) {
		choice := object(item)
		message := object(choice["message"])
		if hasText(choice["text"]) || messageContent(message["content"]) || hasText(message["refusal"]) ||
			functionArguments(message["tool_calls"]) || hasText(object(message["function_call"])["arguments"]) {
			return ""
		}
	}
	if hasText(payload["output_text"]) {
		return ""
	}
	for _, item := range array(payload["output"]) {
		out := object(item)
		if (out["type"] == "message" && messageContent(out["content"])) ||
			(out["type"] == "function_call" && hasText(out["arguments"])) {
			return ""
		}
	}
	return "no_output"
}

type bodyReader struct {
	r      io.Reader
	max    int64
	bytes  int64
	first  time.Time
	tooBig bool
}

func (r *bodyReader) Read(p []byte) (int, error) {
	if r.bytes > r.max {
		r.tooBig = true
		return 0, io.ErrUnexpectedEOF
	}
	if int64(len(p)) > r.max-r.bytes+1 {
		p = p[:r.max-r.bytes+1]
	}
	n, err := r.r.Read(p)
	if n > 0 && r.first.IsZero() {
		r.first = time.Now()
	}
	r.bytes += int64(n)
	if r.bytes > r.max {
		r.tooBig = true
	}
	return n, err
}

func readSSE(r io.Reader, maxEvent int, onOutput func()) string {
	return readSSEWithTerminal(r, maxEvent, onOutput, nil)
}

func readSSEWithTerminal(r io.Reader, maxEvent int, onOutput, onTerminal func()) string {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 4096), maxEvent)
	var data bytes.Buffer
	var event string
	seenOutput, terminal := false, false
	dispatch := func() string {
		if data.Len() == 0 {
			event = ""
			return ""
		}
		output, done, code := streamEvent(bytes.TrimSuffix(data.Bytes(), []byte("\n")), event)
		if output && !seenOutput {
			onOutput()
			seenOutput = true
		}
		if done && !terminal && onTerminal != nil {
			onTerminal()
		}
		terminal = terminal || done
		data.Reset()
		event = ""
		return code
	}
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			if code := dispatch(); code != "" {
				return code
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		field, value, _ := strings.Cut(line, ":")
		value = strings.TrimPrefix(value, " ")
		if field == "event" {
			event = value
		}
		if field == "data" {
			if data.Len()+len(value)+1 > maxEvent {
				return "sse_event_too_large"
			}
			data.WriteString(value)
			data.WriteByte('\n')
		}
	}
	if scanner.Err() != nil {
		return "stream_read_error"
	}
	// The SSE specification dispatches events on a blank line. An unterminated
	// final event is discarded, so truncated streams do not look successful.
	if !seenOutput {
		return "no_output"
	}
	if !terminal {
		return "incomplete_stream"
	}
	return ""
}
