package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestSupportChatPresenceLeases(t *testing.T) {
	server := miniredis.RunT(t)
	now := time.Unix(1_800_000_000, 0)
	server.SetTime(now)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	staff := NewSupportChatPresenceStore(client)
	visitor := NewSupportChatPresenceStore(client)
	ctx := context.Background()
	lease := uuid.New()

	assertOnline := func(want bool) {
		t.Helper()
		got, err := visitor.Online(ctx)
		require.NoError(t, err)
		require.Equal(t, want, got)
	}
	update := func(actor int64, id uuid.UUID, action service.SupportChatPresenceAction, want bool) {
		t.Helper()
		got, err := staff.Update(ctx, actor, id, action)
		require.NoError(t, err)
		require.Equal(t, want, got)
	}

	assertOnline(false)
	update(1, lease, service.SupportChatPresenceRenew, false)
	update(1, lease, service.SupportChatPresenceStart, true)
	update(2, lease, service.SupportChatPresenceStart, true) // Each lease belongs to the authenticated operator.
	update(1, lease, service.SupportChatPresenceStop, false)
	assertOnline(true)
	// Neither a late heartbeat nor an in-flight start can undo a pause.
	update(1, lease, service.SupportChatPresenceRenew, false)
	update(1, lease, service.SupportChatPresenceStart, false)

	server.SetTime(now.Add(45 * time.Second))
	update(2, lease, service.SupportChatPresenceRenew, true)
	server.SetTime(now.Add(75 * time.Second))
	assertOnline(true)
	server.SetTime(now.Add(45*time.Second + service.SupportChatPresenceLeaseTTL))
	assertOnline(false)
	update(2, lease, service.SupportChatPresenceRenew, false)
	update(2, uuid.New(), service.SupportChatPresenceStart, true)
	assertOnline(true)
}
