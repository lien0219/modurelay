package detection

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

func ExportReport(report VerificationReport, format string) (contentType, filename string, body []byte, err error) {
	format = strings.ToLower(strings.TrimSpace(format))
	switch format {
	case "json":
		body, err = json.MarshalIndent(report, "", "  ")
		return "application/json", report.ReportID + ".json", body, err
	case "csv":
		body = exportCSV(report)
		return "text/csv; charset=utf-8", report.ReportID + ".csv", body, nil
	case "md", "markdown":
		body = []byte(exportMarkdown(report))
		return "text/markdown; charset=utf-8", report.ReportID + ".md", body, nil
	case "pdf":
		body, err = exportPDF(report)
		return "application/pdf", report.ReportID + ".pdf", body, err
	default:
		return "", "", nil, errors.New("unsupported report format")
	}
}

func exportCSV(report VerificationReport) []byte {
	var out strings.Builder
	_, _ = out.WriteString("\uFEFFreport_id,probe_id,status,category,summary,reason_code,confidence\r\n")
	for _, probe := range report.Probes {
		values := []string{report.ReportID, probe.ID, string(probe.Status), probe.Category, probe.Summary, probe.ReasonCode, fmt.Sprintf("%.4f", probe.Confidence)}
		for i, value := range values {
			if i > 0 {
				_ = out.WriteByte(',')
			}
			_, _ = out.WriteString(csvEscape(value))
		}
		_, _ = out.WriteString("\r\n")
	}
	return []byte(out.String())
}

func csvEscape(value string) string {
	if strings.ContainsAny(value, ",\"\r\n") {
		return `"` + strings.ReplaceAll(value, `"`, `""`) + `"`
	}
	return value
}

func exportMarkdown(report VerificationReport) string {
	var out strings.Builder
	fmt.Fprintf(&out, "# ModuRelay Provider Verification Report\n\n- Report ID: `%s`\n- Rule version: `%s`\n- Protocol: `%s`\n- Model: `%s`\n- Source level: `%s`\n- Integrity SHA-256: `%s`\n\n", report.ReportID, report.RuleVersion, report.Protocol, report.Model, report.Source.Level, report.IntegritySHA256)
	fmt.Fprintf(&out, "## Summary\n\n| Total | Passed | Failed | Partial | Inconclusive | N/A | Unavailable |\n| ---: | ---: | ---: | ---: | ---: | ---: | ---: |\n| %d | %d | %d | %d | %d | %d | %d |\n\n", report.Summary.Total, report.Summary.Success, report.Summary.Failed, report.Summary.Partial, report.Summary.Inconclusive, report.Summary.NotApplicable, report.Summary.Unavailable)
	_, _ = out.WriteString("## Probes\n\n| ID | Status | Category | Summary |\n| --- | --- | --- | --- |\n")
	for _, probe := range report.Probes {
		fmt.Fprintf(&out, "| `%s` | `%s` | %s | %s |\n", probe.ID, probe.Status, strings.ReplaceAll(probe.Category, "|", "\\|"), strings.ReplaceAll(probe.Summary, "|", "\\|"))
	}
	return out.String()
}

func exportPDF(report VerificationReport) ([]byte, error) {
	lines := []string{
		"ModuRelay Provider Verification Report",
		"Report ID: " + report.ReportID,
		"Rule version: " + report.RuleVersion,
		"Started: " + report.StartedAt.UTC().Format(time.RFC3339),
		"Completed: " + report.CompletedAt.UTC().Format(time.RFC3339),
		"Base URL: " + report.BaseURL,
		"Protocol: " + string(report.Protocol),
		"Model: " + report.Model,
		"Mode: " + report.Mode,
		"Source level: " + string(report.Source.Level),
		"Source summary: " + report.Source.Summary,
		fmt.Sprintf("Summary: total=%d success=%d failed=%d partial=%d inconclusive=%d not_applicable=%d unavailable=%d", report.Summary.Total, report.Summary.Success, report.Summary.Failed, report.Summary.Partial, report.Summary.Inconclusive, report.Summary.NotApplicable, report.Summary.Unavailable),
		fmt.Sprintf("Estimated cost USD: %.4f", report.EstimatedCostUSD),
		"Integrity SHA-256: " + report.IntegritySHA256,
	}
	for _, note := range report.Notes {
		lines = append(lines, "Note: "+note)
	}
	for _, probe := range report.Probes {
		line := fmt.Sprintf("Probe %s [%s] %s: %s", probe.ID, probe.Status, probe.Category, probe.Summary)
		if probe.ReasonCode != "" {
			line += " (" + probe.ReasonCode + ")"
		}
		lines = append(lines, line)
		for _, evidence := range probe.Evidence {
			evidenceLine := fmt.Sprintf("Evidence %s HTTP=%d duration_ms=%d: %s", evidence.Label, evidence.HTTPStatus, evidence.DurationMS, evidence.Actual)
			lines = append(lines, evidenceLine)
		}
	}
	for i := range lines {
		lines[i] = escapePDFText(strings.ReplaceAll(strings.ReplaceAll(lines[i], "\r", " "), "\n", " "))
	}
	stream := []byte("BT /F1 9 Tf 36 756 Td (" + strings.Join(lines, ") Tj 0 -12 Td (") + ") Tj ET")
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream),
	}
	var buf bytes.Buffer
	_, _ = buf.WriteString("%PDF-1.4\n")
	offsets := []int{0}
	for i, object := range objects {
		offsets = append(offsets, buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets[1:] {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return buf.Bytes(), nil
}

func escapePDFText(value string) string {
	value = strings.ReplaceAll(value, "\\", "\\\\")
	value = strings.ReplaceAll(value, "(", "\\(")
	return strings.ReplaceAll(value, ")", "\\)")
}

func reportID() string {
	return "report-" + strconv.FormatInt(nowUnixNano(), 10)
}

var nowUnixNano = func() int64 { return timeNow().UnixNano() }

var timeNow = func() time.Time { return time.Now().UTC() }
