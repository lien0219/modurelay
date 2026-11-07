package admin

import (
	"bytes"
	"encoding/json"
	"log/slog"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type groupUserWhitelistForm struct {
	Enabled  *bool    `json:"whitelist_enabled"`
	Revision *int64   `json:"revision"`
	UserIDs  []int64  `json:"user_ids"`
	Emails   []string `json:"emails"`
}

func (f *groupUserWhitelistForm) UnmarshalJSON(raw []byte) error {
	type plain groupUserWhitelistForm
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	return decoder.Decode((*plain)(f))
}

func (h *GroupHandler) prepareUserWhitelistForm(c *gin.Context, form *groupUserWhitelistForm, create bool) (*service.GroupWhitelistWrite, bool) {
	if form == nil {
		return nil, true
	}
	actorID, ok := h.requireUserWhitelistAdmin(c)
	if !ok {
		return nil, false
	}
	if form.Enabled == nil || form.Revision == nil || (create && *form.Revision != 0) {
		response.BadRequest(c, "whitelist_enabled and a valid revision are required")
		return nil, false
	}
	input, err := service.NormalizeGroupWhitelistUpdate(service.GroupWhitelistUpdate{
		Enabled: *form.Enabled, Revision: *form.Revision, UserIDs: form.UserIDs, Emails: form.Emails,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return nil, false
	}
	return &service.GroupWhitelistWrite{ActorID: actorID, Config: input}, true
}

func (h *GroupHandler) refreshUserWhitelistForm(c *gin.Context, groupID int64, write *service.GroupWhitelistWrite) {
	if write == nil {
		return
	}
	// The repository committed group fields and membership together. A refresh
	// failure must not report the committed write as a failed create/update.
	if err := h.groupWhitelist.Refresh(c.Request.Context()); err != nil {
		slog.Warn("group whitelist saved; local refresh pending", "group_id", groupID, "error", err)
	}
	middleware.SetAuditExtra(c, map[string]any{
		"whitelist_enabled":        write.Config.Enabled,
		"whitelist_config_version": write.Config.Revision + 1,
	})
}
