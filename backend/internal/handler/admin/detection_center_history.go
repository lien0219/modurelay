package admin

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/detection"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/gin-gonic/gin"
)

type detectionHistoryItem struct {
	ReportID        string                     `json:"report_id"`
	StartedAt       string                     `json:"started_at"`
	CompletedAt     string                     `json:"completed_at"`
	BaseURL         string                     `json:"base_url"`
	Protocol        string                     `json:"protocol"`
	Model           string                     `json:"model"`
	Mode            string                     `json:"mode"`
	Source          detection.SourceConclusion `json:"source"`
	Summary         detectionSummary           `json:"summary"`
	RuleVersion     string                     `json:"rule_version"`
	IntegritySHA256 string                     `json:"integrity_sha256"`
	EstimatedCost   float64                    `json:"estimated_cost_usd,omitempty"`
	CreatedAt       string                     `json:"created_at"`
}

type detectionCompareRequest struct {
	ReportIDs []string `json:"report_ids"`
}

type detectionProbeChange struct {
	ID         string             `json:"id"`
	Statuses   map[string]string  `json:"statuses"`
	Confidence map[string]float64 `json:"confidence,omitempty"`
}

type detectionComparison struct {
	Reports      []detectionReport      `json:"reports"`
	ProbeChanges []detectionProbeChange `json:"probe_changes"`
}

func finalizeDetectionReport(report *detectionReport) {
	if report == nil {
		return
	}
	report.IntegritySHA256 = ""
	data, err := json.Marshal(report)
	if err != nil {
		return
	}
	sum := sha256.Sum256(data)
	report.IntegritySHA256 = hex.EncodeToString(sum[:])
}

func verifyDetectionReportIntegrity(report detectionReport) error {
	expected := report.IntegritySHA256
	if expected == "" {
		return errors.New("report integrity hash is missing")
	}
	report.IntegritySHA256 = ""
	data, err := json.Marshal(report)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != expected {
		return errors.New("report integrity hash mismatch")
	}
	return nil
}

func (h *DetectionCenterHandler) saveReport(ctx context.Context, report detectionReport) {
	if h == nil || h.reports == nil {
		return
	}
	data, err := json.Marshal(report)
	if err != nil {
		log.Printf("[DetectionCenter] report serialization failed: %v", err)
		return
	}
	summary, err := json.Marshal(report.Summary)
	if err != nil {
		log.Printf("[DetectionCenter] report summary serialization failed: %v", err)
		return
	}
	if err := h.reports.Save(ctx, repository.DetectionReportRecord{
		ReportID: report.ReportID, StartedAt: report.StartedAt, CompletedAt: report.CompletedAt,
		BaseURL: report.BaseURL, Protocol: string(report.Protocol), Model: report.Model, Mode: report.Mode,
		SourceLevel: string(report.Source.Level), Summary: summary, ReportJSON: data,
		RuleVersion: report.RuleVersion, IntegritySHA256: report.IntegritySHA256,
		EstimatedCost: report.EstimatedCostUSD,
	}); err != nil {
		log.Printf("[DetectionCenter] report history save failed: %v", err)
	}
}

func decodeStoredReport(record repository.DetectionReportRecord) (detectionReport, error) {
	var report detectionReport
	if err := json.Unmarshal(record.ReportJSON, &report); err != nil {
		return detectionReport{}, fmt.Errorf("decode report: %w", err)
	}
	if err := verifyDetectionReportIntegrity(report); err != nil {
		return detectionReport{}, err
	}
	return report, nil
}

func historyItem(record repository.DetectionReportRecord, report detectionReport) detectionHistoryItem {
	return detectionHistoryItem{
		ReportID: report.ReportID, StartedAt: report.StartedAt.UTC().Format(time.RFC3339),
		CompletedAt: report.CompletedAt.UTC().Format(time.RFC3339), BaseURL: report.BaseURL,
		Protocol: report.Protocol, Model: report.Model, Mode: report.Mode, Source: report.Source,
		Summary: report.Summary, RuleVersion: report.RuleVersion, IntegritySHA256: report.IntegritySHA256,
		EstimatedCost: report.EstimatedCostUSD, CreatedAt: record.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func (h *DetectionCenterHandler) History(c *gin.Context) {
	if h == nil || h.reports == nil {
		response.Error(c, http.StatusServiceUnavailable, "detection history is unavailable")
		return
	}
	page, pageSize := response.ParsePagination(c)
	query := repository.DetectionReportQuery{Page: page, PageSize: pageSize, Protocol: c.Query("protocol"), Model: c.Query("model"), SourceLevel: c.Query("source_level")}
	result, err := h.reports.List(c.Request.Context(), query)
	if err != nil {
		response.InternalError(c, "failed to load detection history")
		return
	}
	items := make([]detectionHistoryItem, 0, len(result.Items))
	for _, record := range result.Items {
		report, decodeErr := decodeStoredReport(record)
		if decodeErr != nil {
			response.InternalError(c, "stored detection report integrity check failed")
			return
		}
		items = append(items, historyItem(record, report))
	}
	response.Paginated(c, items, result.Total, result.Page, result.PageSize)
}

func (h *DetectionCenterHandler) HistoryDetail(c *gin.Context) {
	if h == nil || h.reports == nil {
		response.Error(c, http.StatusServiceUnavailable, "detection history is unavailable")
		return
	}
	record, err := h.reports.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			response.NotFound(c, "detection report not found")
			return
		}
		response.InternalError(c, "failed to load detection report")
		return
	}
	report, err := decodeStoredReport(record)
	if err != nil {
		response.InternalError(c, "stored detection report integrity check failed")
		return
	}
	response.Success(c, report)
}

