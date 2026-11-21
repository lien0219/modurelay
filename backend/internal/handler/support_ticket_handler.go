package handler

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type SupportTicketHandler struct{ service *service.SupportTicketService }

func NewSupportTicketHandler(ticketService *service.SupportTicketService) *SupportTicketHandler {
	return &SupportTicketHandler{service: ticketService}
}

func (h *SupportTicketHandler) ListUser(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	page, pageSize := response.ParsePagination(c)
	if pageSize > service.SupportTicketMaxPageSize {
		pageSize = service.SupportTicketMaxPageSize
	}
	result, err := h.service.ListUser(c.Request.Context(), subject.UserID, service.SupportTicketFilter{Status: c.Query("status"), Query: c.Query("q"), Page: page, PageSize: pageSize})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

func (h *SupportTicketHandler) CreateUser(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	input, err := readSupportTicketCreateInput(c)
	if err != nil {
		response.BadRequest(c, "invalid support ticket request")
		return
	}
	result, err := h.service.CreateUser(c.Request.Context(), subject.UserID, input)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Created(c, result)
}

func readSupportTicketCreateInput(c *gin.Context) (service.SupportTicketCreateInput, error) {
	mediaType, params, mediaTypeErr := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if mediaTypeErr != nil || mediaType != "multipart/form-data" {
		var body struct {
			Subject  string `json:"subject"`
			Category string `json:"category"`
			Priority string `json:"priority"`
			Content  string `json:"content"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			return service.SupportTicketCreateInput{}, err
		}
		return service.SupportTicketCreateInput{Subject: body.Subject, Category: body.Category, Priority: body.Priority, Content: body.Content}, nil
	}

	if params["boundary"] == "" {
		return service.SupportTicketCreateInput{}, service.ErrSupportTicketInvalid
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, supportTicketMaxMultipartBytes)
	if err := c.Request.ParseMultipartForm(supportTicketMaxMultipartMemory); err != nil {
		return service.SupportTicketCreateInput{}, err
	}
	if c.Request.MultipartForm == nil {
		return service.SupportTicketCreateInput{}, service.ErrSupportTicketInvalid
	}
	defer func() { _ = c.Request.MultipartForm.RemoveAll() }()
	form := c.Request.MultipartForm
	for field, files := range form.File {
		if field != "attachments" && len(files) > 0 {
			return service.SupportTicketCreateInput{}, service.ErrSupportTicketInvalid
		}
	}
	if len(form.File["attachments"]) > service.SupportTicketMaxAttachments {
		return service.SupportTicketCreateInput{}, service.ErrSupportTicketInvalid
	}
	readField := func(name string) (string, error) {
		values := form.Value[name]
		if len(values) > 1 {
			return "", service.ErrSupportTicketInvalid
		}
		if len(values) == 0 {
			return "", nil
		}
		return values[0], nil
	}
	input := service.SupportTicketCreateInput{}
	var err error
	if input.Subject, err = readField("subject"); err != nil {
		return service.SupportTicketCreateInput{}, err
	}
	if input.Category, err = readField("category"); err != nil {
		return service.SupportTicketCreateInput{}, err
	}
	if input.Priority, err = readField("priority"); err != nil {
		return service.SupportTicketCreateInput{}, err
	}
	if input.Content, err = readField("content"); err != nil {
		return service.SupportTicketCreateInput{}, err
	}
	for _, header := range form.File["attachments"] {
		file, err := header.Open()
		if err != nil {
			return service.SupportTicketCreateInput{}, err
		}
		content, readErr := io.ReadAll(io.LimitReader(file, service.SupportTicketAttachmentMaxBytes+1))
		closeErr := file.Close()
		if readErr != nil {
			return service.SupportTicketCreateInput{}, readErr
		}
		if closeErr != nil {
			return service.SupportTicketCreateInput{}, closeErr
		}
		if len(content) > service.SupportTicketAttachmentMaxBytes {
			return service.SupportTicketCreateInput{}, service.ErrSupportTicketInvalid
		}
		input.Attachments = append(input.Attachments, service.SupportTicketAttachmentInput{
			FileName:    header.Filename,
			ContentType: header.Header.Get("Content-Type"),
			Content:     content,
		})
	}
	return input, nil
}

const (
	supportTicketMaxMultipartBytes  = 5 << 20
	supportTicketMaxMultipartMemory = 4 << 20
)

func (h *SupportTicketHandler) GetUser(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	id, ok := parseSupportTicketID(c)
	if !ok {
		response.BadRequest(c, "invalid support ticket id")
		return
	}
	result, err := h.service.GetUser(c.Request.Context(), subject.UserID, id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

func (h *SupportTicketHandler) GetUserAttachment(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	ticketID, ok := parseSupportTicketID(c)
	if !ok {
		response.BadRequest(c, "invalid support ticket id")
		return
	}
	attachmentID, ok := parseSupportTicketAttachmentID(c)
	if !ok {
		response.BadRequest(c, "invalid support ticket attachment id")
		return
	}
	attachment, err := h.service.GetUserAttachment(c.Request.Context(), subject.UserID, ticketID, attachmentID)
	if response.ErrorFrom(c, err) {
		return
	}
	serveSupportTicketAttachment(c, attachment)
}

func (h *SupportTicketHandler) ReplyUser(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	id, ok := parseSupportTicketID(c)
	if !ok {
		response.BadRequest(c, "invalid support ticket id")
		return
	}
	content, ok := readSupportTicketMessage(c)
	if !ok {
		response.BadRequest(c, "invalid support ticket message")
		return
	}
	result, err := h.service.ReplyUser(c.Request.Context(), subject.UserID, id, content)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

func (h *SupportTicketHandler) CloseUser(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	id, ok := parseSupportTicketID(c)
	if !ok {
		response.BadRequest(c, "invalid support ticket id")
		return
	}
	result, err := h.service.CloseUser(c.Request.Context(), subject.UserID, id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

func (h *SupportTicketHandler) ListAdmin(c *gin.Context) {
	page, pageSize := response.ParsePagination(c)
	if pageSize > service.SupportTicketMaxPageSize {
		pageSize = service.SupportTicketMaxPageSize
	}
	userID, err := optionalTicketUserID(c.Query("user_id"))
	if err != nil {
		response.BadRequest(c, "invalid user_id")
		return
	}
	result, err := h.service.ListAdmin(c.Request.Context(), service.SupportTicketFilter{Status: c.Query("status"), Category: c.Query("category"), Priority: c.Query("priority"), Query: c.Query("q"), UserID: userID, Page: page, PageSize: pageSize})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

func (h *SupportTicketHandler) GetAdmin(c *gin.Context) {
	id, ok := parseSupportTicketID(c)
	if !ok {
		response.BadRequest(c, "invalid support ticket id")
		return
	}
	result, err := h.service.GetAdmin(c.Request.Context(), id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

func (h *SupportTicketHandler) GetAdminAttachment(c *gin.Context) {
	ticketID, ok := parseSupportTicketID(c)
	if !ok {
		response.BadRequest(c, "invalid support ticket id")
		return
	}
	attachmentID, ok := parseSupportTicketAttachmentID(c)
	if !ok {
		response.BadRequest(c, "invalid support ticket attachment id")
		return
	}
	attachment, err := h.service.GetAdminAttachment(c.Request.Context(), ticketID, attachmentID)
	if response.ErrorFrom(c, err) {
		return
	}
	serveSupportTicketAttachment(c, attachment)
}

func serveSupportTicketAttachment(c *gin.Context, attachment *service.SupportTicketAttachmentFile) {
	c.Header("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": attachment.FileName}))
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Security-Policy", "sandbox")
	c.Data(http.StatusOK, attachment.ContentType, attachment.Content)
}

func (h *SupportTicketHandler) ReplyAdmin(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "Admin not authenticated")
		return
	}
	id, ok := parseSupportTicketID(c)
	if !ok {
		response.BadRequest(c, "invalid support ticket id")
		return
	}
	content, ok := readSupportTicketMessage(c)
	if !ok {
		response.BadRequest(c, "invalid support ticket message")
		return
	}
	result, err := h.service.ReplyAdmin(c.Request.Context(), subject.UserID, id, content)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

func (h *SupportTicketHandler) UpdateAdmin(c *gin.Context) {
	id, ok := parseSupportTicketID(c)
	if !ok {
		response.BadRequest(c, "invalid support ticket id")
		return
	}
	var body struct {
		Status   *string `json:"status"`
		Priority *string `json:"priority"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "invalid support ticket update")
		return
	}
	if err := h.service.UpdateAdmin(c.Request.Context(), id, service.SupportTicketAdminUpdate{Status: body.Status, Priority: body.Priority}); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	result, err := h.service.GetAdmin(c.Request.Context(), id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

func parseSupportTicketID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	return id, err == nil && id > 0
}
func parseSupportTicketAttachmentID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("attachmentId"), 10, 64)
	return id, err == nil && id > 0
}
func optionalTicketUserID(raw string) (int64, error) {
	if strings.TrimSpace(raw) == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid user id")
	}
	return id, nil
}
func readSupportTicketMessage(c *gin.Context) (string, bool) {
	var body struct {
		Content string `json:"content"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		return "", false
	}
	return body.Content, true
}
