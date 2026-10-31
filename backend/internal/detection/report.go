package detection

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"
)

const RuleVersion = "verification-engine-2026-10-31.v1"

func BuildReport(request RunRequest, probes []ProbeResult, source SourceConclusion, estimatedCost float64) VerificationReport {
	started := request.StartedAt
	if started.IsZero() {
		started = time.Now().UTC()
	}
	completed := time.Now().UTC()
	report := VerificationReport{
		ReportID:         reportID(),
		RuleVersion:      RuleVersion,
		StartedAt:        started.UTC(),
		CompletedAt:      completed,
		BaseURL:          sanitizeReportURL(request.BaseURL),
		Protocol:         request.Protocol,
		Model:            scrubString(request.Model, request.APIKey),
		Mode:             request.Mode,
		Summary:          Summarize(probes),
		Source:           source,
		EstimatedCostUSD: estimatedCost,
		Probes:           scrubProbes(probes, request.APIKey),
		Notes:            []string{"Credentials are used only for the request lifecycle and are excluded from this report."},
	}
	report.IntegritySHA256 = reportDigest(report)
	return report
}

func VerifyReportIntegrity(report VerificationReport) error {
	if report.IntegritySHA256 == "" {
		return errors.New("report integrity hash is missing")
	}
	if reportDigest(report) != report.IntegritySHA256 {
		return errors.New("report integrity hash mismatch")
	}
	return nil
}

func reportDigest(report VerificationReport) string {
	report.IntegritySHA256 = ""
	data, _ := json.Marshal(report)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func sanitizeReportURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" || u.Hostname() == "" {
		return "[REDACTED_URL]"
	}
	u.User = nil
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}

func scrubProbes(probes []ProbeResult, secret string) []ProbeResult {
	out := make([]ProbeResult, len(probes))
	for i, probe := range probes {
		probe.Summary = scrubString(probe.Summary, secret)
		probe.FailureReason = scrubString(probe.FailureReason, secret)
		probe.PossibleCauses = scrubStrings(probe.PossibleCauses, secret)
		probe.Recommendations = scrubStrings(probe.Recommendations, secret)
		probe.Evidence = make([]Evidence, len(probe.Evidence))
		for j, evidence := range probe.Evidence {
			evidence.Expected = scrubString(evidence.Expected, secret)
			evidence.Actual = scrubString(evidence.Actual, secret)
			evidence.ResponseExcerpt = scrubString(evidence.ResponseExcerpt, secret)
			evidence.Redacted = true
			probe.Evidence[j] = evidence
		}
		out[i] = probe
	}
	return out
}

func scrubStrings(values []string, secret string) []string {
	if len(values) == 0 {
		return values
	}
	out := make([]string, len(values))
	for i, value := range values {
		out[i] = scrubString(value, secret)
	}
	return out
}

func scrubString(value, secret string) string {
	value = strings.TrimSpace(value)
	if secret != "" {
		value = strings.ReplaceAll(value, secret, "[REDACTED]")
		value = strings.ReplaceAll(value, "Bearer [REDACTED]", "[REDACTED]")
	}
	return value
}
