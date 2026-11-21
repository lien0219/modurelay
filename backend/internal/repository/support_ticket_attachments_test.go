package repository

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestGetUserSupportTicketAttachmentScopesLookupToOwner(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	mock.ExpectQuery(`(?s)SELECT a\.id,a\.file_name,a\.content_type,a\.size_bytes,a\.created_at,a\.content\s+FROM support_ticket_attachments a JOIN support_tickets t ON t\.id=a\.ticket_id WHERE a\.ticket_id=\$1 AND a\.id=\$2 AND t\.user_id=\$3`).
		WithArgs(int64(51), int64(91), int64(7)).
		WillReturnError(sql.ErrNoRows)

	attachment, err := NewSupportTicketRepository(db).GetUserAttachment(context.Background(), 7, 51, 91)
	require.Nil(t, attachment)
	require.ErrorIs(t, err, service.ErrSupportTicketAttachmentNotFound)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGetSupportTicketDetailIncludesAttachmentMetadata(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	createdAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	mock.ExpectQuery("SELECT t\\.id,t\\.user_id").WithArgs(int64(51), int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "email", "username", "subject", "category", "priority", "status", "latest_message", "last_message_at", "created_at", "updated_at", "closed_at"}).
			AddRow(int64(51), int64(7), "user@example.com", "user", "Upload issue", "technical", "normal", service.SupportTicketStatusOpen, "See image", createdAt, createdAt, createdAt, nil))
	mock.ExpectQuery("SELECT m\\.id,m\\.ticket_id").WithArgs(int64(51)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "ticket_id", "sender_type", "sender_user_id", "sender_name", "content", "created_at"}))
	mock.ExpectQuery("SELECT id,file_name,content_type,size_bytes,created_at FROM support_ticket_attachments").WithArgs(int64(51)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "file_name", "content_type", "size_bytes", "created_at"}).
			AddRow(int64(91), "screen.png", "image/png", 2048, createdAt))

	detail, err := NewSupportTicketRepository(db).GetUser(context.Background(), 7, 51)
	require.NoError(t, err)
	require.Len(t, detail.Attachments, 1)
	require.Equal(t, service.SupportTicketAttachmentMetadata{
		ID: 91, FileName: "screen.png", ContentType: "image/png", SizeBytes: 2048, CreatedAt: createdAt,
	}, detail.Attachments[0])
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestCreateSupportTicketRollsBackWhenAttachmentInsertFails(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	createdAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	mock.ExpectBegin()
	mock.ExpectQuery("INSERT INTO support_tickets").WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "subject", "category", "priority", "status", "created_at", "updated_at", "closed_at"}).
		AddRow(51, 7, "Upload issue", "technical", "normal", service.SupportTicketStatusOpen, createdAt, createdAt, nil))
	mock.ExpectQuery("INSERT INTO support_ticket_messages").WillReturnRows(sqlmock.NewRows([]string{"id", "ticket_id", "sender_type", "sender_user_id", "sender_name", "content", "created_at"}).
		AddRow(101, 51, service.SupportTicketSenderUser, 7, "user@example.com", "See image", createdAt))
	mock.ExpectQuery("INSERT INTO support_ticket_attachments").WillReturnError(errors.New("database write failed"))
	mock.ExpectRollback()

	_, err = NewSupportTicketRepository(db).Create(context.Background(),
		&service.SupportTicket{UserID: 7, Subject: "Upload issue", Category: "technical", Priority: "normal", Status: service.SupportTicketStatusOpen},
		&service.SupportTicketMessage{SenderType: service.SupportTicketSenderUser, SenderUserID: 7, Content: "See image"},
		[]service.SupportTicketAttachmentInput{{FileName: "screen.png", ContentType: "image/png", Content: []byte("image")}},
	)
	require.Error(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}
