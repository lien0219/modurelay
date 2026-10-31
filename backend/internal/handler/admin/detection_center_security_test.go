package admin

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRedactDetectionSecretsRemovesAllCredentialForms(t *testing.T) {
	input := "Authorization: Bearer secret-key; x-api-key=secret-key; access=access-secret"
	got := redactDetectionSecrets(input, "secret-key", "access-secret")

	require.NotContains(t, got, "secret-key")
	require.NotContains(t, got, "access-secret")
	require.Contains(t, got, "[REDACTED]")
}

func TestNormalizeDetectionAuthConfigRequiresSigV4Secret(t *testing.T) {
	_, err := normalizeDetectionAuthConfig(detectionAuthConfig{
		AuthType:       detectionAuthAWSSigV4,
		AWSAccessKeyID: "access",
		AWSRegion:      "us-east-1",
	})

	require.Error(t, err)
	require.Contains(t, err.Error(), "aws_secret_access_key")
}

func TestReadDetectionBodyRejectsOversizedPayload(t *testing.T) {
	_, err := readDetectionBody(strings.NewReader("12345"), 4)

	require.Error(t, err)
	require.Contains(t, err.Error(), "exceeds")
}

func TestDetectionLimiterHonorsContextCancellation(t *testing.T) {
	limiter := newDetectionLimiter(1)
	release, err := limiter.acquire(context.Background())
	require.NoError(t, err)
	defer release()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()

	_, err = limiter.acquire(ctx)
	require.Error(t, err)
	require.True(t, errors.Is(err, context.DeadlineExceeded))
}

func TestApplyDetectionAuthConfigUsesAzureAPIKeyHeader(t *testing.T) {
	headers := make(http.Header)
	applyDetectionAuthConfig(headers, detectionProtocolOpenAI, detectionAuthConfig{
		AuthType: detectionAuthAzureKey,
		APIKey:   "azure-key",
	})

	require.Equal(t, "azure-key", headers.Get("api-key"))
	require.Empty(t, headers.Get("Authorization"))
}

func TestApplyDetectionAuthConfigUsesAnthropicHeader(t *testing.T) {
	headers := make(http.Header)
	applyDetectionAuthConfig(headers, detectionProtocolAnthropic, detectionAuthConfig{
		AuthType: detectionAuthAPIKey,
		APIKey:   "anthropic-key",
	})

	require.Equal(t, "anthropic-key", headers.Get("X-Api-Key"))
	require.Equal(t, "2023-06-01", headers.Get("Anthropic-Version"))
}
