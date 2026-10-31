package admin

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAzureOpenAIEndpointSupportsDeploymentAndV1Forms(t *testing.T) {
	got, err := azureOpenAIChatEndpoint("https://resource.openai.azure.com", "gpt4", "2024-10-21")
	require.NoError(t, err)
	require.Equal(t, "/openai/deployments/gpt4/chat/completions?api-version=2024-10-21", got)

	got, err = azureOpenAIChatEndpoint("https://resource.openai.azure.com/openai/v1", "", "v1")
	require.NoError(t, err)
	require.Equal(t, "/openai/v1/chat/completions", got)
}

func TestAzureOpenAIEndpointRejectsMissingDeploymentForLegacyAPI(t *testing.T) {
	_, err := azureOpenAIChatEndpoint("https://resource.openai.azure.com", "", "2024-10-21")
	require.Error(t, err)
}

func TestBedrockEndpointsSeparateRuntimeAndMantle(t *testing.T) {
	runtime, err := bedrockEndpoint("us-east-1", "anthropic.claude-3", false, detectionProtocolBedrockRuntime)
	require.NoError(t, err)
	require.Equal(t, "/model/anthropic.claude-3/invoke", runtime)

	mantle, err := bedrockEndpoint("us-east-1", "anthropic.claude-3", true, detectionProtocolBedrockMantle)
	require.NoError(t, err)
	require.Equal(t, "/v1/chat/completions", mantle)
}

func TestBedrockConverseEndpointsUseModelScopedPaths(t *testing.T) {
	converse, err := bedrockConverseEndpoint("us-east-1", "anthropic.claude-3-haiku-v1:0", false)
	require.NoError(t, err)
	require.Equal(t, "/model/anthropic.claude-3-haiku-v1:0/converse", converse)

	stream, err := bedrockConverseEndpoint("us-east-1", "anthropic.claude-3-haiku-v1:0", true)
	require.NoError(t, err)
	require.Equal(t, "/model/anthropic.claude-3-haiku-v1:0/converse-stream", stream)
}

func TestConfigureDetectionTargetSelectsMantleSigningService(t *testing.T) {
	target := &detectionTarget{}
	configureDetectionTarget(target, detectionProtocolBedrockMantle, "", "")
	require.Equal(t, "bedrock-mantle", target.bedrockSigningService)
	require.Equal(t, "/v1/chat/completions", target.openAIChatPath)

	configureDetectionTarget(target, detectionProtocolBedrockRuntime, "", "")
	require.Equal(t, "bedrock", target.bedrockSigningService)
}

func TestOfficialHostClassificationRequiresBoundedSuffix(t *testing.T) {
	require.True(t, isDetectionOfficialHost("https://api.anthropic.com/v1"))
	require.True(t, isDetectionOfficialHost("https://bedrock-runtime.us-east-1.amazonaws.com"))
	require.True(t, isDetectionOfficialHost("https://bedrock-mantle.us-east-1.api.aws"))
	require.False(t, isDetectionOfficialHost("https://api.anthropic.com.attacker.example"))
	require.False(t, isDetectionOfficialHost("https://anthropic.example.com"))
}

func TestValidateDetectionBudgetRejectsUnderfundedRuns(t *testing.T) {
	require.Error(t, validateDetectionBudget(detectionModeDeep, detectionProtocolAnthropic, 0.01))
	require.NoError(t, validateDetectionBudget(detectionModeStandard, detectionProtocolAnthropic, 0.01))
	require.Error(t, validateDetectionBudget(detectionModeStandard, detectionProtocolAnthropic, -0.01))
}
