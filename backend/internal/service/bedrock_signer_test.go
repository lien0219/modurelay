package service

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewBedrockSignerFromAccount_DefaultRegion(t *testing.T) {
	account := &Account{
		Platform: PlatformAnthropic,
		Type:     AccountTypeBedrock,
		Credentials: map[string]any{
			"aws_access_key_id":     "test-akid",
			"aws_secret_access_key": "test-secret",
		},
	}

	signer, err := NewBedrockSignerFromAccount(account)
	require.NoError(t, err)
	require.NotNil(t, signer)
	assert.Equal(t, defaultBedrockRegion, signer.region)
}

func TestBedrockSignerCallerIdentityRejectsUnavailableCredentials(t *testing.T) {
	_, _, err := (*BedrockSigner)(nil).CallerIdentity(context.TODO())
	require.Error(t, err)
	require.Contains(t, err.Error(), "credentials are unavailable")
}

func TestBedrockSignerUsesRequestedServiceName(t *testing.T) {
	signer := NewBedrockSigner("AKIAEXAMPLE", "secret", "", "us-east-1")
	request := func() *http.Request {
		req, err := http.NewRequest(http.MethodPost, "https://bedrock-mantle.us-east-1.api.aws/v1/chat/completions", strings.NewReader(`{"model":"claude"}`))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		return req
	}

	runtimeRequest := request()
	require.NoError(t, signer.SignRequest(context.Background(), runtimeRequest, []byte(`{"model":"claude"}`)))
	require.Contains(t, runtimeRequest.Header.Get("Authorization"), "/bedrock/")

	mantleRequest := request()
	require.NoError(t, signer.SignRequestForService(context.Background(), mantleRequest, []byte(`{"model":"claude"}`), "bedrock-mantle"))
	require.Contains(t, mantleRequest.Header.Get("Authorization"), "/bedrock-mantle/")
}

func TestFilterBetaTokens(t *testing.T) {
	tokens := []string{"interleaved-thinking-2025-05-14", "tool-search-tool-2025-10-19"}
	filterSet := map[string]struct{}{
		"tool-search-tool-2025-10-19": {},
	}

	assert.Equal(t, []string{"interleaved-thinking-2025-05-14"}, filterBetaTokens(tokens, filterSet))
	assert.Equal(t, tokens, filterBetaTokens(tokens, nil))
	assert.Nil(t, filterBetaTokens(nil, filterSet))
}
