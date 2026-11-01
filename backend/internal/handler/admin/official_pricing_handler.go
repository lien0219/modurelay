package admin

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// OfficialPricingHandler is an isolated, read-only, audit-ready official price
// monitoring service. It never mutates runtime billing or user selling prices.
type OfficialPricingHandler struct {
	db       *sql.DB
	settings *service.SettingService
	pricing  *service.PricingService
	channels *service.ChannelService
	client   *http.Client
}

func NewOfficialPricingHandler(db *sql.DB, pricing *service.PricingService, channels *service.ChannelService, settings *service.SettingService) *OfficialPricingHandler {
	return &OfficialPricingHandler{db: db, pricing: pricing, channels: channels, settings: settings, client: &http.Client{
		Timeout:       15 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

type officialPriceSource struct {
	Provider string `json:"provider"`
	URL      string `json:"url"`
}

var officialPriceSources = []officialPriceSource{
	{"openai", "https://developers.openai.com/api/docs/pricing"},
	{"anthropic", "https://platform.claude.com/docs/en/about-claude/pricing"},
	{"gemini", "https://ai.google.dev/gemini-api/docs/pricing"},
	{"azure", "https://prices.azure.com/api/retail/prices"},
	{"bedrock", "https://aws.amazon.com/bedrock/pricing/"},
	{"xai", "https://docs.x.ai/developers/pricing"},
	{"deepseek", "https://api-docs.deepseek.com/quick_start/pricing"},
	{"mistral", "https://mistral.ai/pricing/api/"},
	{"qwen", "https://help.aliyun.com/zh/model-studio/models"},
	{"zhipu", "https://open.bigmodel.cn/pricing"},
	{"moonshot", "https://platform.moonshot.cn/docs/pricing"},
	{"minimax", "https://platform.minimax.io/docs/guides/pricing"},
}

type officialSnapshot struct {
	ID           int64     `json:"id"`
	Provider     string    `json:"provider"`
	SourceURL    string    `json:"source_url"`
	SourceSHA256 string    `json:"source_sha256"`
	Status       string    `json:"status"`
	CheckedAt    time.Time `json:"checked_at"`
}

func (h *OfficialPricingHandler) List(c *gin.Context) {
	if h == nil || h.db == nil || h.pricing == nil {
		response.Error(c, 503, "official pricing unavailable")
		return
	}
	ctx := c.Request.Context()
	rows, err := h.db.QueryContext(ctx, `SELECT DISTINCT ON (provider) id,provider,source_url,source_sha256,status,checked_at FROM official_pricing_snapshots ORDER BY provider,id DESC`)
	if err != nil {
		response.Error(c, 503, "official pricing snapshots unavailable")
		return
	}
	defer func() { _ = rows.Close() }()
	snapshots := make([]officialSnapshot, 0)
	for rows.Next() {
		var x officialSnapshot
		if rows.Scan(&x.ID, &x.Provider, &x.SourceURL, &x.SourceSHA256, &x.Status, &x.CheckedAt) != nil {
			response.Error(c, 500, "failed to read official pricing snapshots")
			return
		}
		snapshots = append(snapshots, x)
	}
	if rows.Err() != nil {
		response.Error(c, 500, "failed to iterate official pricing snapshots")
		return
	}
	providers := make([]officialPriceSource, len(officialPriceSources))
	copy(providers, officialPriceSources)
	response.Success(c, gin.H{"sources": providers, "snapshots": snapshots,
		"billing_auto_modified": false, "mode": "read_only_mvp"})
}
func (h *OfficialPricingHandler) History(c *gin.Context) {
	if h == nil || h.db == nil {
		response.Error(c, 503, "official pricing unavailable")
		return
	}
	provider := strings.ToLower(strings.TrimSpace(c.Query("provider")))
	ctx := c.Request.Context()
	var rows *sql.Rows
	var err error
	if provider == "" {
		rows, err = h.db.QueryContext(ctx, `SELECT id,provider,source_url,source_sha256,status,checked_at FROM official_pricing_snapshots ORDER BY id DESC LIMIT 200`)
	} else {
		rows, err = h.db.QueryContext(ctx, `SELECT id,provider,source_url,source_sha256,status,checked_at FROM official_pricing_snapshots WHERE provider=$1 ORDER BY id DESC LIMIT 200`, provider)
	}
	if err != nil {
		response.Error(c, 503, "history unavailable")
		return
	}
	defer func() { _ = rows.Close() }()
	out := make([]officialSnapshot, 0)
	for rows.Next() {
		var x officialSnapshot
		if rows.Scan(&x.ID, &x.Provider, &x.SourceURL, &x.SourceSHA256, &x.Status, &x.CheckedAt) != nil {
			response.Error(c, 500, "history read failed")
			return
		}
		out = append(out, x)
	}
	if rows.Err() != nil {
		response.Error(c, 500, "history read failed")
		return
	}
	response.Success(c, gin.H{"items": out})
}
func (h *OfficialPricingHandler) Refresh(c *gin.Context) {
	if h == nil || h.db == nil {
		response.Error(c, 503, "official pricing unavailable")
		return
	}
	provider := strings.ToLower(strings.TrimSpace(c.Query("provider")))
	selected := make([]officialPriceSource, 0)
	for _, source := range officialPriceSources {
		if provider == "" || provider == "all" || source.Provider == provider {
			selected = append(selected, source)
		}
	}
	if len(selected) == 0 {
		response.BadRequest(c, "unsupported provider")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 120*time.Second)
	defer cancel()
	out := make([]gin.H, 0, len(selected))
	for _, src := range selected {
		if src.Provider == "azure" {
			status, digest, azureErr := h.refreshAzure(ctx)
			if azureErr != nil {
				out = append(out, gin.H{"provider": src.Provider, "status": "fetch_failed"})
				continue
			}
			out = append(out, gin.H{"provider": src.Provider, "status": status, "source_sha256": digest})
			continue
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, src.URL, nil)
		if err != nil {
			out = append(out, gin.H{"provider": src.Provider, "status": "failed"})
			continue
		}
		req.Header.Set("Accept", "text/html,application/json")
		result, fetchErr := h.client.Do(req)
		if fetchErr != nil {
			out = append(out, gin.H{"provider": src.Provider, "status": "fetch_failed"})
			continue
		}
		// Bound payload and never follow redirects, use fixed domains, no user-supplied URL.
		body, readErr := io.ReadAll(io.LimitReader(result.Body, 2<<20))
		_ = result.Body.Close()
		if readErr != nil || result.StatusCode != http.StatusOK || len(body) == 0 {
			out = append(out, gin.H{"provider": src.Provider, "status": "fetch_failed", "http_status": result.StatusCode})
			continue
		}
		hash := sha256.Sum256(body)
		digest := hex.EncodeToString(hash[:])
		// Page hashes are NOT prices. Human/provider-specific rule validation required.
		_, err = h.db.ExecContext(ctx, `INSERT INTO official_pricing_snapshots(provider,source_url,source_sha256,status,records) VALUES($1,$2,$3,'review_required','[]'::jsonb)`, src.Provider, src.URL, digest)
		if err != nil {
			out = append(out, gin.H{"provider": src.Provider, "status": "persistence_failed"})
			continue
		}
		out = append(out, gin.H{"provider": src.Provider, "status": "review_required", "source_sha256": digest})
	}
	response.Success(c, gin.H{"results": out, "note": "Source integrity refreshed; per-model official prices have NOT been automatically verified; billing unchanged"})
}
