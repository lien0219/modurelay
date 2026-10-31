package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// DetectionReportRecord is the durable, redacted representation of one
// provider verification run. ReportJSON is intentionally stored as JSONB so
// the schema can retain new evidence fields without a destructive migration.
type DetectionReportRecord struct {
	ReportID        string
	StartedAt       time.Time
	CompletedAt     time.Time
	BaseURL         string
	Protocol        string
	Model           string
	Mode            string
	SourceLevel     string
	Summary         json.RawMessage
	ReportJSON      json.RawMessage
	RuleVersion     string
	IntegritySHA256 string
	EstimatedCost   float64
	CreatedAt       time.Time
}

type DetectionReportQuery struct {
	Page        int
	PageSize    int
	Protocol    string
	Model       string
	SourceLevel string
	From        time.Time
	To          time.Time
}

type DetectionReportPage struct {
	Items    []DetectionReportRecord
	Total    int64
	Page     int
	PageSize int
	Pages    int
}

type DetectionReportRepository struct {
	db *sql.DB
}

func NewDetectionReportRepository(db *sql.DB) *DetectionReportRepository {
	return &DetectionReportRepository{db: db}
}

func (r *DetectionReportRepository) Save(ctx context.Context, record DetectionReportRecord) error {
	if r == nil || r.db == nil {
		return errors.New("detection report repository is unavailable")
	}
	if strings.TrimSpace(record.ReportID) == "" {
		return errors.New("report id is required")
	}
	if len(record.ReportJSON) == 0 || !json.Valid(record.ReportJSON) {
		return errors.New("report json must be valid")
	}
	if len(record.Summary) == 0 || !json.Valid(record.Summary) {
		return errors.New("report summary must be valid")
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO detection_reports (
			report_id, started_at, completed_at, base_url, protocol, model, mode,
			source_level, summary, report_json, rule_version, integrity_sha256,
			estimated_cost_usd
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, $10::jsonb, $11, $12, $13)
		ON CONFLICT (report_id) DO UPDATE SET
			completed_at = EXCLUDED.completed_at,
			base_url = EXCLUDED.base_url,
			protocol = EXCLUDED.protocol,
			model = EXCLUDED.model,
			mode = EXCLUDED.mode,
			source_level = EXCLUDED.source_level,
			summary = EXCLUDED.summary,
			report_json = EXCLUDED.report_json,
			rule_version = EXCLUDED.rule_version,
			integrity_sha256 = EXCLUDED.integrity_sha256,
			estimated_cost_usd = EXCLUDED.estimated_cost_usd
	`, record.ReportID, record.StartedAt.UTC(), record.CompletedAt.UTC(), record.BaseURL,
		record.Protocol, record.Model, record.Mode, record.SourceLevel, string(record.Summary),
		string(record.ReportJSON), record.RuleVersion, record.IntegritySHA256, record.EstimatedCost)
	return err
}

func (r *DetectionReportRepository) Get(ctx context.Context, reportID string) (DetectionReportRecord, error) {
	if r == nil || r.db == nil {
		return DetectionReportRecord{}, errors.New("detection report repository is unavailable")
	}
	reportID = strings.TrimSpace(reportID)
	if reportID == "" || len(reportID) > 128 {
		return DetectionReportRecord{}, errors.New("invalid report id")
	}
	return r.scanOne(r.db.QueryRowContext(ctx, detectionReportSelect+" WHERE report_id = $1", reportID))
}

func (r *DetectionReportRepository) List(ctx context.Context, query DetectionReportQuery) (DetectionReportPage, error) {
	if r == nil || r.db == nil {
		return DetectionReportPage{}, errors.New("detection report repository is unavailable")
	}
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PageSize < 1 || query.PageSize > 100 {
		query.PageSize = 20
	}
	conditions := make([]string, 0, 5)
	args := make([]any, 0, 7)
	add := func(condition string, value any) {
		args = append(args, value)
		conditions = append(conditions, fmt.Sprintf(condition, len(args)))
	}
	if value := strings.TrimSpace(query.Protocol); value != "" {
		add("protocol = $%d", value)
	}
	if value := strings.TrimSpace(query.Model); value != "" {
		add("model = $%d", value)
	}
	if value := strings.TrimSpace(query.SourceLevel); value != "" {
		add("source_level = $%d", value)
	}
	if !query.From.IsZero() {
		add("completed_at >= $%d", query.From.UTC())
	}
	if !query.To.IsZero() {
		add("completed_at < $%d", query.To.UTC())
	}
	where := ""
	if len(conditions) > 0 {
		where = " WHERE " + strings.Join(conditions, " AND ")
	}
	var total int64
	if err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM detection_reports"+where, args...).Scan(&total); err != nil {
		return DetectionReportPage{}, err
	}
	offset := (query.Page - 1) * query.PageSize
	listArgs := append(append([]any{}, args...), query.PageSize, offset)
	rows, err := r.db.QueryContext(ctx, detectionReportSelect+where+" ORDER BY completed_at DESC, report_id DESC LIMIT $"+fmt.Sprint(len(args)+1)+" OFFSET $"+fmt.Sprint(len(args)+2), listArgs...)
	if err != nil {
		return DetectionReportPage{}, err
	}
	defer rows.Close()
	items := make([]DetectionReportRecord, 0, query.PageSize)
	for rows.Next() {
		item, scanErr := scanDetectionReport(rows)
		if scanErr != nil {
			return DetectionReportPage{}, scanErr
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return DetectionReportPage{}, err
	}
	pages := int((total + int64(query.PageSize) - 1) / int64(query.PageSize))
	if pages == 0 {
		pages = 1
	}
	return DetectionReportPage{Items: items, Total: total, Page: query.Page, PageSize: query.PageSize, Pages: pages}, nil
}

func (r *DetectionReportRepository) Compare(ctx context.Context, reportIDs []string) ([]DetectionReportRecord, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("detection report repository is unavailable")
	}
	if len(reportIDs) < 2 || len(reportIDs) > 5 {
		return nil, errors.New("compare requires between 2 and 5 report ids")
	}
	items := make([]DetectionReportRecord, 0, len(reportIDs))
	seen := make(map[string]struct{}, len(reportIDs))
	for _, id := range reportIDs {
		id = strings.TrimSpace(id)
		if id == "" || len(id) > 128 {
			return nil, errors.New("invalid report id")
		}
		if _, ok := seen[id]; ok {
			return nil, errors.New("duplicate report id")
		}
		seen[id] = struct{}{}
	}
	for _, id := range reportIDs {
		id = strings.TrimSpace(id)
		item, err := r.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

const detectionReportSelect = `SELECT report_id, started_at, completed_at, base_url, protocol, model, mode,
	source_level, summary, report_json, rule_version, integrity_sha256, estimated_cost_usd, created_at
	FROM detection_reports`

type detectionReportScanner interface {
	Scan(dest ...any) error
}

func (r *DetectionReportRepository) scanOne(row detectionReportScanner) (DetectionReportRecord, error) {
	return scanDetectionReport(row)
}

func scanDetectionReport(row detectionReportScanner) (DetectionReportRecord, error) {
	var record DetectionReportRecord
	var summary, reportJSON []byte
	if err := row.Scan(&record.ReportID, &record.StartedAt, &record.CompletedAt, &record.BaseURL,
		&record.Protocol, &record.Model, &record.Mode, &record.SourceLevel, &summary, &reportJSON,
		&record.RuleVersion, &record.IntegritySHA256, &record.EstimatedCost, &record.CreatedAt); err != nil {
		return DetectionReportRecord{}, err
	}
	record.Summary = append(json.RawMessage(nil), summary...)
	record.ReportJSON = append(json.RawMessage(nil), reportJSON...)
	return record, nil
}
