package admin

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

const (
	detectionProtocolAuto            = "auto"
	detectionProtocolOpenAI          = "openai"
	detectionProtocolAnthropic       = "anthropic"
	detectionProtocolGemini          = "gemini"
	detectionProtocolAzureOpenAI     = "azure_openai"
	detectionProtocolBedrockRuntime  = "bedrock_runtime"
	detectionProtocolBedrockMantle   = "bedrock_mantle"
	detectionProtocolAnthropicCompat = "anthropic_compatible"
	detectionProtocolOpenAICompat    = "openai_compatible"

	detectionModeStandard = "standard"
	detectionModeDeep     = "deep"
)

type DetectionCenterHandler struct{}

func NewDetectionCenterHandler() *DetectionCenterHandler { return &DetectionCenterHandler{} }

type detectionDiscoveryRequest struct {
	BaseURL            string `json:"base_url"`
	APIKey             string `json:"api_key"`
	Protocol           string `json:"protocol"`
	AuthType           string `json:"auth_type,omitempty"`
	AzureAPIVersion    string `json:"azure_api_version,omitempty"`
	AzureDeployment    string `json:"azure_deployment,omitempty"`
	AWSRegion          string `json:"aws_region,omitempty"`
	AWSAccessKeyID     string `json:"aws_access_key_id,omitempty"`
	AWSSecretAccessKey string `json:"aws_secret_access_key,omitempty"`
	AWSSessionToken    string `json:"aws_session_token,omitempty"`
	BedrockModelID     string `json:"bedrock_model_id,omitempty"`
}

type detectionRunRequest struct {
	BaseURL             string  `json:"base_url"`
	APIKey              string  `json:"api_key"`
	Protocol            string  `json:"protocol"`
	Model               string  `json:"model"`
	Mode                string  `json:"mode"`
	AuthType            string  `json:"auth_type,omitempty"`
	AzureAPIVersion     string  `json:"azure_api_version,omitempty"`
	AzureDeployment     string  `json:"azure_deployment,omitempty"`
	AWSRegion           string  `json:"aws_region,omitempty"`
	AWSAccessKeyID      string  `json:"aws_access_key_id,omitempty"`
	AWSSecretAccessKey  string  `json:"aws_secret_access_key,omitempty"`
	AWSSessionToken     string  `json:"aws_session_token,omitempty"`
	BedrockModelID      string  `json:"bedrock_model_id,omitempty"`
	SourceAuthorization bool    `json:"source_authorization,omitempty"`
	BudgetUSD           float64 `json:"budget_usd,omitempty"`
}

type detectionAttempt struct {
	Protocol   string `json:"protocol"`
	Status     string `json:"status"`
	HTTPStatus int    `json:"http_status,omitempty"`
	LatencyMS  int64  `json:"latency_ms,omitempty"`
	Message    string `json:"message"`
}

type detectedModel struct {
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	Provider     string         `json:"provider,omitempty"`
	Protocols    []string       `json:"protocols"`
	Capabilities map[string]any `json:"capabilities,omitempty"`
}

type detectionDiscoveryResponse struct {
	SuggestedProtocol string             `json:"suggested_protocol"`
	Protocols         []string           `json:"protocols"`
	Models            []detectedModel    `json:"models"`
	Attempts          []detectionAttempt `json:"attempts"`
}

type detectionEvidence struct {
	Kind            string            `json:"kind"`
	Label           string            `json:"label"`
	Expected        string            `json:"expected,omitempty"`
	Actual          string            `json:"actual,omitempty"`
	HTTPStatus      int               `json:"http_status,omitempty"`
	DurationMS      int64             `json:"duration_ms,omitempty"`
	RequestSummary  string            `json:"request_summary,omitempty"`
	ResponseExcerpt string            `json:"response_excerpt,omitempty"`
	RequestID       string            `json:"request_id,omitempty"`
	ReturnedModel   string            `json:"returned_model,omitempty"`
	Usage           map[string]int64  `json:"usage,omitempty"`
	RateLimits      map[string]string `json:"rate_limits,omitempty"`
	CounterEvidence bool              `json:"counter_evidence,omitempty"`
	Redacted        bool              `json:"redacted"`
}

