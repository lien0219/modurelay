package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

const eligibleChatAdmin = `role = 'admin' AND status = 'active' AND deleted_at IS NULL`

// Disabled, deleted, or demoted staff no longer own work in the open queue.
// Use the same eligibility rule for listing, reclaiming, and transferring.
// Preserve the account ID for history while treating soft-deleted recipients as unavailable.
const chatAccountUnavailable = `visitor_hash IS NULL AND NOT EXISTS (
    SELECT 1 FROM users AS recipient WHERE recipient.id = account_user_id AND recipient.deleted_at IS NULL)`

const chatAdminSelect = `SELECT ` + chatConversationColumns + `, staff.assigned_id, COALESCE(staff.assigned_username, ''), COALESCE(visitor_expires_at <= NOW(), false), ` + chatAccountUnavailable + `
    FROM support_chat_conversations
    LEFT JOIN (SELECT id AS assigned_id, username AS assigned_username FROM users WHERE ` + eligibleChatAdmin + `) AS staff
        ON staff.assigned_id = assignee_admin_id`

type supportChatAdminState struct {
	status   string
	assignee sql.NullInt64
	orphaned bool
	expired  bool
}

func (s supportChatAdminState) ownedBy(adminID int64) bool {
	return s.assignee.Valid && s.assignee.Int64 == adminID
}

// Assignment, reply, and close all serialize on the same conversation row.
func lockSupportChatForAdmin(ctx context.Context, tx *sql.Tx, id int64) (supportChatAdminState, error) {
	var state supportChatAdminState
	err := tx.QueryRowContext(ctx, `SELECT status, assignee_admin_id, `+chatAccountUnavailable+`, COALESCE(visitor_expires_at <= NOW(), false)
        FROM support_chat_conversations WHERE id = $1 FOR UPDATE`, id).Scan(&state.status, &state.assignee, &state.orphaned, &state.expired)
	if errors.Is(err, sql.ErrNoRows) {
		return state, service.ErrSupportChatNotFound
	}
	return state, err
}

func (r *supportChatRepository) ListAssignees(ctx context.Context, adminID int64) ([]service.SupportChatAssignee, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, COALESCE(username, '') FROM users WHERE id <> $1 AND `+eligibleChatAdmin+` ORDER BY lower(username), id`, adminID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	staff := make([]service.SupportChatAssignee, 0)
	for rows.Next() {
		var assignee service.SupportChatAssignee
		if err := rows.Scan(&assignee.ID, &assignee.Username); err != nil {
			return nil, err
		}
		staff = append(staff, assignee)
	}
	return staff, rows.Err()
}

func (r *supportChatRepository) ChangeAssignment(ctx context.Context, id, adminID int64, input service.SupportChatAssignmentInput) (*service.SupportChatAssignee, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	state, err := lockSupportChatForAdmin(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if state.status == service.SupportChatClosed {
		return nil, service.ErrSupportChatClosed
	}

	var targetID *int64
	switch input.Action {
	case service.SupportChatClaim:
		if state.assignee.Valid && !state.ownedBy(adminID) {
			var eligible bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = $1 AND `+eligibleChatAdmin+`)`, state.assignee.Int64).Scan(&eligible); err != nil {
				return nil, err
			}
			if eligible {
				return nil, service.ErrSupportChatAssignmentConflict
			}
		}
		targetID = &adminID
	case service.SupportChatRelease, service.SupportChatTransfer:
		if !state.ownedBy(adminID) {
			return nil, service.ErrSupportChatAssignmentConflict
		}
		targetID = input.AdminID
	default:
		return nil, service.ErrSupportChatInvalid
	}

	var assigned *service.SupportChatAssignee
	if targetID != nil {
		assigned = &service.SupportChatAssignee{ID: *targetID}
		err := tx.QueryRowContext(ctx, `SELECT COALESCE(username, '') FROM users WHERE id = $1 AND `+eligibleChatAdmin, assigned.ID).Scan(&assigned.Username)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, service.ErrSupportChatAssigneeUnavailable
		}
		if err != nil {
			return nil, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE support_chat_conversations SET assignee_admin_id = $2 WHERE id = $1`, id, targetID); err != nil {
		return nil, err
	}
	return assigned, tx.Commit()
}
