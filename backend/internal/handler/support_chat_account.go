package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func supportChatAccount(c *gin.Context) (int64, bool) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.ErrorFrom(c, service.ErrSupportChatSession)
		return 0, false
	}
	return subject.UserID, true
}

func (h *SupportChatHandler) GetAccount(c *gin.Context) {
	userID, ok := supportChatAccount(c)
	if !ok {
		return
	}
	after, before, ok := supportChatCursors(c)
	if !ok {
		return
	}
	result, err := h.service.GetAccount(c.Request.Context(), userID, after, before)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

func (h *SupportChatHandler) StartAccountSession(c *gin.Context) {
	userID, ok := supportChatAccount(c)
	if !ok {
		return
	}
	var req struct {
		ConversationID int64 `json:"conversation_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ErrorFrom(c, service.ErrSupportChatInvalid)
		return
	}
	result, err := h.service.StartAccount(c.Request.Context(), userID, req.ConversationID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

func (h *SupportChatHandler) SendAccount(c *gin.Context) {
	userID, ok := supportChatAccount(c)
	if !ok {
		return
	}
	var req struct {
		ConversationID int64 `json:"conversation_id"`
		service.SupportChatMessageInput
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ErrorFrom(c, service.ErrSupportChatInvalid)
		return
	}
	result, err := h.service.SendAccount(c.Request.Context(), userID, req.ConversationID, req.SupportChatMessageInput)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}