type detectionProbeResult struct {
	ID              string              `json:"id"`
	Name            string              `json:"name"`
	Category        string              `json:"category"`
	Status          string              `json:"status"`
	Confidence      float64             `json:"confidence"`
	Summary         string              `json:"summary"`
	FailureReason   string              `json:"failure_reason,omitempty"`
	ReasonCode      string              `json:"reason_code,omitempty"`
	PossibleCauses  []string            `json:"possible_causes,omitempty"`
	Recommendations []string            `json:"recommendations,omitempty"`
	Evidence        []detectionEvidence `json:"evidence,omitempty"`
}

type detectionSummary struct {
	Total         int `json:"total"`
	Success       int `json:"success"`
	Failed        int `json:"failed"`
	Partial       int `json:"partial"`
	Inconclusive  int `json:"inconclusive"`
	NotApplicable int `json:"not_applicable"`
	Unavailable   int `json:"unavailable"`
}

type detectionReport struct {
	ReportID         string                 `json:"report_id"`
	StartedAt        time.Time              `json:"started_at"`
	CompletedAt      time.Time              `json:"completed_at"`
	BaseURL          string                 `json:"base_url"`
	Protocol         string                 `json:"protocol"`
	Model            string                 `json:"model"`
	Mode             string                 `json:"mode"`
	Summary          detectionSummary       `json:"summary"`
	Probes           []detectionProbeResult `json:"probes"`
	Notes            []string               `json:"notes,omitempty"`
	Source           map[string]any         `json:"source,omitempty"`
	RuleVersion      string                 `json:"rule_version,omitempty"`
	EstimatedCostUSD float64                `json:"estimated_cost_usd,omitempty"`
}

func (h *DetectionCenterHandler) Discover(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var req detectionDiscoveryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	req.Protocol = normalizeDetectionProtocol(req.Protocol)
	target, err := newDetectionTargetWithAuth(c.Request.Context(), req.BaseURL, detectionAuthConfig{
		APIKey: req.APIKey, AuthType: req.AuthType, AzureAPIVersion: req.AzureAPIVersion,
		AzureDeployment: req.AzureDeployment, AWSRegion: req.AWSRegion, AWSAccessKeyID: req.AWSAccessKeyID,
		AWSSecretAccessKey: req.AWSSecretAccessKey, AWSSessionToken: req.AWSSessionToken, BedrockModelID: req.BedrockModelID,
	})
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	configureDetectionTarget(target, req.Protocol, req.AzureDeployment, req.AzureAPIVersion)
	result := discoverDetectionModels(c.Request.Context(), target, req.Protocol)
	response.Success(c, result)
}

func (h *DetectionCenterHandler) Run(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var req detectionRunRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	req.Protocol = normalizeDetectionProtocol(req.Protocol)
	req.Mode = normalizeDetectionMode(req.Mode)
	req.Model = strings.TrimSpace(req.Model)
	if req.Model == "" {
		response.BadRequest(c, "model is required")
		return
	}
	target, err := newDetectionTargetWithAuth(c.Request.Context(), req.BaseURL, detectionAuthConfig{
		APIKey: req.APIKey, AuthType: req.AuthType, AzureAPIVersion: req.AzureAPIVersion,
		AzureDeployment: req.AzureDeployment, AWSRegion: req.AWSRegion, AWSAccessKeyID: req.AWSAccessKeyID,
		AWSSecretAccessKey: req.AWSSecretAccessKey, AWSSessionToken: req.AWSSessionToken, BedrockModelID: req.BedrockModelID,
	})
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	configureDetectionTarget(target, req.Protocol, req.AzureDeployment, req.AzureAPIVersion)

	started := time.Now().UTC()
	protocol := req.Protocol
	protocolProbe := detectionProbeResult{}
	if protocol == detectionProtocolAuto {
		protocol, protocolProbe = detectProtocolForModel(c.Request.Context(), target, req.Model)
		if protocol == "" {
			report := detectionReport{
				ReportID:         detectionID("report"),
				StartedAt:        started,
				CompletedAt:      time.Now().UTC(),
				BaseURL:          target.baseURL,
				Protocol:         detectionProtocolAuto,
				Model:            req.Model,
				Mode:             req.Mode,
				Probes:           []detectionProbeResult{protocolProbe},
				Notes:            defaultDetectionNotes(),
				Source:           classifyDetectionSource(target.baseURL, req.Protocol, req.SourceAuthorization),
				RuleVersion:      detectionRuleVersion,
				EstimatedCostUSD: estimateDetectionCost(req.Mode, req.Protocol),
			}
			report.Summary = summarizeDetectionProbes(report.Probes)
			response.Success(c, report)
			return
		}
	}

	probes := make([]detectionProbeResult, 0, 16)
	if req.Protocol == detectionProtocolAuto {
		probes = append(probes, protocolProbe)
	}
	probes = append(probes, runProtocolDetection(c.Request.Context(), target, protocol, req.Model, req.Mode)...)
	report := detectionReport{
		ReportID:         detectionID("report"),
		StartedAt:        started,
		CompletedAt:      time.Now().UTC(),
		BaseURL:          target.baseURL,
		Protocol:         protocol,
		Model:            req.Model,
		Mode:             req.Mode,
		Probes:           probes,
		Notes:            defaultDetectionNotes(),
		Source:           classifyDetectionSource(target.baseURL, protocol, req.SourceAuthorization),
		RuleVersion:      detectionRuleVersion,
		EstimatedCostUSD: estimateDetectionCost(req.Mode, protocol),
	}
	report.Summary = summarizeDetectionProbes(probes)
	response.Success(c, report)
}

