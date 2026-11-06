package admin

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// Existing constructors remain unchanged for callers that don't manage this
// extension. Production wiring always supplies the authorization service.
func ProvideGroupHandler(admin service.AdminService, dashboard *service.DashboardService, capacity *service.GroupCapacityService, cfg *config.Config, whitelist *service.GroupWhitelistService) *GroupHandler {
	h := NewGroupHandlerWithConfig(admin, dashboard, capacity, cfg)
	h.groupWhitelist = whitelist
	return h
}

func (h *GroupHandler) requireUserWhitelistAdmin(c *gin.Context) (int64, bool) {
	subject, authenticated := middleware.GetAuthSubjectFromContext(c)
	role, _ := middleware.GetUserRoleFromContext(c)
	if !authenticated || subject.UserID <= 0 || role != service.RoleAdmin || adminaccess.RestrictedFromContext(c.Request.Context()) != nil {
		response.Forbidden(c, "Full administrator access is required to manage group user whitelists")
		return 0, false
	}
	if h.groupWhitelist == nil {
		response.ErrorFrom(c, service.ErrGroupWhitelistUnavailable)
		return 0, false
	}
	return subject.UserID, true
}

func decodeUserWhitelistBody(c *gin.Context, target any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	err := decoder.Decode(target)
	if err == nil && decoder.Decode(new(any)) != io.EOF {
		err = errors.New("unexpected trailing JSON")
	}
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			response.Error(c, http.StatusRequestEntityTooLarge, "Whitelist request body is too large")
		} else {
			response.BadRequest(c, "Invalid whitelist request body")
		}
		return false
	}
	return true
}

func (h *GroupHandler) GetUserWhitelist(c *gin.Context) {
	if _, ok := h.requireUserWhitelistAdmin(c); !ok {
		return
	}
	groupID, ok := parsePositiveIDParam(c, "id")
	if !ok {
		return
	}
	config, err := h.groupWhitelist.Get(c.Request.Context(), groupID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	middleware.SetAuditAction(c, "admin.groups.user_whitelist.read")
	response.Success(c, config)
}

func (h *GroupHandler) UpdateUserWhitelist(c *gin.Context) {
	actorID, ok := h.requireUserWhitelistAdmin(c)
	if !ok {
		return
	}
	groupID, ok := parsePositiveIDParam(c, "id")
	if !ok {
		return
	}
	var request struct {
		Enabled  *bool    `json:"whitelist_enabled"`
		Revision *int64   `json:"revision"`
		UserIDs  []int64  `json:"user_ids"`
		Emails   []string `json:"emails"`
	}
	if !decodeUserWhitelistBody(c, &request) {
		return
	}
	if request.Enabled == nil || request.Revision == nil {
		response.BadRequest(c, "whitelist_enabled and revision are required")
		return
	}
	middleware.SetAuditAction(c, "admin.groups.user_whitelist.update")
	config, err := h.groupWhitelist.Replace(c.Request.Context(), groupID, actorID, service.GroupWhitelistUpdate{
		Enabled: *request.Enabled, Revision: *request.Revision, UserIDs: request.UserIDs, Emails: request.Emails,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	middleware.SetAuditExtra(c, map[string]any{"enabled": config.Enabled, "matched_count": len(config.Users), "config_version": config.Revision})
	response.Success(c, config)
}

func (h *GroupHandler) ResolveUserWhitelistEmails(c *gin.Context) {
	if _, ok := h.requireUserWhitelistAdmin(c); !ok {
		return
	}
	// ID zero is the create form: resolution is read-only and still requires
	// the same full-administrator identity as an existing group's whitelist.
	var groupID int64
	if c.Param("id") != "0" {
		var ok bool
		groupID, ok = parsePositiveIDParam(c, "id")
		if !ok {
			return
		}
	}
	var request struct {
		Emails []string `json:"emails"`
	}
	if !decodeUserWhitelistBody(c, &request) {
		return
	}
	// Validate the group as well as the input; email resolution is not a
	// general unauthenticated account-existence lookup.
	if groupID > 0 {
		if _, err := h.groupWhitelist.Get(c.Request.Context(), groupID); err != nil {
			response.ErrorFrom(c, err)
			return
		}
	}
	users, err := h.groupWhitelist.ResolveEmails(c.Request.Context(), request.Emails)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	middleware.SetAuditAction(c, "admin.groups.user_whitelist.resolve")
	middleware.SetAuditExtra(c, map[string]any{"matched_count": len(users)})
	response.Success(c, users)
}

func (h *GroupHandler) GetUserWhitelistSummary(c *gin.Context) {
	if _, ok := h.requireUserWhitelistAdmin(c); !ok {
		return
	}
	ids := make([]int64, 0)
	seen := make(map[int64]struct{})
	raw := strings.TrimSpace(c.Query("group_ids"))
	if raw != "" {
		parts := strings.Split(raw, ",")
		if len(parts) > service.MaxGroupWhitelistEmailBatch {
			response.BadRequest(c, "Too many group IDs")
			return
		}
		for _, value := range parts {
			id, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
			if err != nil || id <= 0 {
				response.BadRequest(c, "Invalid group ID")
				return
			}
			if _, exists := seen[id]; !exists {
				seen[id] = struct{}{}
				ids = append(ids, id)
			}
		}
	}
	summaries, err := h.groupWhitelist.Summaries(c.Request.Context(), ids)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, summaries)
}
