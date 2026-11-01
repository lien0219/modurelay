package detection

import (
	"context"
	"encoding/json"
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

// DetectionReportStore is the persistence boundary used by the admin
// verification handler. Keeping this interface in the domain package avoids
// making HTTP handlers depend on a concrete SQL repository package.
type DetectionReportStore interface {
	Save(context.Context, DetectionReportRecord) error
	Get(context.Context, string) (DetectionReportRecord, error)
	List(context.Context, DetectionReportQuery) (DetectionReportPage, error)
	Compare(context.Context, []string) ([]DetectionReportRecord, error)
}
