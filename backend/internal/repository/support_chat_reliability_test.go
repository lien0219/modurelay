package repository

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestSupportChatRejectsRepliesToExpiredVisitors(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT status, assignee_admin_id").WithArgs(int64(17)).WillReturnRows(sqlmock.NewRows([]string{"status", "assignee", "orphaned", "expired"}).AddRow("active", 9, false, true))
	mock.ExpectRollback()
	_, err = NewSupportChatRepository(db).SendAdmin(context.Background(), 17, 9, service.SupportChatMessageInput{Content: "Unreachable reply"})
	require.ErrorContains(t, err, "visitor session has expired")
	require.NoError(t, mock.ExpectationsWereMet())
}
