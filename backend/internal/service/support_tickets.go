package service

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	SupportTicketStatusOpen          = "open"
	SupportTicketStatusPendingUser   = "pending_user"
	SupportTicketStatusPendingAdmin  = "pending_admin"
	SupportTicketStatusClosed        = "closed"
	SupportTicketSenderUser          = "user"
	SupportTicketSenderAdmin         = "admin"
	SupportTicketDefaultPageSize     = 20
	SupportTicketMaxPageSize         = 100
	SupportTicketMaxSubjectLength    = 120
	SupportTicketMaxContentLength    = 10000
	SupportTicketCategoryTechnical   = "technical"
	SupportTicketCategoryBilling     = "billing"
	SupportTicketCategoryAccount     = "account"
	SupportTicketCategoryPartnership = "partnership"
	SupportTicketCategoryOther       = "other"
)

var (
	ErrSupportTicketNotFound           = infraerrors.NotFound("SUPPORT_TICKET_NOT_FOUND", "support ticket not found")
	ErrSupportTicketAttachmentNotFound = infraerrors.NotFound("SUPPORT_TICKET_ATTACHMENT_NOT_FOUND", "support ticket attachment not found")
	ErrSupportTicketInvalid            = infraerrors.BadRequest("SUPPORT_TICKET_INVALID", "support ticket request is invalid")
	ErrSupportTicketClosed             = infraerrors.New(409, "SUPPORT_TICKET_CLOSED", "closed tickets cannot receive replies")
)

