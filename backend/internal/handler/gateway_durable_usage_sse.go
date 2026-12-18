package handler

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const (
	durableSSEFrameLimit   = 1 << 20
	durableSSEMemoryLimit  = 64 << 20
	durableSSEErrorCode    = "billing_settlement_unconfirmed"
	durableSSEErrorMessage = "Billing settlement could not be confirmed for this stream."
)

var durableSSEBytes atomic.Int64
var errDurableSSEFrame = errors.New("protected SSE completion buffer exhausted")

// The handler already synchronously captures priced usage for a strict hold.
// Forward deltas as before, but do not commit the protocol's success terminal
// (or its trailing usage/[DONE]) while this capture is still outstanding.
func protectDurableUsageSSE(c *gin.Context, stream bool) func() {
	ctx := c.Request.Context()
	if !stream || !service.DurableUsageCaptureRequested(ctx) || !service.InflightReservationFromContext(ctx).IsDurableBalance() {
		return inflightNoop
	}
	original := c.Writer
	w := &durableSSEWriter{ResponseWriter: original}
	c.Writer = w
	return func() {
		// Stop a service-side heartbeat before detaching the response writer.
		service.StopOpenAICompactSSEKeepaliveCommitted(c)
		c.Writer = original
		confirmed := service.DurableUsageCompletionConfirmed(ctx)
		if !w.finish(confirmed, ctx.Err() != nil) {
			return
		}
		service.MarkOpsStreamFailure(c, "billing_service_error", durableSSEErrorCode, durableSSEErrorMessage, http.StatusServiceUnavailable)
		if !original.Written() {
			original.Header().Del("Content-Length")
			c.Header("Content-Type", "application/json; charset=utf-8")
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"type": "billing_service_error", "code": durableSSEErrorCode, "message": durableSSEErrorMessage}})
			return
		}
		if inboundIsResponses(c) && writeResponsesFailedSSE(c, "billing_service_error", durableSSEErrorCode, durableSSEErrorMessage) {
			return
		}
		if _, err := fmt.Fprintf(original, "event: error\ndata: {\"error\":{\"type\":\"billing_service_error\",\"code\":%q,\"message\":%q}}\n\n", durableSSEErrorCode, durableSSEErrorMessage); err != nil {
			_ = c.Error(err)
		}
		original.Flush()
	}
}

type durableSSEWriter struct {
	gin.ResponseWriter
	mu                     sync.Mutex
	fragment, tail         []byte
	lineBytes              int // saturating: 0, one CR, or a definitely nonempty line
	staged, failed, closed bool
	writeErr               error
}

func (w *durableSSEWriter) WriteString(s string) (int, error) { return w.Write([]byte(s)) }

func (w *durableSSEWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.closed && w.writeErr == nil && (w.Written() || (!w.staged && len(w.fragment) == 0)) {
		w.ResponseWriter.Flush()
	}
}

func (w *durableSSEWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return 0, http.ErrHandlerTimeout
	}
	if w.writeErr != nil {
		return 0, w.writeErr
	}
	if len(p) == 0 {
		return 0, nil
	}
	if !w.staged && (w.Status()/100 != 2 || !strings.HasPrefix(strings.ToLower(w.Header().Get("Content-Type")), "text/event-stream")) {
		return w.ResponseWriter.Write(p)
	}
	consumed := 0
	for len(p) > 0 {
		end := w.eventEnd(p)
		if end == 0 {
			w.writeErr = appendDurableSSE(&w.fragment, p)
			if w.writeErr != nil {
				return consumed, w.writeErr
			}
			return consumed + len(p), nil
		}
		frame := p[:end]
		if len(w.fragment) > 0 {
			w.writeErr = appendDurableSSE(&w.fragment, frame)
			if w.writeErr != nil {
				return consumed, w.writeErr
			}
			frame = w.fragment
		}
		w.writeErr = w.writeFrame(frame)
		freeDurableSSE(&w.fragment)
		if w.writeErr != nil {
			return consumed, w.writeErr
		}
		consumed += end
		p = p[end:]
	}
	return consumed, nil
}

// Nonempty lines may be fragmented across Write calls. LF and CRLF are
// preserved verbatim on the wire; there is no timer or whole-body buffer.
func (w *durableSSEWriter) eventEnd(p []byte) int {
	for offset := 0; offset < len(p); {
		n := bytes.IndexByte(p[offset:], '\n')
		if n < 0 {
			w.observeLinePart(p[offset:])
			return 0
		}
		w.observeLinePart(p[offset : offset+n])
		blank := w.lineBytes < 2
		w.lineBytes = 0
		offset += n + 1
		if blank {
			return offset
		}
	}
	return 0
}

func (w *durableSSEWriter) observeLinePart(p []byte) {
	if len(p) == 0 {
		return
	}
	if w.lineBytes == 0 && len(p) == 1 && p[0] == '\r' {
		w.lineBytes = 1
	} else {
		w.lineBytes = 2
	}
}

