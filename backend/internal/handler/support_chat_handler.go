package handler

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"math"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

const (
	supportChatSecureCookie = "__Host-modurelay-support-chat"
	supportChatHTTPCookie   = "modurelay-support-chat-dev"
	supportChatPath         = "/api/v1/support-chat"
	supportChatMaxBody      = 32 << 10
)

type SupportChatHandler struct{ service *service.SupportChatService }

func NewSupportChatHandler(chat *service.SupportChatService) *SupportChatHandler {
	return &SupportChatHandler{service: chat}
}

// Browser chat is same-origin. A different origin must not cause a cookie-
// authenticated send or get the transcript, even if global CORS permits it.
func SupportChatPrivateRequest(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	site := c.GetHeader("Sec-Fetch-Site")
	origin := c.GetHeader("Origin")
	if (site != "" && site != "same-origin" && site != "none") ||
		(site != "same-origin" && origin != "" && !supportChatOriginMatches(c, origin)) {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	if c.Request.Method == http.MethodPost {
		contentType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
		if err != nil || contentType != "application/json" {
			c.AbortWithStatus(http.StatusUnsupportedMediaType)
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, supportChatMaxBody)
	}
	c.Next()
}

func supportChatOriginMatches(c *gin.Context, origin string) bool {
	parsed, err := url.Parse(origin)
	scheme := "http"
	if isRequestHTTPS(c) {
		scheme = "https"
	}
	return err == nil && parsed.User == nil && parsed.Path == "" && parsed.RawQuery == "" && parsed.Fragment == "" &&
		parsed.Scheme == scheme && strings.EqualFold(parsed.Host, c.Request.Host)
}

func supportChatVisitorHash(c *gin.Context) []byte {
	name := supportChatHTTPCookie
	if isRequestHTTPS(c) {
		name = supportChatSecureCookie
	}
	cookie, err := c.Request.Cookie(name)
	if err != nil || len(cookie.Value) != base64.RawURLEncoding.EncodedLen(32) {
		return nil
	}
	token, err := base64.RawURLEncoding.Strict().DecodeString(cookie.Value)
	if err != nil || len(token) != 32 {
		return nil
	}
	hash := sha256.Sum256(token)
	return hash[:]
}

// Rate limiting uses the same validated credential as transcript access.
// Never use an unvalidated client-supplied ID as a limiter identity.
func SupportChatVisitorRateKey(c *gin.Context) string {
	return hex.EncodeToString(supportChatVisitorHash(c))
}

func (h *SupportChatHandler) StartVisitorSession(c *gin.Context) {
	if hash := supportChatVisitorHash(c); len(hash) > 0 {
		result, err := h.service.GetVisitor(c.Request.Context(), hash, math.MaxInt64, 0)
		if err != nil && !errors.Is(err, service.ErrSupportChatSession) {
			response.ErrorFrom(c, err)
			return
		}
		if err == nil && (result == nil || result.Conversation.Status != service.SupportChatClosed) {
			response.Success(c, nil)
			return
		}
	}
	token := make([]byte, 32)
	if _, err := rand.Read(token); err != nil {
		response.InternalError(c, "could not start chat session")
		return
	}
	cookie := &http.Cookie{Name: supportChatHTTPCookie, Value: base64.RawURLEncoding.EncodeToString(token), Path: supportChatPath,
		MaxAge: service.SupportChatSessionDays * 86400, HttpOnly: true, SameSite: http.SameSiteStrictMode}
	if isRequestHTTPS(c) {
		cookie.Name, cookie.Path, cookie.Secure = supportChatSecureCookie, "/", true
	}
	http.SetCookie(c.Writer, cookie)
	response.Success(c, nil)
}

func supportChatQueryID(value string) (int64, bool) {
	if value == "" {
		return 0, true
	}
	id, err := strconv.ParseInt(value, 10, 64)
	return id, err == nil && id > 0
}

func supportChatCursors(c *gin.Context) (after, before int64, ok bool) {
	after, validAfter := supportChatQueryID(c.Query("after"))
	before, validBefore := supportChatQueryID(c.Query("before"))
	ok = validAfter && validBefore && (after == 0 || before == 0)
	if !ok {
		response.ErrorFrom(c, service.ErrSupportChatInvalid)
	}
	return
}

func (h *SupportChatHandler) GetVisitor(c *gin.Context) {
	after, before, ok := supportChatCursors(c)
	if !ok {
		return
	}
	result, err := h.service.GetVisitor(c.Request.Context(), supportChatVisitorHash(c), after, before)
	if errors.Is(err, service.ErrSupportChatSession) {
		response.Success(c, nil)
		return
	}
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

func (h *SupportChatHandler) SendVisitor(c *gin.Context) {
	var req struct {
		ConversationID int64 `json:"conversation_id"`
		service.SupportChatMessageInput
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ErrorFrom(c, service.ErrSupportChatInvalid)
		return
	}
	result, err := h.service.SendVisitor(c.Request.Context(), supportChatVisitorHash(c), req.ConversationID, req.SupportChatMessageInput)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

func supportChatAdmin(c *gin.Context) (int64, bool) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "Administrator authentication required")
		return 0, false
	}
	role, _ := middleware.GetUserRoleFromContext(c)
	if role != service.RoleAdmin || c.GetHeader("X-API-Key") != "" {
		response.Forbidden(c, "Chat is available to signed-in administrators only")
		return 0, false
	}
	return subject.UserID, true
}

