package admin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

type xAIPriceSyncRequest struct {
	APIKey string `json:"api_key"`
}
type xAILanguageCatalog struct {
	Models []struct {
		ID                   string      `json:"id"`
		Input                json.Number `json:"prompt_text_token_price"`
		Output               json.Number `json:"completion_text_token_price"`
		CacheRead            json.Number `json:"cached_prompt_text_token_price"`
		InputLong            json.Number `json:"prompt_text_token_price_long_context"`
		OutputLong           json.Number `json:"completion_text_token_price_long_context"`
		CacheLong            json.Number `json:"cached_prompt_text_token_price_long_context"`
		LongContextThreshold int64       `json:"long_context_threshold"`
	} `json:"models"`
}
type xAIParsedRate struct {
	Model      string
	Metric     string
	Price      string
	MinContext int64
	MaxContext int64
}

// xAI catalog price integers are USD cents per 100 million tokens;
// therefore one million-token price in USD is integer / 10000.
func xAITokenPrice(raw json.Number) (string, error) {
	n := strings.TrimSpace(raw.String())
	if n == "" {
		return "", errors.New("missing price")
	}
	val, ok := new(big.Int).SetString(n, 10)
	if !ok || val.Sign() < 0 {
		return "", errors.New("invalid nonnegative integer price")
	}
	return new(big.Rat).SetFrac(val, big.NewInt(10000)).FloatString(18), nil
}
func parseXAILanguageRates(body []byte) ([]xAIParsedRate, error) {
	var response xAILanguageCatalog
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.UseNumber()
	if err := dec.Decode(&response); err != nil {
		return nil, err
	}
	if len(response.Models) == 0 {
		return nil, errors.New("xAI models list is empty")
	}
	rows := make([]xAIParsedRate, 0, len(response.Models)*6)
	seen := map[string]bool{}
	for _, m := range response.Models {
		if !quoteModelPattern.MatchString(m.ID) || seen[m.ID] {
			return nil, errors.New("invalid or duplicate model identifier")
		}
		seen[m.ID] = true
		if m.LongContextThreshold < 0 {
			return nil, errors.New("invalid long context threshold")
		}
		for _, field := range []struct {
			metric         string
			standard, long json.Number
		}{
			{"input", m.Input, m.InputLong}, {"output", m.Output, m.OutputLong}, {"cache_read", m.CacheRead, m.CacheLong},
		} {
			if field.standard == "" {
				if field.metric == "input" || field.metric == "output" {
					return nil, errors.New("required text price missing")
				}
				continue
			}
			rate, err := xAITokenPrice(field.standard)
			if err != nil {
				return nil, err
			}
			base := xAIParsedRate{Model: m.ID, Metric: field.metric, Price: rate}
			if m.LongContextThreshold > 0 {
				base.MaxContext = m.LongContextThreshold
			}
			rows = append(rows, base)
			if m.LongContextThreshold > 0 {
				longRate := rate
				if field.long != "" {
					longRate, err = xAITokenPrice(field.long)
					if err != nil {
						return nil, err
					}
					// Documented zero means the base price applies to long context.
					if field.long == "0" {
						longRate = rate
					}
				}
				rows = append(rows, xAIParsedRate{Model: m.ID, Metric: field.metric, Price: longRate, MinContext: m.LongContextThreshold})
			} else if field.long != "" && field.long != "0" {
				return nil, errors.New("long context price without threshold")
			}
		}
	}
	return rows, nil
}
func (h *OfficialPricingHandler) SyncXAI(c *gin.Context) {
	if h == nil || h.db == nil {
		response.Error(c, 503, "official price storage unavailable")
		return
	}
	c.Header("Cache-Control", "no-store")
	var req xAIPriceSyncRequest
	if c.ShouldBindJSON(&req) != nil || strings.TrimSpace(req.APIKey) == "" {
		response.BadRequest(c, "temporary xAI API key is required")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.x.ai/v1/language-models", nil)
	if err != nil {
		response.Error(c, 500, "request initialization failed")
		return
	}
	request.Header.Set("Authorization", "Bearer "+req.APIKey)
	request.Header.Set("Accept", "application/json")
	// Use fixed official API origin. Never follow redirects with a bearer token.
	client := &http.Client{Timeout: 25 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	fetched, err := client.Do(request)
	if err != nil {
		response.Error(c, 502, "official xAI API unavailable")
		return
	}
	defer func() { _ = fetched.Body.Close() }()
	if fetched.StatusCode != 200 {
		response.Error(c, 502, "xAI model catalog rejected the request")
		return
	}
	body, err := io.ReadAll(io.LimitReader(fetched.Body, 2<<20))
	if err != nil || len(body) == 0 {
		response.Error(c, 502, "invalid official API response")
		return
	}
	rows, err := parseXAILanguageRates(body)
	if err != nil {
		response.Error(c, 502, "official xAI price payload did not validate")
		return
	}
	hash := sha256.Sum256(body)
	digest := hex.EncodeToString(hash[:])
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		response.Error(c, 503, "storage unavailable")
		return
	}
	defer func() { _ = tx.Rollback() }()
	var id int64
	err = tx.QueryRowContext(ctx, `INSERT INTO official_pricing_snapshots(provider,source_url,source_sha256,status,records)
 VALUES('xai','https://api.x.ai/v1/language-models',$1,'structured',$2::jsonb) RETURNING id`, digest, string(body)).Scan(&id)
	if err != nil {
		response.Error(c, 503, "snapshot write failed")
		return
	}
	for _, row := range rows {
		_, err = tx.ExecContext(ctx, `INSERT INTO official_pricing_quotes(provider,model,metric,unit,currency,amount_decimal,region,service_tier,
   context_min,context_max,effective_at,source_snapshot_id,source_sha256,source_url,review_note,attestation)
   VALUES('xai',$1,$2,'1m_tokens','USD',$3,'','standard',$4,$5,$6,$7,$8,'https://api.x.ai/v1/language-models','Official API account-visible model prices','provider_api')`,
			row.Model, row.Metric, row.Price, row.MinContext, row.MaxContext, time.Now().UTC(), id, digest)
		if err != nil {
			response.Error(c, 503, "price snapshot write failed")
			return
		}
	}
	if err = tx.Commit(); err != nil {
		response.Error(c, 503, "price snapshot commit failed")
		return
	}
	response.Success(c, gin.H{"provider": "xai", "snapshot_id": id, "price_rows": len(rows), "status": "provider_api", "note": "Official API rates for models visible to this key; global endpoint standard tier only; billing unchanged"})
}
