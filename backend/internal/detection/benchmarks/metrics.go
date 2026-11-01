// Package benchmarks contains the labelled, deterministic acceptance fixtures
// used to measure provider-source classification without treating synthetic
// mocks as live provider evidence.
package benchmarks

import (
	"encoding/json"
	"fmt"
	"math"
)

type Case struct {
	ID          string `json:"id"`
	ClaimType   string `json:"claim_type"`
	Actual      bool   `json:"actual"`
	Predicted   bool   `json:"predicted"`
	Abstained   bool   `json:"abstained"`
	Fixture     string `json:"fixture"`
	Description string `json:"description"`
}

type Metrics struct {
	Total             int     `json:"total"`
	Decided           int     `json:"decided"`
	Abstained         int     `json:"abstained"`
	TruePositive      int     `json:"true_positive"`
	FalsePositive     int     `json:"false_positive"`
	TrueNegative      int     `json:"true_negative"`
	FalseNegative     int     `json:"false_negative"`
	AbstainedPositive int     `json:"abstained_positive"`
	AbstainedNegative int     `json:"abstained_negative"`
	Precision         float64 `json:"precision"`
	Recall            float64 `json:"recall"`
	FalsePositiveRate float64 `json:"false_positive_rate"`
	FalseNegativeRate float64 `json:"false_negative_rate"`
	Coverage          float64 `json:"coverage"`
	AbstentionRate    float64 `json:"abstention_rate"`
}

// ComputeMetrics uses these conservative denominators:
//   - precision is computed over decided positive predictions;
//   - recall and false-negative rate count abstained positives as misses;
//   - false-positive rate is measured over all negative labels;
//   - coverage and abstention rate expose how often the engine made a claim.
func ComputeMetrics(cases []Case) Metrics {
	metrics := Metrics{Total: len(cases)}
	for _, item := range cases {
		if item.Abstained {
			metrics.Abstained++
			if item.Actual {
				metrics.AbstainedPositive++
			} else {
				metrics.AbstainedNegative++
			}
			continue
		}
		metrics.Decided++
		switch {
		case item.Actual && item.Predicted:
			metrics.TruePositive++
		case !item.Actual && item.Predicted:
			metrics.FalsePositive++
		case !item.Actual && !item.Predicted:
			metrics.TrueNegative++
		case item.Actual && !item.Predicted:
			metrics.FalseNegative++
		}
	}
	metrics.Precision = ratio(metrics.TruePositive, metrics.TruePositive+metrics.FalsePositive)
	metrics.Recall = ratio(metrics.TruePositive, metrics.TruePositive+metrics.FalseNegative+metrics.AbstainedPositive)
	metrics.FalsePositiveRate = ratio(metrics.FalsePositive, metrics.FalsePositive+metrics.TrueNegative+metrics.AbstainedNegative)
	metrics.FalseNegativeRate = ratio(metrics.FalseNegative+metrics.AbstainedPositive, metrics.TruePositive+metrics.FalseNegative+metrics.AbstainedPositive)
	metrics.Coverage = ratio(metrics.Decided, metrics.Total)
	metrics.AbstentionRate = ratio(metrics.Abstained, metrics.Total)
	return metrics
}

func ratio(numerator, denominator int) float64 {
	if denominator == 0 {
		return 0
	}
	return math.Round((float64(numerator)/float64(denominator))*1000000) / 1000000
}

func MarshalMetrics(metrics Metrics) ([]byte, error) {
	return json.MarshalIndent(metrics, "", "  ")
}

func FormatMetrics(metrics Metrics) string {
	return fmt.Sprintf("precision=%.2f%% recall=%.2f%% fpr=%.2f%% fnr=%.2f%% coverage=%.2f%% abstention=%.2f%%", metrics.Precision*100, metrics.Recall*100, metrics.FalsePositiveRate*100, metrics.FalseNegativeRate*100, metrics.Coverage*100, metrics.AbstentionRate*100)
}
