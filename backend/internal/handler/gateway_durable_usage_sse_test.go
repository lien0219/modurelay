package handler

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestDurableSSEWriterStreamsDeltasButWaitsForReceipt(t *testing.T) {
	for _, confirmed := range []bool{false, true} {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Header("Content-Type", "text/event-stream; charset=utf-8")
		w := &durableSSEWriter{ResponseWriter: c.Writer}
		delta := "event: response.output_text.delta\r\ndata: {\"delta\":\"ok\"}\r\n\r\n"
		end := "data: {\"type\":\r\ndata: \"response.completed\"}\r\n\r\n"
		for _, chunk := range []string{delta[:len(delta)-3], delta[len(delta)-3:] + end[:5], end[5:]} {
			n, err := w.WriteString(chunk)
			require.NoError(t, err)
			require.Equal(t, len(chunk), n)
			w.Flush()
		}
		require.Equal(t, delta, recorder.Body.String(), "deltas are already flushed before the database acknowledgement")
		require.Equal(t, !confirmed, w.finish(confirmed, false))
		if confirmed {
			require.Equal(t, delta+end, recorder.Body.String())
		} else {
			require.Equal(t, delta, recorder.Body.String())
		}
	}
}

func TestDurableSSEWriterNeverReleasesBufferedSuccessAfterStreamError(t *testing.T) {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Header("Content-Type", "text/event-stream")
	w := &durableSSEWriter{ResponseWriter: c.Writer}
	finish := `data: {"choices":[{"finish_reason":"stop"}]}` + "\n\n"
	failure := `data: {"error":{"message":"upstream failure"}}` + "\n\n"
	_, err := w.WriteString(finish + "data: [DONE]\n\n" + failure)
	require.NoError(t, err)
	require.False(t, w.finish(true, false))
	require.Equal(t, failure, recorder.Body.String())
}

func TestDurableSSEWriterBoundsIncompleteAndTerminalBuffers(t *testing.T) {
	for _, partial := range []bool{true, false} {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Header("Content-Type", "text/event-stream")
		w := &durableSSEWriter{ResponseWriter: c.Writer}
		before := durableSSEBytes.Load()
		if !partial {
			_, err := w.WriteString("data: [DONE]\n\n")
			require.NoError(t, err)
		}
		_, err := w.WriteString("data: " + strings.Repeat("x", durableSSEFrameLimit))
		require.ErrorIs(t, err, errDurableSSEFrame)
		require.True(t, w.finish(true, false))
		require.Empty(t, recorder.Body.String())
		require.Equal(t, before, durableSSEBytes.Load(), "no response reservation survives a failed stream")
	}
}
