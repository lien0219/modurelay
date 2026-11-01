package admin

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestJoinDetectionEndpointAvoidsDuplicateVersion(t *testing.T) {
	got, err := joinDetectionEndpoint("https://api.example.com/v1", "/v1/models")
	require.NoError(t, err)
	require.Equal(t, "https://api.example.com/v1/models", got)

	got, err = joinDetectionEndpoint("https://api.example.com/proxy", "/v1/messages")
	require.NoError(t, err)
	require.Equal(t, "https://api.example.com/proxy/v1/messages", got)

	got, err = joinDetectionEndpoint("https://generativelanguage.googleapis.com/v1beta", "/v1beta/models/gemini:streamGenerateContent?alt=sse")
	require.NoError(t, err)
	require.Equal(t, "https://generativelanguage.googleapis.com/v1beta/models/gemini:streamGenerateContent?alt=sse", got)

	got, err = joinDetectionEndpoint("https://resource.openai.azure.com/openai/v1", "/openai/v1/chat/completions")
	require.NoError(t, err)
	require.Equal(t, "https://resource.openai.azure.com/openai/v1/chat/completions", got)
}

func TestValidateDetectionSchemaPayloadIsStrict(t *testing.T) {
	ok, detail := validateDetectionSchemaPayload(`{"probe":"SCHEMA_OK_91","count":7}`, "SCHEMA_OK_91", 7)
	require.True(t, ok, detail)
	ok, _ = validateDetectionSchemaPayload(`{"probe":"SCHEMA_OK_91","count":7,"extra":true}`, "SCHEMA_OK_91", 7)
	require.False(t, ok)
	ok, _ = validateDetectionSchemaPayload("plain text", "SCHEMA_OK_91", 7)
	require.False(t, ok)
}

func TestMergeDetectedModelsPreservesProtocols(t *testing.T) {
	models := mergeDetectedModels([]detectedModel{
		{ID: "same-model", Name: "Same", Protocols: []string{"openai"}},
		{ID: "same-model", Name: "Same", Protocols: []string{"anthropic"}},
	})
	require.Len(t, models, 1)
	require.Equal(t, []string{"anthropic", "openai"}, models[0].Protocols)
}

func TestSanitizeDetectionTextRedactsKey(t *testing.T) {
	got := sanitizeDetectionText("Bearer sk-secret sk-secret abcdef", "sk-secret", 40)
	require.NotContains(t, got, "sk-secret")
}

func TestSummarizeDetectionProbes(t *testing.T) {
	s := summarizeDetectionProbes([]detectionProbeResult{
		{Status: "success"},
		{Status: "failed"},
		{Status: "partial"},
		{Status: "inconclusive"},
		{Status: "not_applicable"},
		{Status: "unavailable"},
	})
	require.Equal(t, 6, s.Total)
	require.Equal(t, 1, s.Success)
	require.Equal(t, 1, s.Failed)
	require.Equal(t, 1, s.Partial)
	require.Equal(t, 1, s.Inconclusive)
	require.Equal(t, 1, s.NotApplicable)
	require.Equal(t, 1, s.Unavailable)
}

func TestSummarizeDetectionProbesKeepsInconclusiveOutOfFailed(t *testing.T) {
	s := summarizeDetectionProbes([]detectionProbeResult{{Status: "inconclusive"}})
	require.Equal(t, 1, s.Total)
	require.Equal(t, 1, s.Inconclusive)
	require.Zero(t, s.Failed)
}

func TestClassifyDetectionSourceDoesNotTreatAuthorizationIntentAsProof(t *testing.T) {
	got := classifyDetectionSource("https://api.anthropic.com/v1", detectionProtocolAnthropic, true)
	require.Equal(t, "unable_to_confirm", string(got.Level))
	require.NotEqual(t, "verified_official", string(got.Level))
}

func TestClassifyDetectionSourceRequiresProtocolEvidenceForCompatibilityClaim(t *testing.T) {
	failed := classifyDetectionSourceWithProbes("https://relay.example", detectionProtocolOpenAI, false, []detectionProbeResult{{ID: "openai.basic", Status: "failed"}})
	require.Equal(t, "unable_to_confirm", string(failed.Level))

	success := classifyDetectionSourceWithProbes("https://relay.example", detectionProtocolOpenAI, false, []detectionProbeResult{{ID: "openai.basic", Status: "success"}})
	require.Equal(t, "compatible_unverified", string(success.Level))
}

func TestClassifyDetectionSourceWithAuthorizationDoesNotProbeWithoutSigV4Signer(t *testing.T) {
	target := &detectionTarget{baseURL: "https://bedrock-runtime.us-east-1.amazonaws.com"}
	got := classifyDetectionSourceWithAuthorization(context.TODO(), target, target.baseURL, detectionProtocolBedrockRuntime, true, nil)
	require.Equal(t, "unable_to_confirm", string(got.Level))
	require.NotEqual(t, "verified_official", string(got.Level))
}

func TestOpenAIMediaEndpointForModel(t *testing.T) {
	kind, endpoint := openAIMediaEndpointForModel("seedance-2.0")
	require.Equal(t, "视频", kind)
	require.Equal(t, "/v1/videos", endpoint)

	kind, endpoint = openAIMediaEndpointForModel("doubao-seedream-4-0")
	require.Equal(t, "图片", kind)
	require.Equal(t, "/v1/images/generations", endpoint)

	kind, endpoint = openAIMediaEndpointForModel("gpt-5.6")
	require.Empty(t, kind)
	require.Empty(t, endpoint)
}
