package admin

import (
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

type officialSourceChange struct {
	Provider       string `json:"provider"`
	CurrentHash    string `json:"current_hash"`
	PreviousHash   string `json:"previous_hash,omitempty"`
	CurrentStatus  string `json:"current_status"`
	ContentChanged bool   `json:"content_changed"`
	Comparable     bool   `json:"comparable"`
}

// SourceChanges reports *page-content* changes, not authenticated price changes.
// A changed HTML response may simply be a documentation or layout update.
func (h *OfficialPricingHandler) SourceChanges(c *gin.Context) {
	if h == nil || h.db == nil {
		response.Error(c, http.StatusServiceUnavailable, "source snapshots unavailable")
		return
	}
	result := make([]officialSourceChange, 0, len(officialPriceSources))
	for _, src := range officialPriceSources {
		rows, err := h.db.QueryContext(c.Request.Context(), `SELECT source_sha256,status FROM official_pricing_snapshots WHERE provider=$1 ORDER BY id DESC LIMIT 2`, src.Provider)
		if err != nil {
			response.Error(c, http.StatusServiceUnavailable, "source history unavailable")
			return
		}
		hashes := make([]string, 0, 2)
		statuses := make([]string, 0, 2)
		for rows.Next() {
			var hash, status string
			if err := rows.Scan(&hash, &status); err != nil {
				_ = rows.Close()
				response.Error(c, 500, "source history failed")
				return
			}
			hashes = append(hashes, hash)
			statuses = append(statuses, status)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			response.Error(c, 500, "source history failed")
			return
		}
		_ = rows.Close()
		if len(hashes) == 0 {
			continue
		}
		row := officialSourceChange{Provider: src.Provider, CurrentHash: hashes[0], CurrentStatus: statuses[0]}
		if len(hashes) > 1 {
			row.PreviousHash = hashes[1]
			row.Comparable = true
			row.ContentChanged = hashes[0] != hashes[1]
		}
		result = append(result, row)
	}
	response.Success(c, gin.H{"items": result, "note": "Source-content changes do not establish model price changes"})
}