type SupportTicket struct {
	ID            int64      `json:"id"`
	UserID        int64      `json:"user_id"`
	UserEmail     string     `json:"email,omitempty"`
	UserName      string     `json:"name,omitempty"`
	Subject       string     `json:"subject"`
	Category      string     `json:"category"`
	Priority      string     `json:"priority"`
	Status        string     `json:"status"`
	LatestMessage string     `json:"latest_message,omitempty"`
	LastMessageAt *time.Time `json:"last_message_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	ClosedAt      *time.Time `json:"closed_at,omitempty"`
}
type SupportTicketMessage struct {
	ID           int64     `json:"id"`
	TicketID     int64     `json:"ticket_id"`
	SenderType   string    `json:"sender_type"`
	SenderUserID int64     `json:"sender_user_id"`
	SenderName   string    `json:"sender_name,omitempty"`
	Content      string    `json:"content"`
	CreatedAt    time.Time `json:"created_at"`
}
type SupportTicketAttachmentMetadata struct {
	ID          int64     `json:"id"`
	FileName    string    `json:"file_name"`
	ContentType string    `json:"content_type"`
	SizeBytes   int64     `json:"size_bytes"`
	CreatedAt   time.Time `json:"created_at"`
}
type SupportTicketAttachmentInput struct {
	FileName    string
	ContentType string
	Content     []byte
}
type SupportTicketAttachmentFile struct {
	SupportTicketAttachmentMetadata
	Content []byte
}
type SupportTicketDetail struct {
	SupportTicket
	Messages    []SupportTicketMessage            `json:"messages"`
	Attachments []SupportTicketAttachmentMetadata `json:"attachments"`
}
type SupportTicketPage struct {
	Items    []SupportTicket `json:"items"`
	Total    int64           `json:"total"`
	Page     int             `json:"page"`
	PageSize int             `json:"page_size"`
}
type SupportTicketFilter struct {
	Status, Category, Priority, Query string
	UserID                            int64
	Page, PageSize                    int
}
type SupportTicketCreateInput struct {
	Subject, Category, Priority, Content string
	Attachments                          []SupportTicketAttachmentInput
}
type SupportTicketAdminUpdate struct{ Status, Priority *string }

type SupportTicketRepository interface {
	Create(context.Context, *SupportTicket, *SupportTicketMessage, []SupportTicketAttachmentInput) (*SupportTicketDetail, error)
	ListUser(context.Context, int64, SupportTicketFilter) (*SupportTicketPage, error)
	GetUser(context.Context, int64, int64) (*SupportTicketDetail, error)
	GetUserAttachment(context.Context, int64, int64, int64) (*SupportTicketAttachmentFile, error)
	ReplyUser(context.Context, int64, int64, string) (*SupportTicketDetail, error)
	CloseUser(context.Context, int64, int64) error
	ListAdmin(context.Context, SupportTicketFilter) (*SupportTicketPage, error)
	GetAdmin(context.Context, int64) (*SupportTicketDetail, error)
	GetAdminAttachment(context.Context, int64, int64) (*SupportTicketAttachmentFile, error)
	ReplyAdmin(context.Context, int64, int64, string) (*SupportTicketDetail, error)
	UpdateAdmin(context.Context, int64, SupportTicketAdminUpdate) error
}

type SupportTicketService struct{ repo SupportTicketRepository }

func NewSupportTicketService(repo SupportTicketRepository) *SupportTicketService {
	return &SupportTicketService{repo: repo}
}
func (s *SupportTicketService) ListUser(ctx context.Context, userID int64, filter SupportTicketFilter) (*SupportTicketPage, error) {
	if userID <= 0 {
		return nil, ErrSupportTicketInvalid
	}
	filter = normalizeSupportTicketFilter(filter)
	if filter.Status != "" && !validSupportTicketStatus(filter.Status) {
		return nil, ErrSupportTicketInvalid
	}
	return s.repo.ListUser(ctx, userID, filter)
}
func (s *SupportTicketService) CreateUser(ctx context.Context, userID int64, input SupportTicketCreateInput) (*SupportTicketDetail, error) {
	input.Subject = strings.TrimSpace(input.Subject)
	input.Category = strings.TrimSpace(input.Category)
	input.Priority = normalizeTicketPriority(input.Priority)
	input.Content = strings.TrimSpace(input.Content)
	if userID <= 0 || utf8.RuneCountInString(input.Subject) == 0 || utf8.RuneCountInString(input.Subject) > SupportTicketMaxSubjectLength || !validSupportTicketCategory(input.Category) || !validTicketPriority(input.Priority) || !validTicketContent(input.Content) || len(input.Attachments) > SupportTicketMaxAttachments {
		return nil, ErrSupportTicketInvalid
	}
	attachments := make([]SupportTicketAttachmentInput, 0, len(input.Attachments))
	for _, attachment := range input.Attachments {
		validated, err := ValidateSupportTicketAttachment(attachment.FileName, attachment.ContentType, attachment.Content)
		if err != nil {
			return nil, err
		}
		attachments = append(attachments, validated)
	}
	ticket := &SupportTicket{UserID: userID, Subject: input.Subject, Category: input.Category, Priority: input.Priority, Status: SupportTicketStatusOpen}
	message := &SupportTicketMessage{SenderType: SupportTicketSenderUser, SenderUserID: userID, Content: input.Content}
	return s.repo.Create(ctx, ticket, message, attachments)
}
func (s *SupportTicketService) GetUser(ctx context.Context, userID, ticketID int64) (*SupportTicketDetail, error) {
	if userID <= 0 || ticketID <= 0 {
		return nil, ErrSupportTicketInvalid
	}
	return s.repo.GetUser(ctx, userID, ticketID)
}
func (s *SupportTicketService) GetUserAttachment(ctx context.Context, userID, ticketID, attachmentID int64) (*SupportTicketAttachmentFile, error) {
	if userID <= 0 || ticketID <= 0 || attachmentID <= 0 {
		return nil, ErrSupportTicketInvalid
	}
	return s.repo.GetUserAttachment(ctx, userID, ticketID, attachmentID)
}
func (s *SupportTicketService) ReplyUser(ctx context.Context, userID, ticketID int64, content string) (*SupportTicketDetail, error) {
	content = strings.TrimSpace(content)
	if userID <= 0 || ticketID <= 0 || !validTicketContent(content) {
		return nil, ErrSupportTicketInvalid
	}
	return s.repo.ReplyUser(ctx, userID, ticketID, content)
}
func (s *SupportTicketService) CloseUser(ctx context.Context, userID, ticketID int64) (*SupportTicketDetail, error) {
	if userID <= 0 || ticketID <= 0 {
		return nil, ErrSupportTicketInvalid
	}
	if err := s.repo.CloseUser(ctx, userID, ticketID); err != nil {
		return nil, err
	}
	return s.repo.GetUser(ctx, userID, ticketID)
}
func (s *SupportTicketService) ListAdmin(ctx context.Context, filter SupportTicketFilter) (*SupportTicketPage, error) {
	filter = normalizeSupportTicketFilter(filter)
	if (filter.Status != "" && !validSupportTicketStatus(filter.Status)) || (filter.Priority != "" && !validTicketPriority(filter.Priority)) || (filter.Category != "" && !validSupportTicketCategory(filter.Category)) || filter.UserID < 0 {
		return nil, ErrSupportTicketInvalid
	}
	return s.repo.ListAdmin(ctx, filter)
}
func (s *SupportTicketService) GetAdmin(ctx context.Context, ticketID int64) (*SupportTicketDetail, error) {
	if ticketID <= 0 {
		return nil, ErrSupportTicketInvalid
	}
	return s.repo.GetAdmin(ctx, ticketID)
}
func (s *SupportTicketService) GetAdminAttachment(ctx context.Context, ticketID, attachmentID int64) (*SupportTicketAttachmentFile, error) {
	if ticketID <= 0 || attachmentID <= 0 {
		return nil, ErrSupportTicketInvalid
	}
	return s.repo.GetAdminAttachment(ctx, ticketID, attachmentID)
}
func (s *SupportTicketService) ReplyAdmin(ctx context.Context, adminID, ticketID int64, content string) (*SupportTicketDetail, error) {
	content = strings.TrimSpace(content)
	if adminID <= 0 || ticketID <= 0 || !validTicketContent(content) {
		return nil, ErrSupportTicketInvalid
	}
	return s.repo.ReplyAdmin(ctx, adminID, ticketID, content)
}
func (s *SupportTicketService) UpdateAdmin(ctx context.Context, ticketID int64, input SupportTicketAdminUpdate) error {
	if ticketID <= 0 || (input.Status == nil && input.Priority == nil) {
		return ErrSupportTicketInvalid
	}
	if input.Status != nil {
		value := strings.TrimSpace(*input.Status)
		if !validSupportTicketStatus(value) {
			return ErrSupportTicketInvalid
		}
		input.Status = &value
	}
	if input.Priority != nil {
		value := normalizeTicketPriority(*input.Priority)
		if !validTicketPriority(value) {
			return ErrSupportTicketInvalid
		}
		input.Priority = &value
	}
	return s.repo.UpdateAdmin(ctx, ticketID, input)
}
func normalizeSupportTicketFilter(filter SupportTicketFilter) SupportTicketFilter {
	filter.Query = strings.TrimSpace(filter.Query)
	filter.Status = strings.TrimSpace(filter.Status)
	filter.Category = strings.TrimSpace(filter.Category)
	filter.Priority = strings.ToLower(strings.TrimSpace(filter.Priority))
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.Page > 1000000 {
		filter.Page = 1000000
	}
	if filter.PageSize < 1 {
		filter.PageSize = SupportTicketDefaultPageSize
	}
	if filter.PageSize > SupportTicketMaxPageSize {
		filter.PageSize = SupportTicketMaxPageSize
	}
	return filter
}
func normalizeTicketPriority(priority string) string {
	priority = strings.ToLower(strings.TrimSpace(priority))
	if priority == "" {
		return "normal"
	}
	return priority
}
func validSupportTicketStatus(status string) bool {
	switch status {
	case SupportTicketStatusOpen, SupportTicketStatusPendingUser, SupportTicketStatusPendingAdmin, SupportTicketStatusClosed:
		return true
	default:
		return false
	}
}
func validTicketPriority(priority string) bool {
	switch priority {
	case "low", "normal", "high":
		return true
	default:
		return false
	}
}
func validSupportTicketCategory(category string) bool {
	switch category {
	case SupportTicketCategoryTechnical, SupportTicketCategoryBilling, SupportTicketCategoryAccount, SupportTicketCategoryPartnership, SupportTicketCategoryOther:
		return true
	default:
		return false
	}
}
func validTicketContent(content string) bool {
	length := utf8.RuneCountInString(content)
	return length > 0 && length <= SupportTicketMaxContentLength
}
