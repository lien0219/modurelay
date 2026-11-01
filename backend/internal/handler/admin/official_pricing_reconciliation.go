package admin

import (
	"math/big"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// ChannelReferenceDifference compares a channel-configured base rate against
// the existing unverified LiteLLM/fallback catalogue at exactly the same
// USD/token unit. It is NOT an official pricing compliance decision.
type ChannelReferenceDifference struct {
	ChannelID          int64  `json:"channel_id"`
	ChannelName        string `json:"channel_name"`
	Model              string `json:"model"`
	Platform           string `json:"platform"`
	Metric             string `json:"metric"`
	ChannelPerToken    string `json:"channel_per_token"`
	ReferencePerToken  string `json:"reference_per_token"`
	DifferencePerToken string `json:"difference_per_token"`
	Classification     string `json:"classification"`
}

func compareChannelReference(channel service.Channel, catalog *service.PricingService) []ChannelReferenceDifference {
	if catalog == nil {
		return nil
	}
	out := make([]ChannelReferenceDifference, 0)
	for _, entry := range channel.ModelPricing {
		if entry.BillingMode != service.BillingModeToken {
			continue
		}
		for _, name := range entry.Models {
			// Wildcard names or model aliases do not identify an exact vendor SKU.
			if strings.ContainsAny(name, "*?") {
				continue
			}
			ref := catalog.GetIdentifiedModelPricing(name)
			if ref == nil {
				continue
			}
			// Avoid cross-provider comparisons for coincidentally identical model names.
			// Provider-specific remaps require separate, verified billing mappings.
			if !strings.EqualFold(strings.TrimSpace(entry.Platform), strings.TrimSpace(ref.LiteLLMProvider)) {
				continue
			}
			fields := []struct {
				name      string
				value     *float64
				reference float64
			}{
				{"input", entry.InputPrice, ref.InputCostPerToken},
				{"output", entry.OutputPrice, ref.OutputCostPerToken},
				{"cache_read", entry.CacheReadPrice, ref.CacheReadInputTokenCost},
				{"cache_write", entry.CacheWritePrice, ref.CacheCreationInputTokenCost},
			}
			for _, f := range fields {
				if f.value == nil || f.reference <= 0 || *f.value < 0 {
					continue
				}
				current := new(big.Rat).SetFloat64(*f.value)
				source := new(big.Rat).SetFloat64(f.reference)
				if current == nil || source == nil {
					continue
				}
				delta := new(big.Rat).Sub(current, source)
				classification := "equal_reference"
				if delta.Sign() > 0 {
					classification = "above_reference"
				} else if delta.Sign() < 0 {
					classification = "below_reference"
				}
				out = append(out, ChannelReferenceDifference{
					ChannelID: channel.ID, ChannelName: channel.Name, Model: name, Platform: entry.Platform,
					Metric: f.name, ChannelPerToken: current.FloatString(18), ReferencePerToken: source.FloatString(18),
					DifferencePerToken: delta.FloatString(18), Classification: classification,
				})
			}
		}
	}
	return out
}
