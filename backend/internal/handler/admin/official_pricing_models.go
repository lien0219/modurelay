package admin

import (
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

type officialModelDiscoveryRequest struct {
	Provider string `json:"provider"`
	APIKey   string `json:"api_key"`
}

// DiscoverModels intentionally accepts only canonical official endpoints.
// Model presence is independent of price and actual permission to invoke it.
func (h *OfficialPricingHandler) DiscoverModels(c *gin.Context) {
	var req officialModelDiscoveryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	req.Provider = strings.ToLower(strings.TrimSpace(req.Provider))
	var endpoint, protocol, provider string
	switch req.Provider {
	case "openai":
		endpoint, protocol, provider = "https://api.openai.com", detectionProtocolOpenAI, "openai"
	case "anthropic":
		endpoint, protocol, provider = "https://api.anthropic.com", detectionProtocolAnthropic, "anthropic"
	case "gemini":
		endpoint, protocol, provider = "https://generativelanguage.googleapis.com", detectionProtocolGemini, "gemini"
	default:
		response.BadRequest(c, "official model discovery currently supports openai, anthropic and gemini")
		return
	}
	if strings.TrimSpace(req.APIKey) == "" {
		response.BadRequest(c, "api_key is required")
		return
	}
	target, err := newDetectionTargetWithAuth(c.Request.Context(), endpoint, detectionAuthConfig{APIKey: req.APIKey})
	if err != nil {
		response.BadRequest(c, "official model connection unavailable")
		return
	}
	models, attempt := discoverDetectionModelsForProtocol(c.Request.Context(), target, protocol)
	// Never return the provided credential or any raw response/error containing it.
	ids := make([]string, 0, len(models))
	for _, model := range models {
		ids = append(ids, model.ID)
	}
	known := make(map[string]struct{})
	if h != nil && h.pricing != nil {
		for _, id := range h.pricing.ListModelNamesForPlatform(domain.PlatformSpec{LiteLLMProvider: provider}) {
			known[strings.ToLower(id)] = struct{}{}
		}
	}
	newIDs := make([]string, 0)
	for _, id := range ids {
		if _, ok := known[strings.ToLower(id)]; !ok {
			newIDs = append(newIDs, id)
		}
	}
	c.Header("Cache-Control", "no-store")
	response.Success(c, gin.H{"provider": provider, "status": attempt.Status, "http_status": attempt.HTTPStatus,
		"models": ids, "new_to_local_catalog": newIDs,
		"note": "Official Models API returns models visible to this key. It does not prove pricing, usage permission, or global model completeness."})
}
