package usagestats

import "fmt"

func IsValidPerformanceMetric(metric string) bool {
	switch metric {
	case "display_first_token_ms", "first_token_ms", "upstream_internal_ttft_ms", "first_output_ms", "upstream_header_ms", "duration_ms", "gateway_duration_ms":
		return true
	default:
		return false
	}
}

func IsValidTTFTDisplaySource(source string) bool {
	switch source {
	case "original", "fast_first_byte", "fast_header", "original_fallback":
		return true
	default:
		return false
	}
}

// ValidatePerformance rejects unsupported metrics and ambiguous bounds before
// SQL construction, including callers that do not pass through HTTP parsing.
func (f UsageLogFilters) ValidatePerformance() error {
	if f.PerformanceMetric != "" && !IsValidPerformanceMetric(f.PerformanceMetric) {
		return fmt.Errorf("invalid performance_metric")
	}
	if f.PerformanceMetric == "" && (f.MinPerformanceMs != nil || f.MaxPerformanceMs != nil) {
		return fmt.Errorf("performance_metric is required for performance bounds")
	}
	if f.MinPerformanceMs != nil && *f.MinPerformanceMs < 0 || f.MaxPerformanceMs != nil && *f.MaxPerformanceMs < 0 {
		return fmt.Errorf("performance bounds must be nonnegative integers")
	}
	if f.MinPerformanceMs != nil && f.MaxPerformanceMs != nil && *f.MinPerformanceMs > *f.MaxPerformanceMs {
		return fmt.Errorf("min_performance_ms must not exceed max_performance_ms")
	}
	if f.TTFTDisplaySource != "" && !IsValidTTFTDisplaySource(f.TTFTDisplaySource) {
		return fmt.Errorf("invalid ttft_display_source")
	}
	return nil
}
