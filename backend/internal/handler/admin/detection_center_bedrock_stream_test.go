package admin

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"hash/crc32"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProbeBedrockRuntimeStreamingValidatesEventStreamCRC(t *testing.T) {
	chunk := `event: content_block_delta` + "\n" +
		`data: {"type":"content_block_delta","delta":{"type":"text_delta","text":"RUNTIME_STREAM_OK"}}` + "\n\n" +
		`event: message_stop` + "\n" +
		`data: {"type":"message_stop"}` + "\n\n"
	payload := []byte(`{"bytes":"` + base64.StdEncoding.EncodeToString([]byte(chunk)) + `"}`)
	frame := buildDetectionEventStreamFrame("chunk", payload)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.amazon.eventstream")
		_, _ = w.Write(frame)
	}))
	t.Cleanup(server.Close)
	target := detectionStreamTestTarget(t, server)

	result := probeBedrockRuntimeStreaming(context.Background(), target, "anthropic.claude-test-v1")

	require.Equal(t, "success", result.Status)
	require.Contains(t, result.Evidence[0].Actual, "message_stop=true")
}

func TestProbeBedrockRuntimeStreamingRejectsFakeDeltaText(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.amazon.eventstream")
		_, _ = io.WriteString(w, `{"delta":"fake content_block_delta"}`)
	}))
	t.Cleanup(server.Close)
	target := detectionStreamTestTarget(t, server)

	result := probeBedrockRuntimeStreaming(context.Background(), target, "anthropic.claude-test-v1")

	require.Equal(t, "failed", result.Status)
	require.Equal(t, "EVENTSTREAM_INVALID", result.ReasonCode)
}

func detectionStreamTestTarget(t *testing.T, server *httptest.Server) *detectionTarget {
	t.Helper()
	transport := &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}}
	t.Cleanup(transport.CloseIdleConnections)
	return &detectionTarget{
		baseURL: "http://1.1.1.1",
		auth: detectionAuthConfig{
			AuthType:           detectionAuthAWSSigV4,
			AWSRegion:          "us-east-1",
			BedrockModelID:     "anthropic.claude-test-v1",
			AWSAccessKeyID:     "access",
			AWSSecretAccessKey: "secret",
		},
		client: &http.Client{Transport: transport},
	}
}

func buildDetectionEventStreamFrame(eventType string, payload []byte) []byte {
	var headers bytes.Buffer
	writeHeader := func(name, value string) {
		_ = headers.WriteByte(byte(len(name)))
		_, _ = headers.WriteString(name)
		_ = headers.WriteByte(7)
		_ = binary.Write(&headers, binary.BigEndian, uint16(len(value)))
		_, _ = headers.WriteString(value)
	}
	writeHeader(":event-type", eventType)
	writeHeader(":message-type", "event")
	headerBytes := headers.Bytes()
	totalLength := uint32(12 + len(headerBytes) + len(payload) + 4)
	var prelude bytes.Buffer
	_ = binary.Write(&prelude, binary.BigEndian, totalLength)
	_ = binary.Write(&prelude, binary.BigEndian, uint32(len(headerBytes)))
	preludeBytes := prelude.Bytes()

	var frame bytes.Buffer
	_, _ = frame.Write(preludeBytes)
	_ = binary.Write(&frame, binary.BigEndian, crc32.Checksum(preludeBytes, crc32.IEEETable))
	_, _ = frame.Write(headerBytes)
	_, _ = frame.Write(payload)
	_ = binary.Write(&frame, binary.BigEndian, crc32.Checksum(frame.Bytes(), crc32.IEEETable))
	return frame.Bytes()
}
