package repository

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestSupportTicketUserListScopesCountAndRowsToOwner(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectQuery("SELECT COUNT").WithArgs(int64(42)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	messageAt := time.Now()
	mock.ExpectQuery("SELECT t").WithArgs(int64(42), 20, 0).WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "email", "username", "subject", "category", "priority", "status", "latest_message", "last_message_at", "created_at", "updated_at", "closed_at"}).AddRow(int64(5), int64(42), "u@example.com", "user", "Issue", "account", "normal", "open", "Need help", messageAt, time.Now(), time.Now(), nil))
	page, err := (&supportTicketRepository{db: db}).ListUser(context.Background(), 42, service.SupportTicketFilter{})
	require.NoError(t, err)
	require.Equal(t, int64(1), page.Total)
	require.Equal(t, int64(42), page.Items[0].UserID)
	require.Equal(t, messageAt, *page.Items[0].LastMessageAt)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestSupportTicketAdminListUnfilteredDoesNotDefaultToNormalPriority(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectQuery("SELECT COUNT").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery("SELECT t").WithArgs(20, 0).WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "email", "username", "subject", "category", "priority", "status", "latest_message", "last_message_at", "created_at", "updated_at", "closed_at"}))
	page, err := (&supportTicketRepository{db: db}).ListAdmin(context.Background(), service.SupportTicketFilter{})
	require.NoError(t, err)
	require.Empty(t, page.Items)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestSupportTicketAdminListFiltersUseMatchingSQLPlaceholders(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	filter := service.SupportTicketFilter{Status: "open", Category: "technical", Priority: "high", UserID: 11, Query: "connection", Page: 3, PageSize: 10}
	mock.ExpectQuery(`SELECT COUNT\(\*\).*EXISTS \(SELECT 1 FROM support_ticket_messages`).WithArgs("open", "technical", "high", int64(11), "%connection%").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery(`SELECT t\.id.*LIMIT \$6 OFFSET \$7`).WithArgs("open", "technical", "high", int64(11), "%connection%", 10, 20).WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "email", "username", "subject", "category", "priority", "status", "latest_message", "last_message_at", "created_at", "updated_at", "closed_at"}))
	page, err := (&supportTicketRepository{db: db}).ListAdmin(context.Background(), filter)
	require.NoError(t, err)
	require.Equal(t, int64(1), page.Total)
	require.Equal(t, 3, page.Page)
	require.Equal(t, 10, page.PageSize)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestSupportTicketClosedReplyReturnsConflictAndRollsBack(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT status FROM support_tickets").WithArgs(int64(5), int64(42)).WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow(service.SupportTicketStatusClosed))
	mock.ExpectRollback()
	_, err = (&supportTicketRepository{db: db}).ReplyUser(context.Background(), 42, 5, "follow up")
	require.ErrorIs(t, err, service.ErrSupportTicketClosed)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestSupportTicketDetailHidesTicketsOwnedByOtherUsers(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectQuery("SELECT t").WithArgs(int64(5), int64(99)).WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "email", "username", "subject", "category", "priority", "status", "latest_message", "created_at", "updated_at", "closed_at"}))
	_, err = (&supportTicketRepository{db: db}).GetUser(context.Background(), 99, 5)
	require.ErrorIs(t, err, service.ErrSupportTicketNotFound)
	require.NoError(t, mock.ExpectationsWereMet())
}