func (w *durableSSEWriter) writeFrame(frame []byte) error {
	// A trailing CR in a CRLF-formatted line is legal. A bare CR interior
	// would be a different event boundary to a browser; never pass it raw.
	for p := frame; len(p) > 0; {
		i := bytes.IndexByte(p, '\r')
		if i < 0 {
			break
		}
		if i+1 >= len(p) || p[i+1] != '\n' {
			return errDurableSSEFrame
		}
		p = p[i+2:]
	}
	terminal, failed := durableSSEFrameState(frame)
	if failed {
		w.failed = true
		freeDurableSSE(&w.tail)
	}
	if !failed && (w.staged || terminal) {
		w.staged = true
		if w.failed {
			return nil
		}
		return appendDurableSSE(&w.tail, frame)
	}
	n, err := w.ResponseWriter.Write(frame)
	if err == nil && n != len(frame) {
		return io.ErrShortWrite
	}
	return err
}

func durableSSEFrameState(frame []byte) (terminal, failed bool) {
	frame = bytes.TrimPrefix(frame, []byte{0xef, 0xbb, 0xbf})
	var event string
	var payload []byte
	var multiline bytes.Buffer
	for len(frame) > 0 {
		line, rest, _ := bytes.Cut(frame, []byte{'\n'})
		frame = rest
		line = bytes.TrimSuffix(line, []byte{'\r'})
		name, val, found := bytes.Cut(line, []byte{':'})
		if !found {
			continue
		}
		val = bytes.TrimPrefix(val, []byte{' '})
		switch string(name) {
		case "event":
			event = string(bytes.TrimSpace(val))
		case "data":
			// The upstream writers ordinarily produce one data line. The
			// uncommon multiline form is classified in the same SSE event.
			if payload == nil {
				payload = val
			} else {
				if multiline.Len() == 0 {
					_, _ = multiline.Write(payload)
				}
				_ = multiline.WriteByte('\n')
				_, _ = multiline.Write(val)
			}
		}
	}
	if multiline.Len() != 0 {
		payload = multiline.Bytes()
	}
	data := bytes.TrimSpace(payload)
	typ := gjson.GetBytes(data, "type").String()
	failed = event == "error" || event == "response.failed" || typ == "error" || typ == "response.failed" || gjson.GetBytes(data, "error").IsObject()
	if failed {
		return false, true
	}
	if bytes.Equal(data, []byte("[DONE]")) {
		return true, false
	}
	switch event {
	case "response.completed", "response.done", "response.incomplete":
		return true, false
	}
	switch typ {
	case "response.completed", "response.done", "response.incomplete":
		return true, false
	}
	gjson.GetBytes(data, "choices").ForEach(func(_, choice gjson.Result) bool {
		terminal = strings.TrimSpace(choice.Get("finish_reason").String()) != ""
		return !terminal
	})
	return terminal, false
}

func appendDurableSSE(dst *[]byte, p []byte) error {
	size := len(*dst) + len(p)
	if size > durableSSEFrameLimit {
		return errDurableSSEFrame
	}
	if size > cap(*dst) {
		capacity := min(durableSSEFrameLimit, max(size, 2*cap(*dst), 256))
		for have := durableSSEBytes.Load(); ; have = durableSSEBytes.Load() {
			if have+int64(capacity) > durableSSEMemoryLimit {
				return errDurableSSEFrame
			}
			if durableSSEBytes.CompareAndSwap(have, have+int64(capacity)) {
				break
			}
		}
		next := make([]byte, len(*dst), capacity)
		copy(next, *dst)
		freeDurableSSE(dst)
		*dst = next
	}
	*dst = append(*dst, p...)
	return nil
}

func freeDurableSSE(dst *[]byte) { durableSSEBytes.Add(-int64(cap(*dst))); *dst = nil }

func (w *durableSSEWriter) finish(confirmed, canceled bool) (needsFailure bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closed = true
	defer freeDurableSSE(&w.fragment)
	defer freeDurableSSE(&w.tail)
	if canceled || w.failed {
		return false
	}
	if w.writeErr != nil {
		return errors.Is(w.writeErr, errDurableSSEFrame)
	}
	// A non-delimited partial event never reaches the client. If a terminal
	// is staged, don't silently acknowledge a malformed suffix either.
	if len(w.fragment) != 0 {
		return true
	}
	if !w.staged {
		return false
	}
	if !confirmed {
		return true
	}
	if n, err := w.ResponseWriter.Write(w.tail); err == nil && n == len(w.tail) {
		w.ResponseWriter.Flush()
	}
	return false
}

var _ gin.ResponseWriter = (*durableSSEWriter)(nil)
var _ io.StringWriter = (*durableSSEWriter)(nil)
