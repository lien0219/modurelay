package service

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/google/uuid"
)

const (
	SupportChatWaiting            = "waiting"
	SupportChatActive             = "active"
	SupportChatClosed             = "closed"
	SupportChatVisitor            = "visitor"
	SupportChatAdmin              = "admin"
	SupportChatParticipantGuest   = "guest"
	SupportChatParticipantAccount = "account"
	SupportChatFilterOpen         = "open"
	SupportChatFilterUnassigned   = "unassigned"
	SupportChatFilterMine         = "mine"
	SupportChatClaim              = "claim"
	SupportChatRelease            = "release"
	SupportChatTransfer           = "transfer"
	SupportChatMaxText            = 2000
	SupportChatMessagePageSize    = 50
	SupportChatSessionDays        = 30
)

var (
	ErrSupportChatInvalid             = infraerrors.BadRequest("SUPPORT_CHAT_INVALID", "invalid chat request")
	ErrSupportChatSession             = infraerrors.Unauthorized("SUPPORT_CHAT_SESSION_REQUIRED", "a chat session is required")
	ErrSupportChatNotFound            = infraerrors.NotFound("SUPPORT_CHAT_NOT_FOUND", "conversation not found")
	ErrSupportChatClosed              = infraerrors.Conflict("SUPPORT_CHAT_CLOSED", "conversation is closed")
	ErrSupportChatVisitorExpired      = infraerrors.Conflict("SUPPORT_CHAT_VISITOR_EXPIRED", "visitor session has expired")
	ErrSupportChatAccountUnavailable  = infraerrors.Conflict("SUPPORT_CHAT_ACCOUNT_UNAVAILABLE", "the recipient account is unavailable")
	ErrSupportChatAssignmentConflict  = infraerrors.Conflict("SUPPORT_CHAT_ASSIGNMENT_CONFLICT", "the conversation is unclaimed or assigned to another administrator")
	ErrSupportChatAssigneeUnavailable = infraerrors.Conflict("SUPPORT_CHAT_ASSIGNEE_UNAVAILABLE", "the assignee is not an active administrator")
)

type SupportChatConversation struct {
	AccountUnavailable bool                 `json:"account_unavailable,omitempty"` // staff responses only
	ID                 int64                `json:"id"`
	Status             string               `json:"status"`
	UpdatedAt          time.Time            `json:"updated_at"`
	LatestMessage      string               `json:"latest_message,omitempty"`
	Unread             bool                 `json:"unread"`
	AdminReadThrough   int64                `json:"admin_read_through,omitempty"`
	ParticipantType    string               `json:"participant_type"`
	AccountUserID      *int64               `json:"account_user_id,omitempty"`
	Assignee           *SupportChatAssignee `json:"assignee,omitempty"`        // staff responses only
	VisitorExpired     bool                 `json:"visitor_expired,omitempty"` // staff responses only
}

type SupportChatAssignee struct {
	ID       int64  `json:"id"`
	Username string `json:"username,omitempty"`
}

type SupportChatAssignmentInput struct {
	Action  string `json:"action"`
	AdminID *int64 `json:"admin_id,omitempty"`
}

// SupportChatAuthor contains account identifiers for staff-only message attribution.
type SupportChatAuthor struct {
	ID       int64  `json:"id"`
	Username string `json:"username,omitempty"`
	Email    string `json:"email,omitempty"`
}

type SupportChatMessage struct {
	// AdminSender identifies the recorded author, not the current assignee. Staff responses only.
	AdminSender *SupportChatAuthor `json:"admin_sender,omitempty"`
	ID          int64              `json:"id"`
	Sender      string             `json:"sender"`
	Content     string             `json:"content"`
	CreatedAt   time.Time          `json:"created_at"`
}

type SupportChatDetail struct {
	LatestAdminReply *SupportChatMessage     `json:"latest_admin_reply,omitempty"` // staff responses only
	Conversation     SupportChatConversation `json:"conversation"`
	Messages         []SupportChatMessage    `json:"messages"`
	HasOlder         bool                    `json:"has_older"`
}

type SupportChatSendResult struct {
	Conversation SupportChatConversation `json:"conversation"`
	Message      SupportChatMessage      `json:"message"`
}

type SupportChatMessageInput struct {
	ClientID string `json:"client_id"`
	Content  string `json:"content"`
}

type SupportChatList struct {
	Items   []SupportChatConversation `json:"items"`
	HasMore bool                      `json:"has_more"`
}

type SupportChatRepository interface {
	GetVisitor(ctx context.Context, visitorHash []byte, after, before int64) (*SupportChatDetail, error)
	SendVisitor(ctx context.Context, visitorHash []byte, id int64, message SupportChatMessageInput) (*SupportChatSendResult, error)
	GetAccount(ctx context.Context, userID, after, before int64) (*SupportChatDetail, error)
	StartAccount(ctx context.Context, userID, previousID int64) (*SupportChatConversation, error)
	SendAccount(ctx context.Context, userID, id int64, message SupportChatMessageInput) (*SupportChatSendResult, error)
	ListAdmin(ctx context.Context, filter string, page int, adminID int64) (*SupportChatList, error)
	ListAssignees(ctx context.Context, adminID int64) ([]SupportChatAssignee, error)
	ChangeAssignment(ctx context.Context, id, adminID int64, input SupportChatAssignmentInput) (*SupportChatAssignee, error)
	CountAdminUnread(ctx context.Context) (int, error)
	GetAdmin(ctx context.Context, id, after, before int64) (*SupportChatDetail, error)
	SendAdmin(ctx context.Context, id, adminID int64, message SupportChatMessageInput) (*SupportChatSendResult, error)
	MarkAdminRead(ctx context.Context, id, through, adminID int64) error
	CloseAdmin(ctx context.Context, id, adminID int64) error
}

