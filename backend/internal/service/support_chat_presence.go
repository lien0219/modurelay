package service

import (
	"context"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/google/uuid"
)

type SupportChatPresenceAction string

const (
	SupportChatPresenceStart    SupportChatPresenceAction = "start"
	SupportChatPresenceRenew    SupportChatPresenceAction = "renew"
	SupportChatPresenceStop     SupportChatPresenceAction = "stop"
	SupportChatPresenceLeaseTTL                           = 90 * time.Second
)

var ErrSupportChatPresenceUnavailable = infraerrors.ServiceUnavailable("SUPPORT_CHAT_PRESENCE_UNAVAILABLE", "could not verify support availability")

type SupportChatPresenceStore interface {
	Online(ctx context.Context) (bool, error)
	Update(ctx context.Context, adminID int64, lease uuid.UUID, action SupportChatPresenceAction) (bool, error)
}

func (s *SupportChatService) IsSupportOnline(ctx context.Context) (bool, error) {
	if s.presence == nil {
		return false, ErrSupportChatPresenceUnavailable
	}
	online, err := s.presence.Online(ctx)
	if err != nil {
		return false, ErrSupportChatPresenceUnavailable.WithCause(err)
	}
	return online, nil
}

func (s *SupportChatService) UpdateSupportPresence(ctx context.Context, adminID int64, leaseID string, action SupportChatPresenceAction) (bool, error) {
	lease, err := uuid.Parse(leaseID)
	if err != nil || lease == uuid.Nil || adminID <= 0 {
		return false, ErrSupportChatInvalid
	}
	switch action {
	case SupportChatPresenceStart, SupportChatPresenceRenew, SupportChatPresenceStop:
	default:
		return false, ErrSupportChatInvalid
	}
	if s.presence == nil {
		return false, ErrSupportChatPresenceUnavailable
	}
	active, err := s.presence.Update(ctx, adminID, lease, action)
	if err != nil {
		return false, ErrSupportChatPresenceUnavailable.WithCause(err)
	}
	return active, nil
}