func classifyDetectionSource(baseURL, protocol string, authorized bool) map[string]any {
	official := isDetectionOfficialHost(baseURL)
	if official && authorized {
		return map[string]any{"level": "verified_official", "summary": "official endpoint plus authorized service-side evidence was requested; live identity evidence must still be present in the report"}
	}
	if official {
		return map[string]any{"level": "endpoint_verified", "summary": "official endpoint is consistent, but service-side identity evidence is missing"}
	}
	if protocol != detectionProtocolAuto {
		return map[string]any{"level": "compatible_unverified", "summary": "protocol behavior may be compatible, but provider source is unverified"}
	}
	return map[string]any{"level": "unable_to_confirm", "summary": "provider source cannot be confirmed from the available evidence"}
}

func normalizeDetectionProtocol(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case detectionProtocolOpenAI, detectionProtocolAnthropic, detectionProtocolGemini, detectionProtocolAzureOpenAI, detectionProtocolBedrockRuntime, detectionProtocolBedrockMantle, detectionProtocolAnthropicCompat, detectionProtocolOpenAICompat:
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return detectionProtocolAuto
	}
}

func normalizeDetectionMode(value string) string {
	if strings.EqualFold(strings.TrimSpace(value), detectionModeStandard) {
		return detectionModeStandard
	}
	return detectionModeDeep
}

func summarizeDetectionProbes(probes []detectionProbeResult) detectionSummary {
	out := detectionSummary{Total: len(probes)}
	for _, p := range probes {
		switch p.Status {
		case "success":
			out.Success++
		case "failed":
			out.Failed++
		case "partial":
			out.Partial++
		case "not_applicable":
			out.NotApplicable++
		case "unavailable":
			out.Unavailable++
		default:
			out.Inconclusive++
		}
	}
	return out
}

func defaultDetectionNotes() []string {
	return []string{
		"检测只使用本次请求提交的 API Key；服务端不持久化该 Key，报告也不会返回该 Key。",
		"HTTP 200 只代表请求链路成功；高级能力必须同时满足结构、行为或负向探针证据才会判定为成功。",
		"缓存、计费、动态路由等服务端状态无法只凭单次客户端响应完全归因；证据不足时会返回无法确认，而不是强行判定。",
	}
}

func mergeDetectedModels(models []detectedModel) []detectedModel {
	merged := make(map[string]detectedModel, len(models))
	for _, model := range models {
		id := strings.TrimSpace(model.ID)
		if id == "" {
			continue
		}
		current, ok := merged[id]
		if !ok {
			model.ID = id
			model.Protocols = uniqueSortedStrings(model.Protocols)
			merged[id] = model
			continue
		}
		current.Protocols = uniqueSortedStrings(append(current.Protocols, model.Protocols...))
		if current.Name == "" {
			current.Name = model.Name
		}
		if current.Provider == "" {
			current.Provider = model.Provider
		}
		if len(current.Capabilities) == 0 && len(model.Capabilities) > 0 {
			current.Capabilities = model.Capabilities
		}
		merged[id] = current
	}
	out := make([]detectedModel, 0, len(merged))
	for _, model := range merged {
		out = append(out, model)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].ID) < strings.ToLower(out[j].ID) })
	return out
}

func uniqueSortedStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

func statusFromHTTP(code int) string {
	if code >= http.StatusOK && code < http.StatusMultipleChoices {
		return "success"
	}
	if code == http.StatusUnauthorized || code == http.StatusForbidden {
		return "unavailable"
	}
	return "failed"
}
