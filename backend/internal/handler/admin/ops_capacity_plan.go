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
	var in admissionplan.Input
	dec := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 4096))
	dec.DisallowUnknownFields()
	if dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF || in.Site < 2 || in.Site > 2000000 || in.WriterBudget < 1 || in.WriterBudget > 2000000000 {
		response.BadRequest(c, "Invalid capacity plan inputs")
		return
	}
	p, err := in.Plan()
	issues := []string{}
	switch {
	case errors.Is(err, admissionplan.ErrInvalidInput):
		response.BadRequest(c, "Invalid capacity plan inputs")
		return
	case errors.Is(err, admissionplan.ErrScale):
		issues = append(issues, "scale")
	case errors.Is(err, admissionplan.ErrLanes):
		issues = append(issues, "lanes")
	case err != nil:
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
