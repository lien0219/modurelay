package admin

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/detection"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func storedDetectionReportForTest() detectionReport {
	report := detectionReport{
		ReportID:    "report-history-test",
		StartedAt:   time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC),
		CompletedAt: time.Date(2026, 11, 1, 0, 0, 1, 0, time.UTC),
		BaseURL:     "https://api.example.com/v1",
		Protocol:    detectionProtocolOpenAI,
		Model:       "gpt-test",
		Mode:        detectionModeStandard,
		Summary:     detectionSummary{Total: 1, Success: 1},
		Probes: []detectionProbeResult{{
			ID: "openai.basic", Name: "Basic", Category: "Protocol", Status: "success", Confidence: 1,
			Summary: "verified", Evidence: []detectionEvidence{{Kind: "http_probe", Label: "request", HTTPStatus: 200, Redacted: true}},
		}},
		Source:      detectionSourceConclusionForTest(),
		RuleVersion: detectionRuleVersion,
	}
	finalizeDetectionReport(&report)
	return report
}

func detectionSourceConclusionForTest() detection.SourceConclusion {
	return detection.SourceConclusion{Level: detection.SourceEndpointVerified, Summary: "official endpoint only"}
}

func reportRowForHistoryTest(report detectionReport) *sqlmock.Rows {
	data, err := json.Marshal(report)
	if err != nil {
		panic(err)
	}
	summary, err := json.Marshal(report.Summary)
	if err != nil {
		panic(err)
	}
	created := report.CompletedAt.Add(time.Second)
	return sqlmock.NewRows([]string{
		"report_id", "started_at", "completed_at", "base_url", "protocol", "model", "mode", "source_level",
		"summary", "report_json", "rule_version", "integrity_sha256", "estimated_cost_usd", "created_at",
	}).AddRow(report.ReportID, report.StartedAt, report.CompletedAt, report.BaseURL, report.Protocol, report.Model,
		report.Mode, report.Source.Level, summary, data, report.RuleVersion, report.IntegritySHA256, 0.01, created)
}

func detectionHistoryRouter(handler *DetectionCenterHandler, method, path string) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest(method, path, nil)
	return context, recorder
}

func TestDetectionCenterHistoryDetailVerifiesStoredIntegrity(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	report := storedDetectionReportForTest()
	expectation := mock.ExpectQuery(regexp.QuoteMeta("SELECT report_id, started_at, completed_at, base_url, protocol, model, mode,"))
	expectation.WithArgs(report.ReportID).WillReturnRows(reportRowForHistoryTest(report))

	handler := NewDetectionCenterHandler(repository.NewDetectionReportRepository(db))
	c, recorder := detectionHistoryRouter(handler, http.MethodGet, "/history/"+report.ReportID)
	c.Params = gin.Params{{Key: "id", Value: report.ReportID}}
	handler.HistoryDetail(c)

	require.Equal(t, http.StatusOK, recorder.Code)
	body, readErr := io.ReadAll(recorder.Body)
	require.NoError(t, readErr)
	require.Contains(t, string(body), report.ReportID)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDetectionCenterHistoryDetailRejectsTamperedIntegrity(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	report := storedDetectionReportForTest()
	report.IntegritySHA256 = "tampered"
	expectation := mock.ExpectQuery(regexp.QuoteMeta("SELECT report_id, started_at, completed_at, base_url, protocol, model, mode,"))
	expectation.WithArgs(report.ReportID).WillReturnRows(reportRowForHistoryTest(report))

	handler := NewDetectionCenterHandler(repository.NewDetectionReportRepository(db))
	c, recorder := detectionHistoryRouter(handler, http.MethodGet, "/history/"+report.ReportID)
	c.Params = gin.Params{{Key: "id", Value: report.ReportID}}
	handler.HistoryDetail(c)

	require.Equal(t, http.StatusInternalServerError, recorder.Code)
	require.NoError(t, mock.ExpectationsWereMet())
}
