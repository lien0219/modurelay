package repository

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestSupportChatPostgres(t *testing.T) {
	raw := os.Getenv("MODURELAY_SUPPORT_CHAT_TEST_DSN")
	if raw == "" {
		t.Skip("set MODURELAY_SUPPORT_CHAT_TEST_DSN to a dedicated loopback modurelay_chat_test database")
	}
	conn, err := url.Parse(raw)
	require.NoError(t, err)
	require.Contains(t, []string{"postgres", "postgresql"}, conn.Scheme)
	require.Contains(t, []string{"127.0.0.1", "::1", "localhost"}, conn.Hostname())
	require.NotEmpty(t, conn.Port())
	require.Equal(t, "/modurelay_chat_test", conn.Path)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	bootstrap, err := sql.Open("postgres", conn.String())
	require.NoError(t, err)
	defer func() { _ = bootstrap.Close() }()
	namespace := fmt.Sprintf("modurelay_chat_case_%d", time.Now().UnixNano())
	schema := pq.QuoteIdentifier(namespace)
	_, err = bootstrap.ExecContext(ctx, "CREATE SCHEMA "+schema)
	require.NoError(t, err)
	defer func() {
		_, dropErr := bootstrap.Exec("DROP SCHEMA " + schema + " CASCADE")
		require.NoError(t, dropErr)
	}()
	params := conn.Query()
	params.Set("search_path", namespace)
	conn.RawQuery = params.Encode()
	db, err := sql.Open("postgres", conn.String())
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	_, err = db.ExecContext(ctx, `CREATE TABLE users (
		id BIGINT PRIMARY KEY, role TEXT NOT NULL DEFAULT 'user', status TEXT NOT NULL DEFAULT 'active',
		username TEXT NOT NULL DEFAULT '', email TEXT NOT NULL DEFAULT '', deleted_at TIMESTAMPTZ
	);
	INSERT INTO users (id) VALUES (42), (43);
	INSERT INTO users (id, role, status, username, deleted_at) VALUES
		(1, 'admin', 'active', 'Ari', NULL), (2, 'admin', 'active', 'Morgan', NULL),
		(3, 'admin', 'disabled', 'Disabled', NULL), (4, 'admin', 'active', 'Deleted', NOW())`)
	require.NoError(t, err)
	migration, err := migrations.FS.ReadFile("306_support_chat.sql")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, string(migration))
	require.NoError(t, err)
	// Seed an existing closed guest transcript before the change is applied.
	legacyHash := bytes.Repeat([]byte{4}, 32)
	var legacyID int64
	err = db.QueryRowContext(ctx, `INSERT INTO support_chat_conversations (visitor_hash, status, visitor_expires_at)
		VALUES ($1, 'closed', NOW() + INTERVAL '1 day') RETURNING id`, legacyHash).Scan(&legacyID)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO support_chat_messages (conversation_id, sender, client_id, content)
		VALUES ($1, 'visitor', $2, 'Guest transcript before upgrade')`, legacyID, uuid.NewString())
	require.NoError(t, err)
	accountMigration, err := migrations.FS.ReadFile("307_support_chat_account.sql")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, string(accountMigration))
	require.NoError(t, err)
	assignmentMigration, err := migrations.FS.ReadFile("308_support_chat_assignment.sql")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, string(assignmentMigration))
	require.NoError(t, err)
	snapshotMigration, err := migrations.FS.ReadFile("309_support_chat_author_snapshots.sql")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, string(snapshotMigration))
	require.NoError(t, err)
	repo := NewSupportChatRepository(db)
	chat := service.NewSupportChatService(repo, nil)
	sendVisitor := func(ctx context.Context, hash []byte, id int64, msg service.SupportChatMessageInput) error {
		_, err := chat.SendVisitor(ctx, hash, id, msg)
		return err
	}
	sendAccount := func(ctx context.Context, userID, id int64, msg service.SupportChatMessageInput) error {
		_, err := chat.SendAccount(ctx, userID, id, msg)
		return err
	}
	sendAdmin := func(ctx context.Context, id, adminID int64, msg service.SupportChatMessageInput) error {
		_, err := chat.SendAdmin(ctx, id, adminID, msg)
		return err
	}
	claim := func(id, adminID int64) (*service.SupportChatAssignee, error) {
		return chat.ChangeAssignment(ctx, id, adminID, service.SupportChatAssignmentInput{Action: "claim"})
	}
	claimForStaff := func(t *testing.T, id int64) {
		t.Helper()
		_, err := claim(id, 1)
		require.NoError(t, err)
	}
	legacy, err := chat.GetVisitor(ctx, legacyHash, 0, 0)
	require.NoError(t, err)
	require.Equal(t, legacyID, legacy.Conversation.ID)
	require.Equal(t, "guest", legacy.Conversation.ParticipantType)
	require.Len(t, legacy.Messages, 1)
	require.Equal(t, "Guest transcript before upgrade", legacy.Messages[0].Content)
	unowned, err := chat.GetAccount(ctx, 42, 0, 0)
	require.NoError(t, err)
	require.Nil(t, unowned)
	browser := bytes.Repeat([]byte{1}, 32)
	other := bytes.Repeat([]byte{2}, 32)
	assertUnread := func(want int) {
		t.Helper()
		got, err := chat.CountAdminUnread(ctx)
		require.NoError(t, err)
		require.Equal(t, want, got)
	}
	assertUnread(0)
	entry := service.SupportChatMessageInput{ClientID: uuid.NewString(), Content: "first visitor message"}
	var wg sync.WaitGroup
	errors := make(chan error, 2)
	for range 2 {
		wg.Go(func() { errors <- sendVisitor(ctx, browser, 0, entry) })
	}
	wg.Wait()
	close(errors)
	for err := range errors {
		require.NoError(t, err)
	}

	state, err := chat.GetVisitor(ctx, browser, 0, 0)
	require.NoError(t, err)
	require.Len(t, state.Messages, 1)
	require.Equal(t, service.SupportChatWaiting, state.Conversation.Status)
	conv, first := state.Conversation.ID, state.Messages[0].ID
	require.ErrorIs(t, sendAdmin(ctx, conv, 1, service.SupportChatMessageInput{
		ClientID: uuid.NewString(), Content: "This unclaimed conversation must not receive a reply",
	}), service.ErrSupportChatAssignmentConflict)
	require.ErrorIs(t, chat.CloseAdmin(ctx, conv, 1), service.ErrSupportChatAssignmentConflict)
	require.NoError(t, chat.MarkAdminRead(ctx, conv, first, 1))
	assertUnread(1)
	absent, err := chat.GetVisitor(ctx, other, 0, 0)
	require.NoError(t, err)
	require.Nil(t, absent)
	require.ErrorIs(t, sendVisitor(ctx, other, conv, entry), service.ErrSupportChatSession)
	list, err := chat.ListAdmin(ctx, "open", 1, 1)
	require.NoError(t, err)
	require.Len(t, list.Items, 1)
	require.Nil(t, list.Items[0].Assignee)
	require.True(t, list.Items[0].Unread)
	assertUnread(1)
	claimForStaff(t, conv)

	followup := service.SupportChatMessageInput{ClientID: uuid.NewString(), Content: "second visitor message"}
	require.NoError(t, sendVisitor(ctx, browser, conv, followup))
	assertUnread(2) // Two messages from one conversation, not one unread conversation.
	require.NoError(t, chat.MarkAdminRead(ctx, conv, first, 1))
	assertUnread(1)
	observed, err := chat.GetAdmin(ctx, conv, first, 0)
	require.NoError(t, err)
	require.True(t, observed.Conversation.Unread, "marking the old message must not clear a new one")
	require.Len(t, observed.Messages, 1)
	require.Equal(t, followup.Content, observed.Messages[0].Content)
	require.NoError(t, chat.MarkAdminRead(ctx, conv, observed.Messages[0].ID, 1))
	require.NoError(t, sendAdmin(ctx, conv, 1, service.SupportChatMessageInput{ClientID: uuid.NewString(), Content: "operator reply"}))
	state, err = chat.GetVisitor(ctx, browser, observed.Messages[0].ID, 0)
	require.NoError(t, err)
	require.Equal(t, service.SupportChatActive, state.Conversation.Status)
	require.Nil(t, state.Conversation.Assignee, "staff assignments are not exposed to guests")
	require.Len(t, state.Messages, 1)
	require.Equal(t, "operator reply", state.Messages[0].Content)
	assertUnread(0) // Admin replies do not count.
	require.NoError(t, chat.CloseAdmin(ctx, conv, 1))
	require.ErrorIs(t, sendVisitor(ctx, browser, conv, service.SupportChatMessageInput{ClientID: uuid.NewString(), Content: "late message"}), service.ErrSupportChatClosed)
	require.NoError(t, sendVisitor(ctx, browser, conv, entry), "allow an idempotent retry after closure")
	state, err = chat.GetVisitor(ctx, browser, 0, 0)
	require.NoError(t, err)
	require.Equal(t, service.SupportChatClosed, state.Conversation.Status)
	require.Len(t, state.Messages, 3)

	for i := 1; i <= 101; i++ {
		// More than one inbox page, with unread messages in every conversation.
		hash := bytes.Repeat([]byte{byte(10 + i%28)}, 32)
		require.NoError(t, sendVisitor(ctx, hash, 0, service.SupportChatMessageInput{ClientID: uuid.NewString(), Content: "unread"}))
		if i == 99 {
			assertUnread(99)
		}
	}
	assertUnread(100) // Only distinguish 99 from 99+.
	remaining := 101
	for _, k := range []byte{10, 11} {
		item, err := chat.GetVisitor(ctx, bytes.Repeat([]byte{k}, 32), 0, 0)
		require.NoError(t, err)
		claimForStaff(t, item.Conversation.ID)
		require.NoError(t, chat.CloseAdmin(ctx, item.Conversation.ID, 1))
		remaining -= len(item.Messages)
		assertUnread(remaining)
	}

	t.Run("replies stay with the selected guest", func(t *testing.T) {
		guestA := other
		guestB := bytes.Repeat([]byte{3}, 32)
		addGuest := func(key []byte, text string) int64 {
			t.Helper()
			require.NoError(t, sendVisitor(ctx, key, 0, service.SupportChatMessageInput{ClientID: uuid.NewString(), Content: text}))
			detail, err := chat.GetVisitor(ctx, key, 0, 0)
			require.NoError(t, err)
			return detail.Conversation.ID
		}
		a := addGuest(guestA, "Question from A")
		b := addGuest(guestB, "Question from B")
		require.NotEqual(t, a, b)
		require.ErrorIs(t, sendVisitor(ctx, guestA, b, service.SupportChatMessageInput{ClientID: uuid.NewString(), Content: "Wrong conversation"}), service.ErrSupportChatSession)
		clientID := uuid.NewString()
		claimForStaff(t, a)
		claimForStaff(t, b)
		require.NoError(t, sendAdmin(ctx, b, 1, service.SupportChatMessageInput{ClientID: clientID, Content: "Reply to B"}))
		require.NoError(t, sendAdmin(ctx, a, 1, service.SupportChatMessageInput{ClientID: clientID, Content: "Reply to A"}))
		assertGuest := func(key []byte, id int64, first, reply string) {
			t.Helper()
			detail, err := chat.GetVisitor(ctx, key, 0, 0)
			require.NoError(t, err)
			require.Equal(t, id, detail.Conversation.ID)
			require.Len(t, detail.Messages, 2)
			require.Equal(t, first, detail.Messages[0].Content)
			require.Equal(t, reply, detail.Messages[1].Content)
		}
		assertGuest(guestA, a, "Question from A", "Reply to A")
		assertGuest(guestB, b, "Question from B", "Reply to B")
	})

	t.Run("account threads stay separate from cookies and other accounts", func(t *testing.T) {
		var opens [2]*service.SupportChatConversation
		var errs [2]error
		var wg sync.WaitGroup
		for i := range opens {
			wg.Go(func() { opens[i], errs[i] = chat.StartAccount(ctx, 42, 0) })
		}
		wg.Wait()
		require.NoError(t, errs[0])
		require.NoError(t, errs[1])
		a := opens[0]
		require.Equal(t, a.ID, opens[1].ID)
		require.Equal(t, "account", a.ParticipantType)
		require.EqualValues(t, 42, *a.AccountUserID)
		b, err := chat.StartAccount(ctx, 43, 0)
		require.NoError(t, err)
		require.NotEqual(t, a.ID, b.ID)
		msg := service.SupportChatMessageInput{ClientID: uuid.NewString(), Content: "Account A only"}
		require.ErrorIs(t, sendAccount(ctx, 43, a.ID, msg), service.ErrSupportChatNotFound)
		require.ErrorIs(t, sendVisitor(ctx, browser, a.ID, msg), service.ErrSupportChatSession)
		require.NoError(t, sendAccount(ctx, 42, a.ID, msg))
		require.NoError(t, sendAccount(ctx, 42, a.ID, msg))
		claimForStaff(t, a.ID)
		require.NoError(t, sendAdmin(ctx, a.ID, 1, service.SupportChatMessageInput{ClientID: uuid.NewString(), Content: "Reply only to A"}))
		own, err := chat.GetAccount(ctx, 42, 0, 0)
		require.NoError(t, err)
		require.Len(t, own.Messages, 2)
		require.Nil(t, own.Conversation.Assignee, "staff assignments are not exposed to signed-in customers")
		require.Equal(t, "Reply only to A", own.Messages[1].Content)
		otherAccount, err := chat.GetAccount(ctx, 43, 0, 0)
		require.NoError(t, err)
		require.Empty(t, otherAccount.Messages)
		guest, err := chat.GetVisitor(ctx, browser, 0, 0)
		require.NoError(t, err)
		require.Equal(t, "guest", guest.Conversation.ParticipantType)
		require.Nil(t, guest.Conversation.AccountUserID)
		require.Equal(t, conv, guest.Conversation.ID, "Existing anonymous history stays with its Cookie")
		require.NoError(t, chat.CloseAdmin(ctx, a.ID, 1))
		same, err := chat.StartAccount(ctx, 42, 0)
		require.NoError(t, err)
		require.Equal(t, a.ID, same.ID, "A delayed first-send request must not reopen a closed conversation")
		fresh, err := chat.StartAccount(ctx, 42, a.ID)
		require.NoError(t, err)
		require.NotEqual(t, a.ID, fresh.ID)
		repeated, err := chat.StartAccount(ctx, 42, a.ID)
		require.NoError(t, err)
		require.Equal(t, fresh.ID, repeated.ID)
		prior, err := chat.GetAdmin(ctx, a.ID, 0, 0)
		require.NoError(t, err)
		require.Equal(t, service.SupportChatClosed, prior.Conversation.Status)
		require.Len(t, prior.Messages, 2)
		_, err = db.ExecContext(ctx, "DELETE FROM users WHERE id = 42")
		require.NoError(t, err)
		archived, err := chat.GetAdmin(ctx, a.ID, 0, 0)
		require.NoError(t, err)
		require.Equal(t, "account", archived.Conversation.ParticipantType)
		require.Nil(t, archived.Conversation.AccountUserID)
		claimForStaff(t, fresh.ID)
		require.ErrorIs(t, sendAdmin(ctx, fresh.ID, 1, msg), service.ErrSupportChatAccountUnavailable)
	})

	t.Run("soft-deleted recipients cannot receive staff replies", func(t *testing.T) {
		_, err := db.ExecContext(ctx, "INSERT INTO users (id) VALUES (601)")
		require.NoError(t, err)
		conversation, err := chat.StartAccount(ctx, 601, 0)
		require.NoError(t, err)
		claimForStaff(t, conversation.ID)
		_, err = db.ExecContext(ctx, "UPDATE users SET deleted_at = NOW() WHERE id = 601")
		require.NoError(t, err)
		err = sendAdmin(ctx, conversation.ID, 1, service.SupportChatMessageInput{ClientID: uuid.NewString(), Content: "Unreachable reply"})
		require.ErrorIs(t, err, service.ErrSupportChatAccountUnavailable)
		detail, err := chat.GetAdmin(ctx, conversation.ID, 0, 0)
		require.NoError(t, err)
		require.Empty(t, detail.Messages)
		require.True(t, detail.Conversation.AccountUnavailable)
		require.EqualValues(t, 601, *detail.Conversation.AccountUserID, "Preserve the historical customer identity")
		list, err := chat.ListAdmin(ctx, service.SupportChatFilterMine, 1, 1)
		require.NoError(t, err)
		var found bool
		for _, item := range list.Items {
			if item.ID == conversation.ID {
				found = true
				require.True(t, item.AccountUnavailable)
			}
		}
		require.True(t, found)
		customer, err := chat.GetAccount(ctx, 601, 0, 0)
		require.NoError(t, err)
		require.False(t, customer.Conversation.AccountUnavailable, "Staff-only recipient metadata is not exposed")
		require.NoError(t, chat.CloseAdmin(ctx, conversation.ID, 1))
	})

	t.Run("latest staff reply does not depend on the message page", func(t *testing.T) {
		hash := bytes.Repeat([]byte{96}, 32)
		require.NoError(t, sendVisitor(ctx, hash, 0, service.SupportChatMessageInput{ClientID: uuid.NewString(), Content: "Need help"}))
		detail, err := chat.GetVisitor(ctx, hash, 0, 0)
		require.NoError(t, err)
		id := detail.Conversation.ID
		claimForStaff(t, id)
		require.NoError(t, sendAdmin(ctx, id, 1, service.SupportChatMessageInput{ClientID: uuid.NewString(), Content: "Earlier reply"}))
		for range 51 {
			require.NoError(t, sendVisitor(ctx, hash, id, service.SupportChatMessageInput{ClientID: uuid.NewString(), Content: "Follow-up"}))
		}
		detail, err = chat.GetAdmin(ctx, id, 0, 0)
		require.NoError(t, err)
		require.Len(t, detail.Messages, 50)
		for _, message := range detail.Messages {
			require.Equal(t, service.SupportChatVisitor, message.Sender)
		}
		require.NotNil(t, detail.LatestAdminReply)
		require.Equal(t, "Earlier reply", detail.LatestAdminReply.Content)
		require.EqualValues(t, 1, detail.LatestAdminReply.AdminSender.ID)
		guest, err := chat.GetVisitor(ctx, hash, 0, 0)
		require.NoError(t, err)
		require.Nil(t, guest.LatestAdminReply)
	})

	t.Run("expired visitors cannot receive staff replies", func(t *testing.T) {
		hash := bytes.Repeat([]byte{97}, 32)
		require.NoError(t, sendVisitor(ctx, hash, 0, service.SupportChatMessageInput{ClientID: uuid.NewString(), Content: "Expiring session"}))
		detail, err := chat.GetVisitor(ctx, hash, 0, 0)
		require.NoError(t, err)
		id := detail.Conversation.ID
		claimForStaff(t, id)
		_, err = db.ExecContext(ctx, "UPDATE support_chat_conversations SET visitor_expires_at = NOW() - INTERVAL '1 second' WHERE id = $1", id)
		require.NoError(t, err)
		require.ErrorIs(t, sendAdmin(ctx, id, 1, service.SupportChatMessageInput{ClientID: uuid.NewString(), Content: "Undeliverable"}), service.ErrSupportChatVisitorExpired)
		detail, err = chat.GetAdmin(ctx, id, 0, 0)
		require.NoError(t, err)
		require.True(t, detail.Conversation.VisitorExpired)
		require.Len(t, detail.Messages, 1)
		require.NoError(t, chat.CloseAdmin(ctx, id, 1))
	})

	t.Run("message authors survive handoff and soft deletion without leaking to customers", func(t *testing.T) {
		_, err := db.ExecContext(ctx, `INSERT INTO users (id, role, username, email) VALUES (501, 'admin', '', 'first@example.test'), (502, 'admin', 'Second operator', 'second@example.test')`)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, err := db.ExecContext(ctx, `DELETE FROM users WHERE id IN (501, 502)`)
			require.NoError(t, err)
		})
		hash := bytes.Repeat([]byte{98}, 32)
		require.NoError(t, sendVisitor(ctx, hash, 0, service.SupportChatMessageInput{ClientID: uuid.NewString(), Content: "Author attribution"}))
		detail, err := chat.GetVisitor(ctx, hash, 0, 0)
		require.NoError(t, err)
		id := detail.Conversation.ID
		_, err = claim(id, 501)
		require.NoError(t, err)
		require.NoError(t, sendAdmin(ctx, id, 501, service.SupportChatMessageInput{ClientID: uuid.NewString(), Content: "First reply"}))
		second := int64(502)
		_, err = chat.ChangeAssignment(ctx, id, 501, service.SupportChatAssignmentInput{Action: service.SupportChatTransfer, AdminID: &second})
		require.NoError(t, err)
		require.NoError(t, sendAdmin(ctx, id, second, service.SupportChatMessageInput{ClientID: uuid.NewString(), Content: "Second reply"}))
		require.NoError(t, chat.CloseAdmin(ctx, id, second))
		_, err = db.ExecContext(ctx, `UPDATE users SET username = 'Changed name', email = 'changed@example.test', status = 'disabled', role = 'user', deleted_at = NOW() WHERE id = 501`)
		require.NoError(t, err)
		detail, err = chat.GetAdmin(ctx, id, 0, 0)
		require.NoError(t, err)
		require.Len(t, detail.Messages, 3)
		require.Nil(t, detail.Messages[0].AdminSender)
		require.Equal(t, &service.SupportChatAuthor{ID: 501, Email: "first@example.test"}, detail.Messages[1].AdminSender)
		require.Equal(t, &service.SupportChatAuthor{ID: 502, Username: "Second operator", Email: "second@example.test"}, detail.Messages[2].AdminSender)
		guest, err := chat.GetVisitor(ctx, hash, 0, 0)
		require.NoError(t, err)
		for _, message := range guest.Messages {
			require.Nil(t, message.AdminSender)
		}
		_, err = db.ExecContext(ctx, `DELETE FROM users WHERE id = 501`)
		require.NoError(t, err)
		detail, err = chat.GetAdmin(ctx, id, 0, 0)
		require.NoError(t, err)
		require.Equal(t, &service.SupportChatAuthor{ID: 501, Email: "first@example.test"}, detail.Messages[1].AdminSender, "the sending identity survives hard deletion")
	})

	t.Run("concurrent claim, transfer and release are exclusive", func(t *testing.T) {
		hash := bytes.Repeat([]byte{99}, 32)
		require.NoError(t, sendVisitor(ctx, hash, 0, service.SupportChatMessageInput{ClientID: uuid.NewString(), Content: "Staff handoff test"}))
		detail, err := chat.GetVisitor(ctx, hash, 0, 0)
		require.NoError(t, err)
		id, through := detail.Conversation.ID, detail.Messages[0].ID
		inQueue := func(filter string, staffID int64) bool {
			t.Helper()
			list, err := chat.ListAdmin(ctx, filter, 1, staffID)
			require.NoError(t, err)
			for _, c := range list.Items {
				if c.ID == id {
					return true
				}
			}
			return false
		}
		require.True(t, inQueue("unassigned", 1))
		staff, err := chat.ListAssignees(ctx, 1)
		require.NoError(t, err)
		require.Equal(t, []service.SupportChatAssignee{{ID: 2, Username: "Morgan"}}, staff)

		start := make(chan struct{})
		var errs [2]error
		var wg sync.WaitGroup
		for i := range errs {
			wg.Go(func() {
				<-start
				_, errs[i] = claim(id, int64(i+1))
			})
		}
		close(start)
		wg.Wait()
		winner, colleague := int64(1), int64(2)
		if errs[0] != nil {
			winner, colleague = colleague, winner
		}
		require.NoError(t, errs[winner-1])
		require.ErrorIs(t, errs[colleague-1], service.ErrSupportChatAssignmentConflict)
		require.True(t, inQueue("open", colleague))
		require.True(t, inQueue("mine", winner))
		require.False(t, inQueue("mine", colleague))
		require.False(t, inQueue("unassigned", colleague))
		detail, err = chat.GetAdmin(ctx, id, 0, 0)
		require.NoError(t, err)
		require.Equal(t, winner, detail.Conversation.Assignee.ID)
		require.NotEmpty(t, detail.Conversation.Assignee.Username)
		require.Equal(t, service.SupportChatWaiting, detail.Conversation.Status)

		release := service.SupportChatAssignmentInput{Action: "release"}
		_, err = chat.ChangeAssignment(ctx, id, colleague, release)
		require.ErrorIs(t, err, service.ErrSupportChatAssignmentConflict)
		for _, ineligible := range []int64{3, 4, 43, 999} {
			_, err = chat.ChangeAssignment(ctx, id, winner, service.SupportChatAssignmentInput{Action: "transfer", AdminID: &ineligible})
			require.ErrorIs(t, err, service.ErrSupportChatAssigneeUnavailable)
		}
		assignee, err := chat.ChangeAssignment(ctx, id, winner, service.SupportChatAssignmentInput{Action: "transfer", AdminID: &colleague})
		require.NoError(t, err)
		require.Equal(t, colleague, assignee.ID)
		require.True(t, inQueue("mine", colleague))
		require.False(t, inQueue("mine", winner))
		reply := service.SupportChatMessageInput{ClientID: uuid.NewString(), Content: "Reply from the new owner"}
		require.ErrorIs(t, sendAdmin(ctx, id, winner, reply), service.ErrSupportChatAssignmentConflict)
		require.ErrorIs(t, chat.CloseAdmin(ctx, id, winner), service.ErrSupportChatAssignmentConflict)
		require.NoError(t, chat.MarkAdminRead(ctx, id, through, winner))
		detail, err = chat.GetAdmin(ctx, id, 0, 0)
		require.NoError(t, err)
		require.True(t, detail.Conversation.Unread, "a previous assignee must not clear unread messages")
		require.NoError(t, chat.MarkAdminRead(ctx, id, through, colleague))
		require.NoError(t, sendAdmin(ctx, id, colleague, reply))
		require.NoError(t, sendAdmin(ctx, id, colleague, reply))

		assignee, err = chat.ChangeAssignment(ctx, id, colleague, release)
		require.NoError(t, err)
		require.Nil(t, assignee)
		require.True(t, inQueue("unassigned", winner))
		_, err = claim(id, winner)
		require.NoError(t, err)
		_, err = db.ExecContext(ctx, `UPDATE users SET status = 'disabled' WHERE id = $1`, winner)
		require.NoError(t, err)
		require.True(t, inQueue("unassigned", colleague), "a disabled account must not strand work")
		_, err = claim(id, colleague)
		require.NoError(t, err)
		require.NoError(t, chat.CloseAdmin(ctx, id, colleague))
		_, err = claim(id, colleague)
		require.ErrorIs(t, err, service.ErrSupportChatClosed)
		detail, err = chat.GetVisitor(ctx, hash, 0, 0)
		require.NoError(t, err)
		require.Equal(t, service.SupportChatClosed, detail.Conversation.Status)
		require.Nil(t, detail.Conversation.Assignee)
		require.Len(t, detail.Messages, 2)
		require.Equal(t, reply.Content, detail.Messages[1].Content)
	})
	t.Run("send receipts preserve identity and remain private", func(t *testing.T) {
		_, err := db.ExecContext(ctx, `INSERT INTO users (id,role,username,email) VALUES
			(50000,'user','Customer','customer@example.test'),(50001,'admin','Operator','private@example.test')`)
		require.NoError(t, err)
		credential := sha256.Sum256([]byte(uuid.NewString()))
		hash := credential[:]
		input := service.SupportChatMessageInput{ClientID: uuid.NewString(), Content: "Confirmed guest message"}
		guest, err := chat.SendVisitor(ctx, hash, 0, input)
		require.NoError(t, err)
		require.Positive(t, guest.Message.ID)
		require.False(t, guest.Message.CreatedAt.IsZero())
		require.Equal(t, input.Content, guest.Message.Content)
		require.Nil(t, guest.Message.AdminSender)
		require.Nil(t, guest.Conversation.Assignee)
		again, err := chat.SendVisitor(ctx, hash, guest.Conversation.ID, input)
		require.NoError(t, err)
		require.Equal(t, guest.Message, again.Message)
		_, err = claim(guest.Conversation.ID, 50001)
		require.NoError(t, err)
		reply := service.SupportChatMessageInput{ClientID: uuid.NewString(), Content: "Confirmed staff message"}
		staff, err := chat.SendAdmin(ctx, guest.Conversation.ID, 50001, reply)
		require.NoError(t, err)
		require.Equal(t, int64(50001), staff.Message.AdminSender.ID)
		require.Equal(t, "private@example.test", staff.Message.AdminSender.Email)
		retry, err := chat.SendAdmin(ctx, guest.Conversation.ID, 50001, reply)
		require.NoError(t, err)
		require.Equal(t, staff.Message, retry.Message)
		account, err := chat.StartAccount(ctx, 50000, 0)
		require.NoError(t, err)
		sent, err := chat.SendAccount(ctx, 50000, account.ID, input)
		require.NoError(t, err)
		require.Equal(t, account.ID, sent.Conversation.ID)
		require.Equal(t, int64(50000), *sent.Conversation.AccountUserID)
		require.Nil(t, sent.Message.AdminSender)
		require.False(t, sent.Conversation.Unread)
		require.Zero(t, sent.Conversation.AdminReadThrough)
	})
}
