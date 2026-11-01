package detection

import "time"

// Protocol identifies the wire contract used by a verification adapter.
type Protocol string

const (
	ProtocolAuto             Protocol = "auto"
	ProtocolOpenAI           Protocol = "openai"
	ProtocolAnthropic        Protocol = "anthropic"
	ProtocolGemini           Protocol = "gemini"
	ProtocolAzureOpenAI      Protocol = "azure_openai"
	ProtocolBedrockRuntime   Protocol = "bedrock_runtime"
	ProtocolBedrockMantle    Protocol = "bedrock_mantle"
	ProtocolAnthropicCompat  Protocol = "anthropic_compatible"
	ProtocolOpenAICompatible Protocol = "openai_compatible"
)

// AuthType describes how a target is authenticated. Secret material never
// belongs in a report or an Evidence value.
type AuthType string

const (
	AuthAPIKey      AuthType = "api_key"
	AuthBearer      AuthType = "bearer"
	AuthAzureKey    AuthType = "azure_api_key"
	AuthAzureBearer AuthType = "azure_bearer"
	AuthAWSSigV4    AuthType = "aws_sigv4"
	AuthBedrockKey  AuthType = "bedrock_api_key"
)

// ProbeStatus deliberately distinguishes uncertainty and unsupported features
// from a failed assertion.
type ProbeStatus string

const (
	ProbeSuccess       ProbeStatus = "success"
	ProbeFailed        ProbeStatus = "failed"
	ProbePartial       ProbeStatus = "partial"
	ProbeInconclusive  ProbeStatus = "inconclusive"
	ProbeNotApplicable ProbeStatus = "not_applicable"
	ProbeUnavailable   ProbeStatus = "unavailable"
)

type SourceVerificationLevel string

const (
	SourceVerifiedOfficial     SourceVerificationLevel = "verified_official"
	SourceEndpointVerified     SourceVerificationLevel = "endpoint_verified"
	SourceCompatibleUnverified SourceVerificationLevel = "compatible_unverified"
	SourceUnableToConfirm      SourceVerificationLevel = "unable_to_confirm"
)

type SourceSignals struct {
	OfficialHost              bool
	AuthorizedServiceIdentity bool
	AWSCallerIdentity         bool
	AzureResourceEvidence     bool
	ProtocolConsistent        bool
	ModelNameMatches          bool
	ProxyOnlyHeaders          bool
	Contradictory             bool
}

type SourceConclusion struct {
	Level           SourceVerificationLevel `json:"level"`
	Summary         string                  `json:"summary"`
	Reasons         []string                `json:"reasons,omitempty"`
	CounterEvidence []string                `json:"counter_evidence,omitempty"`
}

type RunRequest struct {
	BaseURL             string    `json:"base_url"`
	APIKey              string    `json:"-"`
	Protocol            Protocol  `json:"protocol"`
	Model               string    `json:"model"`
	Mode                string    `json:"mode"`
	AuthType            AuthType  `json:"auth_type,omitempty"`
	AzureAPIVersion     string    `json:"azure_api_version,omitempty"`
	AzureDeployment     string    `json:"azure_deployment,omitempty"`
	AWSRegion           string    `json:"aws_region,omitempty"`
	AWSAccessKeyID      string    `json:"-"`
	AWSSecretAccessKey  string    `json:"-"`
	AWSSessionToken     string    `json:"-"`
	BedrockModelID      string    `json:"bedrock_model_id,omitempty"`
	SourceAuthorization bool      `json:"source_authorization,omitempty"`
	BudgetUSD           float64   `json:"budget_usd,omitempty"`
	StartedAt           time.Time `json:"started_at,omitempty"`
}

type Evidence struct {
	ID              string            `json:"id,omitempty"`
	Kind            string            `json:"kind"`
	Label           string            `json:"label"`
	Expected        string            `json:"expected,omitempty"`
	Actual          string            `json:"actual,omitempty"`
	HTTPStatus      int               `json:"http_status,omitempty"`
	DurationMS      int64             `json:"duration_ms,omitempty"`
	RequestID       string            `json:"request_id,omitempty"`
	ReturnedModel   string            `json:"returned_model,omitempty"`
	Usage           map[string]int64  `json:"usage,omitempty"`
	RateLimits      map[string]string `json:"rate_limits,omitempty"`
	ResponseExcerpt string            `json:"response_excerpt,omitempty"`
	Counter         bool              `json:"counter_evidence,omitempty"`
	Redacted        bool              `json:"redacted"`
}

type ProbeResult struct {
	ID              string      `json:"id"`
	Name            string      `json:"name"`
	Category        string      `json:"category"`
	Status          ProbeStatus `json:"status"`
	Confidence      float64     `json:"confidence"`
	Summary         string      `json:"summary"`
	FailureReason   string      `json:"failure_reason,omitempty"`
	ReasonCode      string      `json:"reason_code,omitempty"`
	PossibleCauses  []string    `json:"possible_causes,omitempty"`
	Recommendations []string    `json:"recommendations,omitempty"`
	Evidence        []Evidence  `json:"evidence,omitempty"`
}

type ReportSummary struct {
	Total         int `json:"total"`
	Success       int `json:"success"`
	Failed        int `json:"failed"`
	Partial       int `json:"partial"`
	Inconclusive  int `json:"inconclusive"`
	NotApplicable int `json:"not_applicable"`
	Unavailable   int `json:"unavailable"`
}

type VerificationReport struct {
	ReportID         string           `json:"report_id"`
	RuleVersion      string           `json:"rule_version"`
	StartedAt        time.Time        `json:"started_at"`
	CompletedAt      time.Time        `json:"completed_at"`
	BaseURL          string           `json:"base_url"`
	Protocol         Protocol         `json:"protocol"`
	Model            string           `json:"model"`
	Mode             string           `json:"mode"`
	Summary          ReportSummary    `json:"summary"`
	Source           SourceConclusion `json:"source"`
	EstimatedCostUSD float64          `json:"estimated_cost_usd,omitempty"`
	ActualCostUSD    float64          `json:"actual_cost_usd,omitempty"`
	Probes           []ProbeResult    `json:"probes"`
	Notes            []string         `json:"notes,omitempty"`
	IntegritySHA256  string           `json:"integrity_sha256"`
}

func Summarize(probes []ProbeResult) ReportSummary {
	var summary ReportSummary
	summary.Total = len(probes)
	for _, probe := range probes {
		switch probe.Status {
		case ProbeSuccess:
			summary.Success++
		case ProbeFailed:
			summary.Failed++
		case ProbePartial:
			summary.Partial++
		case ProbeInconclusive:
			summary.Inconclusive++
		case ProbeNotApplicable:
			summary.NotApplicable++
		case ProbeUnavailable:
			summary.Unavailable++
		default:
			summary.Inconclusive++
		}
	}
	return summary
}
