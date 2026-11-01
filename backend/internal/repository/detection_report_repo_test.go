package repository

import (
	"context"
	"encoding/json"
	"regexp"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func detectionReportRecordForTest() DetectionReportRecord {
	return DetectionReportRecord{
		ReportID: "report-test-1", StartedAt: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC),
		CompletedAt: time.Date(2026, 11, 1, 0, 0, 1, 0, time.UTC), BaseURL: "https://api.example.com/v1",
		Protocol: "openai", Model: "gpt-test", Mode: "standard", SourceLevel: "compatible_unverified",
		Summary: json.RawMessage(`{"total":1,"success":1}`), ReportJSON: json.RawMessage(`{"report_id":"report-test-1"}`),
		RuleVersion: "verification-engine-test", IntegritySHA256: "abc123", EstimatedCost: 0.01,
	}
}

func TestDetectionReportRepositorySaveUsesRedactedJSONB(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO detection_reports")).
		WithArgs("report-test-1", sqlmock.AnyArg(), sqlmock.AnyArg(), "https://api.example.com/v1", "openai", "gpt-test", "standard", "compatible_unverified", `{"total":1,"success":1}`, `{"report_id":"report-test-1"}`, "verification-engine-test", "abc123", 0.01).
		WillReturnResult(sqlmock.NewResult(0, 1))

	err = NewDetectionReportRepository(db).Save(context.Background(), detectionReportRecordForTest())
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDetectionReportRepositoryListAppliesFiltersAndPagination(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	query := `SELECT COUNT\(\*\) FROM detection_reports WHERE protocol = \$1 AND model = \$2`
	mock.ExpectQuery(query).WithArgs("openai", "gpt-test").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery(`SELECT report_id, started_at, completed_at, base_url, protocol, model, mode,`).
		WithArgs("openai", "gpt-test", 10, 0).
		WillReturnRows(sqlmock.NewRows([]string{"report_id", "started_at", "completed_at", "base_url", "protocol", "model", "mode", "source_level", "summary", "report_json", "rule_version", "integrity_sha256", "estimated_cost_usd", "created_at"}).
			AddRow("report-test-1", time.Now(), time.Now(), "https://api.example.com/v1", "openai", "gpt-test", "standard", "compatible_unverified", []byte(`{"total":1}`), []byte(`{"report_id":"report-test-1"}`), "test", "abc", 0.01, time.Now()))

	page, err := NewDetectionReportRepository(db).List(context.Background(), DetectionReportQuery{Page: 1, PageSize: 10, Protocol: "openai", Model: "gpt-test"})
	require.NoError(t, err)
	require.Equal(t, int64(1), page.Total)
	require.Len(t, page.Items, 1)
	require.Equal(t, "report-test-1", page.Items[0].ReportID)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDetectionReportRepositoryCompareRejectsDuplicateIDs(t *testing.T) {
	db, _, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	_, err = NewDetectionReportRepository(db).Compare(context.Background(), []string{"report-1", "report-1"})
	require.ErrorContains(t, err, "duplicate")
}

func TestDetectionReportRepositoryGetRejectsInvalidIDBeforeSQL(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	_, err = NewDetectionReportRepository(db).Get(context.Background(), " ")
	require.Error(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}