func (h *DetectionCenterHandler) ExportHistory(c *gin.Context) {
	if h == nil || h.reports == nil {
		response.Error(c, http.StatusServiceUnavailable, "detection history is unavailable")
		return
	}
	record, err := h.reports.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			response.NotFound(c, "detection report not found")
			return
		}
		response.InternalError(c, "failed to load detection report")
		return
	}
	report, err := decodeStoredReport(record)
	if err != nil {
		response.InternalError(c, "stored detection report integrity check failed")
		return
	}
	contentType, filename, body, err := detection.ExportReport(toDomainReport(report), c.DefaultQuery("format", "json"))
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	c.Header("Content-Disposition", `attachment; filename="`+strings.ReplaceAll(filename, `"`, "")+`"`)
	c.Data(http.StatusOK, contentType, body)
}

func (h *DetectionCenterHandler) Compare(c *gin.Context) {
	if h == nil || h.reports == nil {
		response.Error(c, http.StatusServiceUnavailable, "detection history is unavailable")
		return
	}
	var req detectionCompareRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid compare request")
		return
	}
	records, err := h.reports.Compare(c.Request.Context(), req.ReportIDs)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	reports := make([]detectionReport, 0, len(records))
	for _, record := range records {
		report, decodeErr := decodeStoredReport(record)
		if decodeErr != nil {
			response.InternalError(c, "stored detection report integrity check failed")
			return
		}
		reports = append(reports, report)
	}
	changes := compareProbeResults(reports)
	response.Success(c, detectionComparison{Reports: reports, ProbeChanges: changes})
}

func compareProbeResults(reports []detectionReport) []detectionProbeChange {
	ids := make(map[string]struct{})
	byReport := make([]map[string]detectionProbeResult, len(reports))
	for i, report := range reports {
		byReport[i] = make(map[string]detectionProbeResult, len(report.Probes))
		for _, probe := range report.Probes {
			ids[probe.ID] = struct{}{}
			byReport[i][probe.ID] = probe
		}
	}
	ordered := make([]string, 0, len(ids))
	for id := range ids {
		ordered = append(ordered, id)
	}
	sort.Strings(ordered)
	changes := make([]detectionProbeChange, 0, len(ordered))
	for _, id := range ordered {
		change := detectionProbeChange{ID: id, Statuses: map[string]string{}, Confidence: map[string]float64{}}
		for i := range reports {
			probe, ok := byReport[i][id]
			key := strconv.Itoa(i)
			if !ok {
				change.Statuses[key] = "unavailable"
				continue
			}
			change.Statuses[key] = string(probe.Status)
			change.Confidence[key] = probe.Confidence
		}
		changes = append(changes, change)
	}
	return changes
}

func toDomainReport(report detectionReport) detection.VerificationReport {
	probes := make([]detection.ProbeResult, 0, len(report.Probes))
	for _, probe := range report.Probes {
		evidence := make([]detection.Evidence, 0, len(probe.Evidence))
		for _, item := range probe.Evidence {
			evidence = append(evidence, detection.Evidence{
				Kind: item.Kind, Label: item.Label, Expected: item.Expected, Actual: item.Actual,
				HTTPStatus: item.HTTPStatus, DurationMS: item.DurationMS, ResponseExcerpt: item.ResponseExcerpt,
				RequestID: item.RequestID, ReturnedModel: item.ReturnedModel, Usage: item.Usage,
				RateLimits: item.RateLimits, Counter: item.CounterEvidence, Redacted: item.Redacted,
			})
		}
		probes = append(probes, detection.ProbeResult{
			ID: probe.ID, Name: probe.Name, Category: probe.Category, Status: detection.ProbeStatus(probe.Status),
			Confidence: probe.Confidence, Summary: probe.Summary, FailureReason: probe.FailureReason,
			ReasonCode: probe.ReasonCode, PossibleCauses: probe.PossibleCauses, Recommendations: probe.Recommendations,
			Evidence: evidence,
		})
	}
	return detection.VerificationReport{
		ReportID: report.ReportID, RuleVersion: report.RuleVersion, StartedAt: report.StartedAt,
		CompletedAt: report.CompletedAt, BaseURL: report.BaseURL, Protocol: detection.Protocol(report.Protocol),
		Model: report.Model, Mode: report.Mode, Summary: detection.ReportSummary{
			Total: report.Summary.Total, Success: report.Summary.Success, Failed: report.Summary.Failed,
			Partial: report.Summary.Partial, Inconclusive: report.Summary.Inconclusive,
			NotApplicable: report.Summary.NotApplicable, Unavailable: report.Summary.Unavailable,
		}, Source: report.Source, EstimatedCostUSD: report.EstimatedCostUSD, Probes: probes,
		Notes: report.Notes, IntegritySHA256: report.IntegritySHA256,
	}
}
