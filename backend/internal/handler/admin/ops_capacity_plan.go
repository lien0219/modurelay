package admin

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/admissionplan"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

func (h *OpsHandler) requireCapacityPlanning(c *gin.Context) bool {
	c.Header("Cache-Control", "no-store")
	if h.opsService == nil {
		response.Error(c, http.StatusServiceUnavailable, "Ops service not available")
		return false
	}
	if err := h.opsService.RequireMonitoringEnabled(c.Request.Context()); err != nil {
		response.ErrorFrom(c, err)
		return false
	}
	return true
}

func (h *OpsHandler) GetCapacityPlanContext(c *gin.Context) {
	if !h.requireCapacityPlanning(c) {
		return
	}
	response.Success(c, h.opsService.CapacityPlanContext(c.Request.Context()))
}

// Read-only scenario evaluation. A budget deficit is a useful result, not a
// transport error. Only return stable reason codes for localization.
func (h *OpsHandler) CalculateCapacityPlan(c *gin.Context) {
	if !h.requireCapacityPlanning(c) {
		return
	}
	// Zero hot demand is meaningful (ordinary traffic only). Do not silently
	// treat a missing or null target as a request to remove the burst lane.
	var payload struct {
		admissionplan.Input
		Hot *int `json:"hot"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 4096))
	dec.DisallowUnknownFields()
	if dec.Decode(&payload) != nil || payload.Hot == nil || !errors.Is(dec.Decode(new(any)), io.EOF) {
		response.BadRequest(c, "Invalid capacity plan inputs")
		return
	}
	in := payload.Input
	in.Hot = *payload.Hot
	p, err := in.Plan()
	issues := []string{}
	switch {
	case errors.Is(err, admissionplan.ErrInvalidInput):
		response.BadRequest(c, "Invalid capacity plan inputs")
		return
	case errors.Is(err, admissionplan.ErrScale):
		issues = append(issues, "scale")
	case err != nil:
		if errors.Is(err, admissionplan.ErrLanes) {
			issues = append(issues, "lanes")
		}
		if errors.Is(err, admissionplan.ErrQuota) {
			issues = append(issues, "quota")
		}
		if errors.Is(err, admissionplan.ErrTested) {
			issues = append(issues, "tested")
		}
		if in.Site < p.RequiredSite {
			issues = append(issues, "site")
		}
		if in.WriterBudget < p.WriterConnections {
			issues = append(issues, "writer")
		}
		if len(issues) == 0 {
			response.BadRequest(c, "Invalid capacity plan inputs")
			return
		}
	}
	response.Success(c, gin.H{"plan": p, "issues": issues})
}
