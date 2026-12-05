package handler

import (
	"bytes"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// GatewayPerformanceMiddleware is installed before authentication/body reading
// on every public gateway alias. It only observes existing writes and flushes.
func GatewayPerformanceMiddleware(settings *service.SettingService) gin.HandlerFunc {
	return func(c *gin.Context) {
		finishUsage := scopeGatewayLiveUsage(c, settings.SiteConcurrencyCounter())
		defer finishUsage()
		path := strings.TrimRight(c.Request.URL.Path, "/")
		generation := strings.HasSuffix(path, "/responses") ||
			strings.HasSuffix(path, "/chat/completions") || strings.HasSuffix(path, "/messages") ||
			strings.HasSuffix(path, ":streamGenerateContent") || strings.HasSuffix(path, ":generateContent")
		if c.Request.Method != http.MethodPost || !generation {
			c.Next()
			return
		}
		startedAt := time.Now()
		fast := settings != nil && settings.GetFastFirstTokenDisplayEnabled(c.Request.Context())
		performance := service.NewGatewayPerformance(startedAt, fast)
		c.Request = c.Request.WithContext(service.WithGatewayPerformance(c.Request.Context(), performance))
		original := c.Writer
		w := &gatewayPerformanceWriter{ResponseWriter: original, performance: performance}
		c.Writer = w
		defer func() {
			if c.Writer == w {
				c.Writer = original
			}
		}()
		c.Next()
	}
}

// The probe retains at most one bounded incomplete line/multiline SSE payload.
// Complete lines are inspected directly; no content is logged or persisted.
const gatewayPerformanceProbeLimit = 64 * 1024

type gatewayPerformanceWriter struct {
	gin.ResponseWriter
	performance                                            *service.GatewayPerformance
	mu                                                     sync.Mutex
	line, data                                             []byte
	event                                                  string
	discardLine, pendingOutput, outputFlushed, writeFailed bool
	inString, escaped, longString                          bool
	stringStart, unicodeRemaining                          int
}

func (w *gatewayPerformanceWriter) Write(payload []byte) (int, error) {
	n, err := w.ResponseWriter.Write(payload)
	w.mu.Lock()
	defer w.mu.Unlock()
	if err != nil || n != len(payload) {
		w.writeFailed = true
		w.pendingOutput = false
		w.performance.MarkFailed()
	} else if n > 0 {
		w.observeBytes(payload[:n])
	}
	return n, err
}

func (w *gatewayPerformanceWriter) WriteString(payload string) (int, error) {
	n, err := w.ResponseWriter.WriteString(payload)
	w.mu.Lock()
	defer w.mu.Unlock()
	if err != nil || n != len(payload) {
		w.writeFailed = true
		w.pendingOutput = false
		w.performance.MarkFailed()
	} else if n > 0 {
		w.observeBytes([]byte(payload[:n]))
	}
	return n, err
}

func (w *gatewayPerformanceWriter) Flush() {
	w.ResponseWriter.Flush()
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.pendingOutput && !w.outputFlushed && !w.writeFailed {
		w.performance.ObserveFlush(time.Now())
		w.outputFlushed = true
		w.pendingOutput = false
	}
}

func (w *gatewayPerformanceWriter) observeBytes(payload []byte) {
	if w.Status() < 200 || w.Status() >= 300 {
		w.performance.MarkFailed()
		return
	}
	if !strings.Contains(strings.ToLower(w.Header().Get("Content-Type")), "text/event-stream") {
		return
	}
	for len(payload) > 0 {
		end := bytes.IndexByte(payload, '\n')
		if end < 0 {
			w.appendProbeLine(payload)
			return
		}
		if !w.discardLine {
			if len(w.line) == 0 {
				w.observeLine(bytes.TrimSuffix(payload[:end], []byte{'\r'}))
			} else {
				w.appendProbeLine(payload[:end])
				if !w.discardLine {
					w.observeLine(bytes.TrimSuffix(w.line, []byte{'\r'}))
				}
			}
		}
		w.line = w.line[:0]
		w.discardLine = false
		w.inString, w.escaped, w.longString = false, false, false
		w.stringStart, w.unicodeRemaining = 0, 0
		payload = payload[end+1:]
	}
}

// Fragmented inline images/audio and long text can exceed the probe budget in
// a single JSON string. Compact only those strings to a nonempty placeholder;
// keep the structure and short protocol keys/types, and validate escapes even
// in discarded string bytes. The actual downstream bytes are never changed.
func (w *gatewayPerformanceWriter) appendProbeLine(payload []byte) {
	if w.discardLine {
		return
	}
	for _, b := range payload {
		if w.inString {
			if b < 0x20 {
				w.discardLine = true
				break
			}
			closing := false
			switch {
			case w.unicodeRemaining > 0:
				if !isGatewayHexDigit(b) {
					w.discardLine = true
				}
				w.unicodeRemaining--
			case w.escaped:
				w.escaped = false
				if b == 'u' {
					w.unicodeRemaining = 4
				} else if !bytes.ContainsRune([]byte(`"\/bfnrt`), rune(b)) {
					w.discardLine = true
				}
			case b == '\\':
				w.escaped = true
			case b == '"':
				closing = true
			}
			if !w.longString && len(w.line)-w.stringStart > 256 {
				w.line = append(w.line[:w.stringStart+1], 'x')
				w.longString = true
			}
			if closing {
				w.inString = false
				w.line = append(w.line, b)
			} else if !w.longString {
				w.line = append(w.line, b)
			}
		} else {
			if b == '"' {
				w.inString, w.longString = true, false
				w.stringStart = len(w.line)
			}
			w.line = append(w.line, b)
		}
		if w.discardLine || len(w.line) > gatewayPerformanceProbeLimit {
			w.discardLine = true
			break
		}
	}
	if w.discardLine {
		w.line = nil
	}
}

func isGatewayHexDigit(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

func (w *gatewayPerformanceWriter) observeLine(line []byte) {
	if len(line) == 0 {
		if len(w.data) > 0 {
			w.observePayload(w.data)
		}
		w.event = ""
		w.data = w.data[:0]
		return
	}
	if line[0] == ':' {
		return
	}
	if bytes.HasPrefix(line, []byte("event:")) {
		// Event names are structural metadata, not output. Bound arbitrary names.
		if len(line) <= 256 {
			w.event = strings.TrimSpace(string(line[6:]))
		}
		return
	}
	if !bytes.HasPrefix(line, []byte("data:")) {
		return
	}
	payload := bytes.TrimPrefix(line[5:], []byte{' '})
	if w.observePayload(payload) {
		return
	}
	if len(w.data)+len(payload)+1 <= gatewayPerformanceProbeLimit {
		if len(w.data) > 0 {
			w.data = append(w.data, '\n')
		}
		w.data = append(w.data, payload...)
	} else {
		w.data = w.data[:0]
	}
}

func (w *gatewayPerformanceWriter) observePayload(payload []byte) bool {
	if !gjson.ValidBytes(payload) {
		return false
	}
	event := w.event
	if event == "" {
		event = gjson.GetBytes(payload, "type").String()
	}
	if event == "error" || event == "response.failed" || gjson.GetBytes(payload, "error").IsObject() {
		w.performance.MarkFailed()
	}
	if !w.outputFlushed && service.GatewayStreamPayloadHasOutput(event, payload) {
		w.pendingOutput = true
	}
	return true
}

var _ gin.ResponseWriter = (*gatewayPerformanceWriter)(nil)
