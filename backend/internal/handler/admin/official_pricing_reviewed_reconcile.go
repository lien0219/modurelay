package admin

import (
	"math"
	"math/big"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// ReviewedPriceReconciliation is an advisory comparison for simple exact token
// SKU cases only. Final user bill involves group multipliers, context,
// time-of-day rules, currency conversion and other modifiers.
type ReviewedPriceReconciliation struct {
	Provider             string `json:"provider"`
	Model                string `json:"model"`
	Metric               string `json:"metric"`
	ChannelID            int64  `json:"channel_id"`
	ChannelName          string `json:"channel_name"`
	ConfiguredUSDPerMTok string `json:"configured_usd_per_mtok"`
	ReviewedUSDPerMTok   string `json:"reviewed_usd_per_mtok"`
	DeltaUSDPerMTok      string `json:"delta_usd_per_mtok"`
	Comparison           string `json:"comparison"`
	QuoteID              int64  `json:"quote_id"`
	SourceURL            string `json:"source_url"`
	SourceSHA256         string `json:"source_sha256"`
	Attestation          string `json:"attestation"`
}

func compareReviewedQuoteChannel(channel service.Channel, q officialQuote) []ReviewedPriceReconciliation {
	if q.Currency != "USD" || q.Unit != "1m_tokens" || q.Region != "" || q.ServiceTier != "standard" ||
		q.ContextMin != 0 || q.ContextMax != 0 || (q.Attestation != "operator_reviewed" && q.Attestation != "provider_api") {
		return nil
	}
	var out []ReviewedPriceReconciliation
	official, valid := new(big.Rat).SetString(q.AmountDecimal)
	if !valid || official.Sign() < 0 {
		return nil
	}
	for _, entry := range channel.ModelPricing {
		if entry.BillingMode != service.BillingModeToken || len(entry.Intervals) > 0 || entry.TimePricing != nil ||
			entry.FastMultiplier != nil || entry.FlexMultiplier != nil || len(entry.ReasoningEffortMultipliers) > 0 {
			continue
		}
		if !strings.EqualFold(entry.Platform, q.Provider) {
			continue
		}
		var rate *float64
		switch q.Metric {
		case "input":
			rate = entry.InputPrice
		case "output":
			rate = entry.OutputPrice
		case "cache_read":
			rate = entry.CacheReadPrice
		case "cache_write":
			rate = entry.CacheWritePrice
		default:
			continue
		}
		if rate == nil || *rate < 0 || math.IsNaN(*rate) || math.IsInf(*rate, 0) {
			continue
		}
		for _, name := range entry.Models {
			if !strings.EqualFold(name, q.Model) || strings.ContainsAny(name, "*?") {
				continue
			}
			configured := new(big.Rat).Mul(new(big.Rat).SetFloat64(*rate), big.NewRat(1000000, 1))
			delta := new(big.Rat).Sub(configured, official)
			comparison := "equal_reviewed"
			if delta.Sign() > 0 {
				comparison = "above_reviewed"
			} else if delta.Sign() < 0 {
				comparison = "below_reviewed"
			}
			out = append(out, ReviewedPriceReconciliation{
				Provider: q.Provider, Model: q.Model, Metric: q.Metric, ChannelID: channel.ID, ChannelName: channel.Name,
				ConfiguredUSDPerMTok: configured.FloatString(18), ReviewedUSDPerMTok: official.FloatString(18),
				DeltaUSDPerMTok: delta.FloatString(18), Comparison: comparison, QuoteID: q.ID,
				SourceURL: q.SourceURL, SourceSHA256: q.SourceSHA256, Attestation: q.Attestation,
			})
		}
	}
	return out
}
func (h *OfficialPricingHandler) ReviewedReconciliation(c *gin.Context) {
	if h == nil || h.db == nil || h.channels == nil {
		response.Error(c, 503, "reviewed reconciliation unavailable")
		return
	}
	rows, err := h.db.QueryContext(c.Request.Context(), officialQuoteSelect+" ORDER BY id DESC LIMIT 1500")
	if err != nil {
		response.Error(c, 503, "quote query unavailable")
		return
	}
	defer func() { _ = rows.Close() }()
	quotes := make(map[string]officialQuote)
	now := time.Now().UTC()
	for rows.Next() {
		q, e := scanOfficialQuote(rows)
		if e != nil {
			response.Error(c, 500, "quote read failed")
			return
		}
		effective, e := time.Parse(time.RFC3339, q.EffectiveAt)
		if e != nil || effective.After(now) {
			continue
		}
		k := quoteDimensionKey(q)
		// Prefer provider API evidence over manual observations for identical dimensions.
		if old, found := quotes[k]; found && old.Attestation == "provider_api" && q.Attestation != "provider_api" {
			continue
		}
		if old, found := quotes[k]; found && old.Attestation == "provider_api" && q.Attestation == "provider_api" {
			continue
		}
		if old, found := quotes[k]; !found || (old.Attestation != "provider_api" && q.Attestation == "provider_api") {
			quotes[k] = q
		}
	}
	if rows.Err() != nil {
		response.Error(c, 500, "quote iteration failed")
		return
	}
	out := make([]ReviewedPriceReconciliation, 0)
	var channelCount int
	for page := 1; page <= 20; page++ {
		items, pageInfo, e := h.channels.List(c.Request.Context(), pagination.PaginationParams{Page: page, PageSize: 100, SortBy: "created_at", SortOrder: "desc"}, "", "")
		if e != nil {
			response.Error(c, 503, "channel query failed")
			return
		}
		channelCount += len(items)
		for _, channel := range items {
			for _, q := range quotes {
				out = append(out, compareReviewedQuoteChannel(channel, q)...)
			}
		}
		if pageInfo == nil || page >= pageInfo.Pages {
			break
		}
	}
	response.Success(c, gin.H{"items": out, "channels_inspected": channelCount,
		"note": "Advisory comparison for exact model, USD, standard global token rates without tiers. No runtime billing modifications."})
}
