package handler

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type supportTicketListCapture struct {
	service.SupportTicketRepository
	userID int64
	filter service.SupportTicketFilter
}

func (r *supportTicketListCapture) ListUser(_ context.Context, userID int64, filter service.SupportTicketFilter) (*service.SupportTicketPage, error) {
	r.userID, r.filter = userID, filter
	return &service.SupportTicketPage{Items: []service.SupportTicket{}, Total: 0, Page: filter.Page, PageSize: filter.PageSize}, nil
}

type supportTicketCreateCapture struct {
	service.SupportTicketRepository
	created     *service.SupportTicket
	message     *service.SupportTicketMessage
	attachments []service.SupportTicketAttachmentInput
}

func (r *supportTicketCreateCapture) Create(_ context.Context, ticket *service.SupportTicket, message *service.SupportTicketMessage, attachments []service.SupportTicketAttachmentInput) (*service.SupportTicketDetail, error) {
	r.created, r.message, r.attachments = ticket, message, attachments
	metadata := make([]service.SupportTicketAttachmentMetadata, 0, len(attachments))
	for i, attachment := range attachments {
		metadata = append(metadata, service.SupportTicketAttachmentMetadata{ID: int64(i + 1), FileName: attachment.FileName, ContentType: attachment.ContentType, SizeBytes: int64(len(attachment.Content))})
	}
	return &service.SupportTicketDetail{SupportTicket: *ticket, Messages: []service.SupportTicketMessage{*message}, Attachments: metadata}, nil
}

func TestSupportTicketCreateUserAcceptsMultipartImage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var pngBytes bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.White)
	require.NoError(t, png.Encode(&pngBytes, img))

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	require.NoError(t, writer.WriteField("subject", "Upload issue"))
	require.NoError(t, writer.WriteField("category", "technical"))
	require.NoError(t, writer.WriteField("priority", "normal"))
	require.NoError(t, writer.WriteField("content", "Screenshot attached"))
	part, err := writer.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": []string{`form-data; name="attachments"; filename="screen.png"`},
		"Content-Type":        []string{"image/png"},
	})
	require.NoError(t, err)
	_, err = part.Write(pngBytes.Bytes())
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	repo := &supportTicketCreateCapture{}
	h := NewSupportTicketHandler(service.NewSupportTicketService(repo))
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/tickets", &body)
	ctx.Request.Header.Set("Content-Type", writer.FormDataContentType())
	ctx.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 42})
	h.CreateUser(ctx)

	require.Equal(t, http.StatusCreated, recorder.Code, recorder.Body.String())
	require.NotNil(t, repo.created)
	require.Equal(t, "Upload issue", repo.created.Subject)
	require.Equal(t, "Screenshot attached", repo.message.Content)
	require.Len(t, repo.attachments, 1)
	require.Equal(t, "image/png", repo.attachments[0].ContentType)
	require.Equal(t, pngBytes.Bytes(), repo.attachments[0].Content)
}

func TestSupportTicketCreateUserKeepsJSONRequestCompatibility(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &supportTicketCreateCapture{}
	h := NewSupportTicketHandler(service.NewSupportTicketService(repo))
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/tickets", bytes.NewBufferString(`{"subject":"Login issue","category":"account","priority":"normal","content":"Cannot sign in"}`))
	ctx.Request.Header.Set("Content-Type", "application/json")
	ctx.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 42})
	h.CreateUser(ctx)

	require.Equal(t, http.StatusCreated, recorder.Code, recorder.Body.String())
	require.Equal(t, "Login issue", repo.created.Subject)
	require.Equal(t, "Cannot sign in", repo.message.Content)
	require.Empty(t, repo.attachments)
}

func TestSupportTicketListUserUsesAuthenticatedOwnerAndBoundedQuery(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &supportTicketListCapture{}
	h := NewSupportTicketHandler(service.NewSupportTicketService(repo))
	req := httptest.NewRequest(http.MethodGet, "/tickets?page=2&page_size=1000&q=login&status=open", nil)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = req
	ctx.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 42})
	h.ListUser(ctx)
	require.Equal(t, http.StatusOK, ctx.Writer.Status())
	require.Equal(t, int64(42), repo.userID)
	require.Equal(t, "login", repo.filter.Query)
	require.Equal(t, "open", repo.filter.Status)
	require.Equal(t, service.SupportTicketMaxPageSize, repo.filter.PageSize)
	require.Equal(t, 2, repo.filter.Page)
}

func TestSupportTicketListUserRejectsMissingIdentity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &supportTicketListCapture{}
	h := NewSupportTicketHandler(service.NewSupportTicketService(repo))
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodGet, "/tickets", nil)
	h.ListUser(ctx)
	require.Equal(t, http.StatusUnauthorized, ctx.Writer.Status())
	require.Zero(t, repo.userID)
}
