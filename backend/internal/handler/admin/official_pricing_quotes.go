package admin

import (
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

var quoteDecimalPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,11})(\.[0-9]{1,18})?$`)
var quoteModelPattern = regexp.MustCompile(`^[a-zA-Z0-9_.:/-]{1,150}$`)

type officialQuoteInput struct {
	Provider         string `json:"provider"`
	Model            string `json:"model"`
	Metric           string `json:"metric"`
	Unit             string `json:"unit"`
	Currency         string `json:"currency"`
	AmountDecimal    string `json:"amount_decimal"`
	Region           string `json:"region"`
	ServiceTier      string `json:"service_tier"`
	ContextMin       int64  `json:"context_min"`
	ContextMax       int64  `json:"context_max"`
	EffectiveAt      string `json:"effective_at"`
	SourceSnapshotID int64  `json:"source_snapshot_id"`
	ReviewNote       string `json:"review_note"`
}
type officialQuote struct {
	ID int64 `json:"id"`
	officialQuoteInput
	SourceURL    string    `json:"source_url"`
	SourceSHA256 string    `json:"source_sha256"`
	Attestation  string    `json:"attestation"`
	CreatedAt    time.Time `json:"created_at"`
}

func supportedOfficialProvider(provider string) bool {
	for _, s := range officialPriceSources {
		if s.Provider == provider {
			return true
		}
	}
	return false
}
func validateOfficialSourceDomain(provider, rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" || u.Port() != "" {
		return false
	}
	for _, s := range officialPriceSources {
		if s.Provider != provider {
			continue
		}
		src, _ := url.Parse(s.URL)
		if provider == "xai" && strings.EqualFold(u.Hostname(), "api.x.ai") && u.Path == "/v1/language-models" {
			return true
		}
		return strings.EqualFold(src.Hostname(), u.Hostname())
	}
	return false
}
func normalizeQuoteInput(q officialQuoteInput) (officialQuoteInput, error) {
	q.Provider = strings.ToLower(strings.TrimSpace(q.Provider))
	q.Model = strings.TrimSpace(q.Model)
	q.Metric = strings.ToLower(strings.TrimSpace(q.Metric))
	q.Unit = strings.ToLower(strings.TrimSpace(q.Unit))
	q.Currency = strings.ToUpper(strings.TrimSpace(q.Currency))
	q.AmountDecimal = strings.TrimSpace(q.AmountDecimal)
	q.Region = strings.ToLower(strings.TrimSpace(q.Region))
	q.ServiceTier = strings.ToLower(strings.TrimSpace(q.ServiceTier))
	q.ReviewNote = strings.TrimSpace(q.ReviewNote)
	if q.ServiceTier == "" {
		q.ServiceTier = "standard"
	}
	if !supportedOfficialProvider(q.Provider) {
		return q, errors.New("unsupported official provider")
	}
	if !quoteModelPattern.MatchString(q.Model) {
		return q, errors.New("invalid exact model identifier")
	}
	if !quoteDecimalPattern.MatchString(q.AmountDecimal) {
		return q, errors.New("price must be a nonnegative decimal with up to 18 fractional digits")
	}
	if _, ok := new(big.Rat).SetString(q.AmountDecimal); !ok {
		return q, errors.New("invalid decimal")
	}
	if q.Currency != "USD" && q.Currency != "CNY" {
		return q, errors.New("currency must be USD or CNY")
	}
	switch q.Metric {
	case "input", "output", "cache_read", "cache_write", "cache_write_1h", "audio_input", "audio_output", "image_input", "image_output":
		if q.Unit != "1m_tokens" {
			return q, errors.New("token metric requires 1m_tokens unit")
		}
	case "image":
		if q.Unit != "image" {
			return q, errors.New("image metric requires image unit")
		}
	case "video":
		if q.Unit != "second" {
			return q, errors.New("video metric requires second unit")
		}
	case "request", "web_search":
		if q.Unit != "request" {
			return q, errors.New("request metric requires request unit")
		}
	case "audio_minute":
		if q.Unit != "minute" {
			return q, errors.New("audio_minute metric requires minute unit")
		}
	case "cache_storage":
		if q.Unit != "1m_token_hour" {
			return q, errors.New("cache_storage metric requires 1m_token_hour unit")
		}
	default:
		return q, errors.New("unsupported pricing metric")
	}
	if q.Region != "" && !quoteModelPattern.MatchString(q.Region) {
		return q, errors.New("invalid region")
	}
	if q.ServiceTier != "standard" && q.ServiceTier != "batch" && q.ServiceTier != "flex" && q.ServiceTier != "fast" && q.ServiceTier != "priority" && q.ServiceTier != "reserved" {
		return q, errors.New("invalid service tier")
	}
	if q.ContextMin < 0 || q.ContextMax < 0 || (q.ContextMax != 0 && q.ContextMax <= q.ContextMin) {
		return q, errors.New("invalid context bracket")
	}
	when, err := time.Parse(time.RFC3339, q.EffectiveAt)
	if err != nil {
		return q, errors.New("effective_at must use RFC3339 with timezone")
	}
	if when.Year() < 2020 || when.After(time.Now().AddDate(2, 0, 0)) {
		return q, errors.New("effective date outside accepted range")
	}
	q.EffectiveAt = when.UTC().Format(time.RFC3339)
	if q.SourceSnapshotID <= 0 {
		return q, errors.New("source_snapshot_id is required")
	}
	if len(q.ReviewNote) > 500 {
		return q, errors.New("review note exceeds 500 characters")
	}
	return q, nil
}

const officialQuoteSelect = `SELECT id,provider,model,metric,unit,currency,amount_decimal,region,service_tier,
 context_min,context_max,effective_at,source_snapshot_id,review_note,
 source_url,source_sha256,attestation,created_at FROM official_pricing_quotes`

func scanOfficialQuote(rows *sql.Rows) (officialQuote, error) {
	var q officialQuote
	var effective time.Time
	err := rows.Scan(&q.ID, &q.Provider, &q.Model, &q.Metric, &q.Unit, &q.Currency, &q.AmountDecimal,
		&q.Region, &q.ServiceTier, &q.ContextMin, &q.ContextMax, &effective, &q.SourceSnapshotID, &q.ReviewNote,
		&q.SourceURL, &q.SourceSHA256, &q.Attestation, &q.CreatedAt)
	if err != nil {
		return q, err
	}
	q.EffectiveAt = effective.UTC().Format(time.RFC3339)
	return q, nil
}
func (h *OfficialPricingHandler) Quotes(c *gin.Context) {
	if h == nil || h.db == nil {
		response.Error(c, 503, "quote store unavailable")
		return
	}
	provider := strings.ToLower(strings.TrimSpace(c.Query("provider")))
	if provider != "" && !supportedOfficialProvider(provider) {
		response.BadRequest(c, "unsupported provider")
		return
	}
	var rows *sql.Rows
	var err error
	if provider != "" {
		rows, err = h.db.QueryContext(c.Request.Context(), officialQuoteSelect+" WHERE provider=$1 ORDER BY id DESC LIMIT 500", provider)
	} else {
		rows, err = h.db.QueryContext(c.Request.Context(), officialQuoteSelect+" ORDER BY id DESC LIMIT 500")
	}
	if err != nil {
		response.Error(c, 503, "quote query failed")
		return
	}
	defer func() { _ = rows.Close() }()
	quotes := make([]officialQuote, 0)
	for rows.Next() {
		q, e := scanOfficialQuote(rows)
		if e != nil {
			response.Error(c, 500, "quote read failed")
			return
		}
		quotes = append(quotes, q)
	}
	if rows.Err() != nil {
		response.Error(c, 500, "quote iteration failed")
		return
	}
	response.Success(c, gin.H{"items": quotes, "limit": 500, "review_state": "operator_reviewed",
		"note": "Operator reviewed a source snapshot and entered a price. This is NOT automatic official verification."})
}

func (h *OfficialPricingHandler) ReviewQuote(c *gin.Context) {
	if h == nil || h.db == nil {
		response.Error(c, 503, "quote store unavailable")
		return
	}
	c.Header("Cache-Control", "no-store")
	var input officialQuoteInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "invalid quote payload")
		return
	}
	q, err := normalizeQuoteInput(input)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	var provider, urlSource, sourceHash, status string
	err = h.db.QueryRowContext(c.Request.Context(), `SELECT provider,source_url,source_sha256,status
 FROM official_pricing_snapshots WHERE id=$1`, q.SourceSnapshotID).
		Scan(&provider, &urlSource, &sourceHash, &status)
	if errors.Is(err, sql.ErrNoRows) {
		response.BadRequest(c, "source snapshot not found")
		return
	}
	if err != nil {
		response.Error(c, 503, "source snapshot lookup failed")
		return
	}
	if provider != q.Provider || !validateOfficialSourceDomain(q.Provider, urlSource) || len(sourceHash) != 64 || (status != "review_required" && status != "structured") {
		response.BadRequest(c, "source snapshot does not match provider or official origin")
		return
	}
	var id int64
	err = h.db.QueryRowContext(c.Request.Context(), `INSERT INTO official_pricing_quotes
  (provider,model,metric,unit,currency,amount_decimal,region,service_tier,context_min,context_max,effective_at,
   source_snapshot_id,source_sha256,source_url,review_note)
  VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15) RETURNING id`,
		q.Provider, q.Model, q.Metric, q.Unit, q.Currency, q.AmountDecimal, q.Region, q.ServiceTier,
		q.ContextMin, q.ContextMax, q.EffectiveAt, q.SourceSnapshotID, sourceHash, urlSource, q.ReviewNote).Scan(&id)
	if err != nil {
		response.Error(c, http.StatusConflict, "quote was not saved (check for duplicate evidence and pricing dimension)")
		return
	}
	response.Success(c, gin.H{"id": id, "attestation": "operator_reviewed", "billing_auto_modified": false,
		"warning": "Human entry requires independent source verification; never interpret as provider-certified price."})
}

func quoteDimensionKey(q officialQuote) string {
	return fmt.Sprintf("%s|%s|%s|%s|%s|%s|%s|%d|%d", q.Provider, strings.ToLower(q.Model), q.Metric, q.Unit,
		q.Currency, q.Region, q.ServiceTier, q.ContextMin, q.ContextMax)
}

type officialQuoteChange struct {
	Key         string `json:"key"`
	Provider    string `json:"provider"`
	Model       string `json:"model"`
	Metric      string `json:"metric"`
	Unit        string `json:"unit"`
	Region      string `json:"region"`
	ServiceTier string `json:"service_tier"`
	Before      string `json:"before,omitempty"`
	After       string `json:"after"`
	Kind        string `json:"kind"`
	Attestation string `json:"attestation"`
}

func latestReviewedQuoteChanges(quotes []officialQuote, now time.Time) []officialQuoteChange {
	grouped := map[string][]officialQuote{}
	for _, q := range quotes {
		when, e := time.Parse(time.RFC3339, q.EffectiveAt)
		if e != nil || when.After(now) {
			continue
		}
		key := quoteDimensionKey(q) + "|" + q.Attestation
		grouped[key] = append(grouped[key], q)
	}
	out := make([]officialQuoteChange, 0)
	for key, revisions := range grouped {
		if len(revisions) < 2 {
			continue
		}
		// Caller must order by id DESC so newest review of same dimension is first.
		latest, prior := revisions[0], revisions[1]
		a, okA := new(big.Rat).SetString(latest.AmountDecimal)
		b, okB := new(big.Rat).SetString(prior.AmountDecimal)
		if !okA || !okB || a.Cmp(b) == 0 {
			continue
		}
		kind := "price_increase"
		if a.Cmp(b) < 0 {
			kind = "price_decrease"
		}
		out = append(out, officialQuoteChange{Key: key, Provider: latest.Provider, Model: latest.Model, Metric: latest.Metric,
			Unit: latest.Unit, Region: latest.Region, ServiceTier: latest.ServiceTier,
			Before: prior.AmountDecimal, After: latest.AmountDecimal, Kind: kind, Attestation: latest.Attestation})
	}
	return out
}
func (h *OfficialPricingHandler) QuoteChanges(c *gin.Context) {
	if h == nil || h.db == nil {
		response.Error(c, 503, "quote store unavailable")
		return
	}
	rows, err := h.db.QueryContext(c.Request.Context(), officialQuoteSelect+" ORDER BY id DESC LIMIT 1500")
	if err != nil {
		response.Error(c, 503, "quote history unavailable")
		return
	}
	defer func() { _ = rows.Close() }()
	quotes := make([]officialQuote, 0)
	for rows.Next() {
		q, e := scanOfficialQuote(rows)
		if e != nil {
			response.Error(c, 500, "history decode failed")
			return
		}
		quotes = append(quotes, q)
	}
	if rows.Err() != nil {
		response.Error(c, 500, "history read failed")
		return
	}
	changes := latestReviewedQuoteChanges(quotes, time.Now().UTC())
	response.Success(c, gin.H{"items": changes, "attestation": "operator_reviewed", "history_limit": 1500,
		"note": "Price changes are classified by their source attestation; provider_api covers only models exposed by the authenticated provider API."})
}
