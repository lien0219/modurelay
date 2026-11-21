package service

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/stretchr/testify/require"
)

type supportTicketRepoStub struct {
	created     *SupportTicket
	message     *SupportTicketMessage
	attachments []SupportTicketAttachmentInput
}

func (r *supportTicketRepoStub) Create(_ context.Context, ticket *SupportTicket, message *SupportTicketMessage, attachments []SupportTicketAttachmentInput) (*SupportTicketDetail, error) {
	r.created = ticket
	r.message = message
	r.attachments = attachments
	return &SupportTicketDetail{SupportTicket: *ticket, Messages: []SupportTicketMessage{*message}}, nil
}
func (*supportTicketRepoStub) ListUser(context.Context, int64, SupportTicketFilter) (*SupportTicketPage, error) {
	return nil, nil
}
func (*supportTicketRepoStub) GetUser(context.Context, int64, int64) (*SupportTicketDetail, error) {
	return nil, nil
}
func (*supportTicketRepoStub) GetUserAttachment(context.Context, int64, int64, int64) (*SupportTicketAttachmentFile, error) {
	return nil, nil
}
func (*supportTicketRepoStub) ReplyUser(context.Context, int64, int64, string) (*SupportTicketDetail, error) {
	return nil, nil
}
func (*supportTicketRepoStub) CloseUser(context.Context, int64, int64) error { return nil }
func (*supportTicketRepoStub) ListAdmin(context.Context, SupportTicketFilter) (*SupportTicketPage, error) {
	return nil, nil
}
func (*supportTicketRepoStub) GetAdmin(context.Context, int64) (*SupportTicketDetail, error) {
	return nil, nil
}
func (*supportTicketRepoStub) GetAdminAttachment(context.Context, int64, int64) (*SupportTicketAttachmentFile, error) {
	return nil, nil
}
func (*supportTicketRepoStub) ReplyAdmin(context.Context, int64, int64, string) (*SupportTicketDetail, error) {
	return nil, nil
}
func (*supportTicketRepoStub) UpdateAdmin(context.Context, int64, SupportTicketAdminUpdate) error {
	return nil
}

func TestCreateUserSupportTicketTrimsFieldsAndCreatesInitialMessage(t *testing.T) {
	repo := &supportTicketRepoStub{}
	svc := NewSupportTicketService(repo)
	got, err := svc.CreateUser(context.Background(), 42, SupportTicketCreateInput{
		Subject: "  Sign-in issue  ", Category: "  account  ", Priority: " normal ", Content: "  I cannot sign in.  ",
	})
	require.NoError(t, err)
	require.NotNil(t, got)
	require.Equal(t, int64(42), repo.created.UserID)
	require.Equal(t, "Sign-in issue", repo.created.Subject)
	require.Equal(t, "account", repo.created.Category)
	require.Equal(t, SupportTicketStatusOpen, repo.created.Status)
	require.Equal(t, "I cannot sign in.", repo.message.Content)
	require.Equal(t, SupportTicketSenderUser, repo.message.SenderType)
}

func TestCreateUserSupportTicketStoresValidatedAttachmentsInRepositoryInput(t *testing.T) {
	repo := &supportTicketRepoStub{}
	svc := NewSupportTicketService(repo)
	content := supportTicketTestPNG(t)
	_, err := svc.CreateUser(context.Background(), 42, SupportTicketCreateInput{
		Subject: "Image issue", Category: "technical", Priority: "normal", Content: "See screenshot",
		Attachments: []SupportTicketAttachmentInput{{FileName: `C:\\tmp\\screen.png`, ContentType: "image/png", Content: content}},
	})
	require.NoError(t, err)
	require.Len(t, repo.attachments, 1)
	require.Equal(t, "screen.png", repo.attachments[0].FileName)
	require.Equal(t, "image/png", repo.attachments[0].ContentType)
	require.Equal(t, content, repo.attachments[0].Content)
}

func TestCreateUserSupportTicketRejectsInvalidAttachmentBeforePersistence(t *testing.T) {
	content := supportTicketTestPNG(t)
	tests := []struct {
		name        string
		attachments []SupportTicketAttachmentInput
	}{
		{name: "mime mismatch", attachments: []SupportTicketAttachmentInput{{FileName: "screen.png", ContentType: "image/jpeg", Content: content}}},
		{name: "not decodable", attachments: []SupportTicketAttachmentInput{{FileName: "screen.png", ContentType: "image/png", Content: []byte("\\x89PNG\\r\\n\\x1a\\nnot-an-image")}}},
		{name: "too large", attachments: []SupportTicketAttachmentInput{{FileName: "screen.png", ContentType: "image/png", Content: bytes.Repeat([]byte("x"), SupportTicketAttachmentMaxBytes+1)}}},
		{name: "too many", attachments: []SupportTicketAttachmentInput{{FileName: "a.png", ContentType: "image/png", Content: content}, {FileName: "b.png", ContentType: "image/png", Content: content}, {FileName: "c.png", ContentType: "image/png", Content: content}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &supportTicketRepoStub{}
			_, err := NewSupportTicketService(repo).CreateUser(context.Background(), 42, SupportTicketCreateInput{
				Subject: "Image issue", Category: "technical", Priority: "normal", Content: "See screenshot", Attachments: tc.attachments,
			})
			require.ErrorIs(t, err, ErrSupportTicketInvalid)
			require.Nil(t, repo.created)
		})
	}
}

func TestValidateSupportTicketAttachmentAcceptsImageFormats(t *testing.T) {
	content := supportTicketTestPNG(t)
	validated, err := ValidateSupportTicketAttachment("screen.png", "image/png", content)
	require.NoError(t, err)
	require.Equal(t, "image/png", validated.ContentType)
}

func supportTicketTestPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.White)
	require.NoError(t, png.Encode(&buf, img))
	return buf.Bytes()
}

func TestCreateUserSupportTicketRejectsInvalidPayloadBeforePersistence(t *testing.T) {
	repo := &supportTicketRepoStub{}
	svc := NewSupportTicketService(repo)
	_, err := svc.CreateUser(context.Background(), 42, SupportTicketCreateInput{Subject: "", Category: "account", Priority: "urgent", Content: "help"})
	require.ErrorIs(t, err, ErrSupportTicketInvalid)
	require.Nil(t, repo.created)
}

func TestCreateUserSupportTicketRejectsUnsupportedCategory(t *testing.T) {
	repo := &supportTicketRepoStub{}
	svc := NewSupportTicketService(repo)
	_, err := svc.CreateUser(context.Background(), 42, SupportTicketCreateInput{Subject: "Help", Category: "sales", Priority: "normal", Content: "Please help"})
	require.ErrorIs(t, err, ErrSupportTicketInvalid)
	require.Nil(t, repo.created)
}

func TestCreateUserSupportTicketAcceptsPartnershipCategory(t *testing.T) {
	repo := &supportTicketRepoStub{}
	svc := NewSupportTicketService(repo)
	got, err := svc.CreateUser(context.Background(), 42, SupportTicketCreateInput{Subject: "Partner integration", Category: "partnership", Priority: "normal", Content: "Let's discuss an integration"})
	require.NoError(t, err)
	require.NotNil(t, got)
	require.Equal(t, "partnership", repo.created.Category)
}

func TestNormalizeSupportTicketFilterClampsPagination(t *testing.T) {
	filter := normalizeSupportTicketFilter(SupportTicketFilter{Page: -1, PageSize: 10000, Query: "  login  "})
	require.Equal(t, 1, filter.Page)
	require.Equal(t, SupportTicketMaxPageSize, filter.PageSize)
	require.Equal(t, "login", filter.Query)
}
