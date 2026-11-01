package admin

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

const detectionRuleVersion = "verification-engine-2026-10-31.v1"

func configureDetectionTarget(target *detectionTarget, protocol, deployment, apiVersion string) {
	if target == nil {
		return
	}
	target.bedrockSigningService = ""
	switch protocol {
	case detectionProtocolAzureOpenAI:
		if endpoint, err := azureOpenAIChatEndpoint(target.baseURL, deployment, apiVersion); err == nil {
			target.openAIChatPath = endpoint
			target.openAIResponsesPath = "/openai/v1/responses"
		}
	case detectionProtocolBedrockMantle:
		target.openAIChatPath = "/v1/chat/completions"
		target.openAIResponsesPath = "/v1/responses"
		target.bedrockSigningService = "bedrock-mantle"
	case detectionProtocolBedrockRuntime:
		target.bedrockSigningService = "bedrock"
	}
}

func estimateDetectionCost(mode, protocol string) float64 {
	base := 0.01
	if strings.EqualFold(mode, detectionModeDeep) || strings.EqualFold(mode, detectionModeSource) {
		base = 0.08
	}
	if protocol == detectionProtocolAuto {
		// Auto mode may issue one smoke request per candidate protocol before
		// running the selected adapter. Reserve a bounded allowance for that
		// discovery work instead of underestimating the operator's budget.
		base *= 3
	}
	if protocol == detectionProtocolBedrockRuntime || protocol == detectionProtocolBedrockMantle {
		base *= 1.2
	}
	return base
}

func validateDetectionBudget(mode, protocol string, budget float64) error {
	if budget < 0 {
		return errors.New("budget_usd must not be negative")
	}
	if budget > 0 && budget < estimateDetectionCost(mode, protocol) {
		return fmt.Errorf("budget_usd %.4f is below the estimated minimum %.4f", budget, estimateDetectionCost(mode, protocol))
	}
	return nil
}

func azureOpenAIChatEndpoint(baseURL, deployment, apiVersion string) (string, error) {
	trimmedBase := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if strings.HasSuffix(strings.ToLower(trimmedBase), "/openai/v1") || strings.EqualFold(strings.TrimSpace(apiVersion), "v1") {
		return "/openai/v1/chat/completions", nil
	}
	deployment = strings.TrimSpace(deployment)
	if deployment == "" {
		return "", errors.New("azure_deployment is required for legacy Azure OpenAI API")
	}
	apiVersion = strings.TrimSpace(apiVersion)
	if apiVersion == "" {
		return "", errors.New("azure_api_version is required for legacy Azure OpenAI API")
	}
	return "/openai/deployments/" + url.PathEscape(deployment) + "/chat/completions?api-version=" + url.QueryEscape(apiVersion), nil
}

func bedrockEndpoint(region, model string, stream bool, protocol string) (string, error) {
	if strings.TrimSpace(region) == "" {
		return "", errors.New("aws_region is required for Bedrock")
	}
	model = strings.TrimSpace(model)
	if model == "" {
		return "", errors.New("bedrock_model_id is required for Bedrock")
	}
	switch protocol {
	case detectionProtocolBedrockMantle:
		// Mantle exposes an OpenAI-compatible endpoint; streaming is selected in
		// the request body rather than by changing the path.
		return "/v1/chat/completions", nil
	case detectionProtocolBedrockRuntime:
		endpoint := "/model/" + url.PathEscape(model) + "/invoke"
		if stream {
			endpoint = "/model/" + url.PathEscape(model) + "/invoke-with-response-stream"
		}
		return endpoint, nil
	default:
		return "", fmt.Errorf("unsupported Bedrock protocol: %s", protocol)
	}
}

func bedrockConverseEndpoint(region, model string, stream bool) (string, error) {
	if strings.TrimSpace(region) == "" {
		return "", errors.New("aws_region is required for Bedrock")
	}
	model = strings.TrimSpace(model)
	if model == "" {
		return "", errors.New("bedrock_model_id is required for Bedrock")
	}
	suffix := "converse"
	if stream {
		suffix = "converse-stream"
	}
	return "/model/" + url.PathEscape(model) + "/" + suffix, nil
}

func isDetectionOfficialHost(rawBaseURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawBaseURL))
	if err != nil {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" {
		return false
	}
	for _, suffix := range []string{
		"openai.com",
		"openai.azure.com",
		"cognitiveservices.azure.com",
		"anthropic.com",
		"generativelanguage.googleapis.com",
		"aiplatform.googleapis.com",
		"amazonaws.com",
		"api.aws",
	} {
		if host == suffix || strings.HasSuffix(host, "."+suffix) {
			return true
		}
	}
	return false
}
