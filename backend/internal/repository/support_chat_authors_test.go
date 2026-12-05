package repository

import (
	"context"
	"encoding/json"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestSupportChatMessageAuthors(t *testing.T) {
	for _, tc := range []struct {
		name          string
		customer      bool
		after, before int64
	}{
		{name: "admin latest"},
		{name: "admin incremental", after: 10},
		{name: "admin older", before: 30},
		{name: "guest", customer: true},
		{name: "account", customer: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer func() { _ = db.Close() }()
			stamp := time.Now().UTC()
			mock.ExpectBegin()
			columns := []string{"id", "status", "updated_at", "latest_message", "unread", "admin_read_through", "participant_type", "account_user_id"}
			conversation := sqlmock.NewRows(columns)
			if !tc.customer {
				conversation = sqlmock.NewRows(append(columns, "assigned_id", "assigned_username", "visitor_expired", "account_unavailable"))
				conversation.AddRow(17, "closed", stamp, "reply", false, 0, "guest", nil, 2, "Morgan", false, false)
			} else if tc.name == "guest" {
				conversation.AddRow(17, "closed", stamp, "reply", false, 0, "guest", nil)
			} else {
				conversation.AddRow(17, "closed", stamp, "reply", false, 0, "account", 42)
			}
			mock.ExpectQuery("(?s)SELECT.*FROM support_chat_conversations").WillReturnRows(conversation)
			if tc.name == "guest" {
				mock.ExpectQuery("SELECT visitor_expires_at").WillReturnRows(sqlmock.NewRows([]string{"expired"}).AddRow(false))
			}
			query := "SELECT m.id, m.sender, m.content, m.created_at"
			rows := sqlmock.NewRows([]string{"id", "sender", "content", "created_at"})
			if tc.customer {
				query += " FROM support_chat_messages AS m WHERE m.conversation_id = $1"
				rows.AddRow(21, "admin", "reply", stamp)
			} else {
				query = chatAdminMessagesSelect
				rows = sqlmock.NewRows([]string{"id", "sender", "content", "created_at", "admin_user_id", "username", "email"}).
					AddRow(23, "admin", "legacy", stamp, nil, "", "").
					AddRow(22, "admin", "after handoff", stamp, 2, "Morgan", "morgan@example.test").
					AddRow(21, "admin", "before handoff", stamp, 1, "", "operator@example.test")
			}
			cursor := tc.before
			if tc.after > 0 {
				query += " AND m.id > $2 ORDER BY m.id LIMIT $3"
				cursor = tc.after
			} else {
				query += " AND ($2 = 0 OR m.id < $2) ORDER BY m.id DESC LIMIT $3"
			}
			mock.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(int64(17), cursor, service.SupportChatMessagePageSize+1).WillReturnRows(rows)
			if !tc.customer {
				mock.ExpectQuery(regexp.QuoteMeta(chatAdminMessagesSelect + " AND m.sender = 'admin' ORDER BY m.id DESC LIMIT 1")).WithArgs(int64(17)).WillReturnRows(
					sqlmock.NewRows([]string{"id", "sender", "content", "created_at", "author_id", "name", "email"}).AddRow(99, "admin", "Most recent reply outside this page", stamp, 3, "Latest", "latest@example.test"))
			}
			mock.ExpectCommit()
			repo := NewSupportChatRepository(db)
			var detail *service.SupportChatDetail
			switch tc.name {
			case "guest":
				detail, err = repo.GetVisitor(context.Background(), []byte("visitor hash"), 0, 0)
			case "account":
				detail, err = repo.GetAccount(context.Background(), 42, 0, 0)
			default:
				detail, err = repo.GetAdmin(context.Background(), 17, tc.after, tc.before)
			}
			require.NoError(t, err)
			payload, err := json.Marshal(detail)
			require.NoError(t, err)
			if tc.customer {
				require.NotContains(t, string(payload), "admin_sender")
				require.NotContains(t, string(payload), "latest_admin_reply")
				require.NotContains(t, string(payload), "Ari")
				require.NotContains(t, string(payload), "Morgan")
				require.NotContains(t, string(payload), "@example.test")
			} else {
				require.EqualValues(t, 99, detail.LatestAdminReply.ID)
				require.Equal(t, "latest@example.test", detail.LatestAdminReply.AdminSender.Email)
				var result struct{ Messages []map[string]any }
				require.NoError(t, json.Unmarshal(payload, &result))
				for _, message := range result.Messages {
					switch message["content"] {
					case "before handoff":
						require.Equal(t, map[string]any{"id": float64(1), "email": "operator@example.test"}, message["admin_sender"])
					case "after handoff":
						require.Equal(t, map[string]any{"id": float64(2), "username": "Morgan", "email": "morgan@example.test"}, message["admin_sender"])
					case "legacy":
						require.NotContains(t, message, "admin_sender")
					}
				}
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