func supportChatAdminID(c *gin.Context) (int64, bool) {
	id, ok := supportChatQueryID(c.Param("id"))
	if !ok || id == 0 {
		response.ErrorFrom(c, service.ErrSupportChatInvalid)
		return 0, false
	}
	return id, true
}

func (h *SupportChatHandler) ListAdmin(c *gin.Context) {
	adminID, ok := supportChatAdmin(c)
	if !ok {
		return
	}
	filter := c.DefaultQuery("filter", service.SupportChatFilterOpen)
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil {
		response.ErrorFrom(c, service.ErrSupportChatInvalid)
		return
	}
	result, err := h.service.ListAdmin(c.Request.Context(), filter, page, adminID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

func (h *SupportChatHandler) ListAssignees(c *gin.Context) {
	adminID, ok := supportChatAdmin(c)
	if !ok {
		return
	}
	result, err := h.service.ListAssignees(c.Request.Context(), adminID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

func (h *SupportChatHandler) ChangeAssignment(c *gin.Context) {
	adminID, ok := supportChatAdmin(c)
	if !ok {
		return
	}
	id, ok := supportChatAdminID(c)
	if !ok {
		return
	}
	var input service.SupportChatAssignmentInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.ErrorFrom(c, service.ErrSupportChatInvalid)
		return
	}
	assignee, err := h.service.ChangeAssignment(c.Request.Context(), id, adminID, input)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"assignee": assignee})
}

func (h *SupportChatHandler) UnreadCountAdmin(c *gin.Context) {
	if _, ok := supportChatAdmin(c); !ok {
		return
	}
	count, err := h.service.CountAdminUnread(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"count": count})
}

func (h *SupportChatHandler) GetAdmin(c *gin.Context) {
	if _, ok := supportChatAdmin(c); !ok {
		return
	}
	id, ok := supportChatAdminID(c)
	if !ok {
		return
	}
	after, before, ok := supportChatCursors(c)
	if !ok {
		return
	}
	result, err := h.service.GetAdmin(c.Request.Context(), id, after, before)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

func (h *SupportChatHandler) SendAdmin(c *gin.Context) {
	adminID, ok := supportChatAdmin(c)
	if !ok {
		return
	}
	id, ok := supportChatAdminID(c)
	if !ok {
		return
	}
	var message service.SupportChatMessageInput
	if err := c.ShouldBindJSON(&message); err != nil {
		response.ErrorFrom(c, service.ErrSupportChatInvalid)
		return
	}
	result, err := h.service.SendAdmin(c.Request.Context(), id, adminID, message)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

func (h *SupportChatHandler) ReadAdmin(c *gin.Context) {
	adminID, ok := supportChatAdmin(c)
	if !ok {
		return
	}
	id, ok := supportChatAdminID(c)
	if !ok {
		return
	}
	var req struct {
		Through int64 `json:"through"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ErrorFrom(c, service.ErrSupportChatInvalid)
		return
	}
	if err := h.service.MarkAdminRead(c.Request.Context(), id, req.Through, adminID); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, nil)
}

func (h *SupportChatHandler) CloseAdmin(c *gin.Context) {
	adminID, ok := supportChatAdmin(c)
	if !ok {
		return
	}
	id, ok := supportChatAdminID(c)
	if !ok {
		return
	}
	if err := h.service.CloseAdmin(c.Request.Context(), id, adminID); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, nil)
}