type SupportChatService struct {
	repo     SupportChatRepository
	presence SupportChatPresenceStore
}

func NewSupportChatService(repo SupportChatRepository, presence SupportChatPresenceStore) *SupportChatService {
	return &SupportChatService{repo: repo, presence: presence}
}

func (s *SupportChatService) GetVisitor(ctx context.Context, hash []byte, after, before int64) (*SupportChatDetail, error) {
	if len(hash) == 0 {
		return nil, nil
	}
	return s.repo.GetVisitor(ctx, hash, after, before)
}

func validSupportChatMessage(msg *SupportChatMessageInput) bool {
	msg.Content = strings.TrimSpace(msg.Content)
	id, err := uuid.Parse(msg.ClientID)
	if err != nil || id == uuid.Nil || msg.Content == "" || !utf8.ValidString(msg.Content) ||
		strings.ContainsRune(msg.Content, 0) || utf8.RuneCountInString(msg.Content) > SupportChatMaxText {
		return false
	}
	msg.ClientID = id.String()
	return true
}

func (s *SupportChatService) SendVisitor(ctx context.Context, hash []byte, id int64, message SupportChatMessageInput) (*SupportChatSendResult, error) {
	if len(hash) != 32 {
		return nil, ErrSupportChatSession
	}
	if id < 0 || !validSupportChatMessage(&message) {
		return nil, ErrSupportChatInvalid
	}
	return s.repo.SendVisitor(ctx, hash, id, message)
}

func (s *SupportChatService) GetAccount(ctx context.Context, userID, after, before int64) (*SupportChatDetail, error) {
	if userID <= 0 {
		return nil, ErrSupportChatSession
	}
	return s.repo.GetAccount(ctx, userID, after, before)
}

func (s *SupportChatService) StartAccount(ctx context.Context, userID, previousID int64) (*SupportChatConversation, error) {
	if userID <= 0 {
		return nil, ErrSupportChatSession
	}
	if previousID < 0 {
		return nil, ErrSupportChatInvalid
	}
	return s.repo.StartAccount(ctx, userID, previousID)
}

func (s *SupportChatService) SendAccount(ctx context.Context, userID, id int64, message SupportChatMessageInput) (*SupportChatSendResult, error) {
	if userID <= 0 {
		return nil, ErrSupportChatSession
	}
	if id <= 0 || !validSupportChatMessage(&message) {
		return nil, ErrSupportChatInvalid
	}
	return s.repo.SendAccount(ctx, userID, id, message)
}

func (s *SupportChatService) ListAdmin(ctx context.Context, filter string, page int, adminID int64) (*SupportChatList, error) {
	switch filter {
	case SupportChatFilterOpen, SupportChatFilterUnassigned, SupportChatFilterMine, SupportChatClosed:
	default:
		return nil, ErrSupportChatInvalid
	}
	if page < 1 || page > 1000 || adminID <= 0 {
		return nil, ErrSupportChatInvalid
	}
	return s.repo.ListAdmin(ctx, filter, page, adminID)
}

func (s *SupportChatService) ListAssignees(ctx context.Context, adminID int64) ([]SupportChatAssignee, error) {
	if adminID <= 0 {
		return nil, ErrSupportChatInvalid
	}
	return s.repo.ListAssignees(ctx, adminID)
}

func (s *SupportChatService) ChangeAssignment(ctx context.Context, id, adminID int64, input SupportChatAssignmentInput) (*SupportChatAssignee, error) {
	if id <= 0 || adminID <= 0 {
		return nil, ErrSupportChatInvalid
	}
	switch input.Action {
	case SupportChatClaim, SupportChatRelease:
		if input.AdminID != nil {
			return nil, ErrSupportChatInvalid
		}
	case SupportChatTransfer:
		if input.AdminID == nil || *input.AdminID <= 0 || *input.AdminID == adminID {
			return nil, ErrSupportChatInvalid
		}
	default:
		return nil, ErrSupportChatInvalid
	}
	return s.repo.ChangeAssignment(ctx, id, adminID, input)
}

func (s *SupportChatService) CountAdminUnread(ctx context.Context) (int, error) {
	return s.repo.CountAdminUnread(ctx)
}

func (s *SupportChatService) GetAdmin(ctx context.Context, id, after, before int64) (*SupportChatDetail, error) {
	return s.repo.GetAdmin(ctx, id, after, before)
}

func (s *SupportChatService) SendAdmin(ctx context.Context, id, adminID int64, message SupportChatMessageInput) (*SupportChatSendResult, error) {
	if id <= 0 || adminID <= 0 || !validSupportChatMessage(&message) {
		return nil, ErrSupportChatInvalid
	}
	return s.repo.SendAdmin(ctx, id, adminID, message)
}

func (s *SupportChatService) MarkAdminRead(ctx context.Context, id, through, adminID int64) error {
	if id <= 0 || through <= 0 || adminID <= 0 {
		return ErrSupportChatInvalid
	}
	return s.repo.MarkAdminRead(ctx, id, through, adminID)
}

func (s *SupportChatService) CloseAdmin(ctx context.Context, id, adminID int64) error {
	if id <= 0 || adminID <= 0 {
		return ErrSupportChatInvalid
	}
	return s.repo.CloseAdmin(ctx, id, adminID)
}
