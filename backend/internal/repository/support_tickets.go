package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

type supportTicketRepository struct{ db *sql.DB }

func NewSupportTicketRepository(db *sql.DB) service.SupportTicketRepository {
	return &supportTicketRepository{db: db}
}

const supportTicketColumns = "id, user_id, subject, category, priority, status, created_at, updated_at, closed_at"

type supportTicketQueryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func scanSupportTicket(scan func(...any) error) (*service.SupportTicket, error) {
	var item service.SupportTicket
	var closed sql.NullTime
	if err := scan(&item.ID, &item.UserID, &item.Subject, &item.Category, &item.Priority, &item.Status, &item.CreatedAt, &item.UpdatedAt, &closed); err != nil {
		return nil, err
	}
	if closed.Valid {
		value := closed.Time
		item.ClosedAt = &value
	}
	return &item, nil
}
func scanSupportTicketWithUser(scan func(...any) error) (*service.SupportTicket, error) {
	var item service.SupportTicket
	var closed sql.NullTime
	var lastMessageAt sql.NullTime
	if err := scan(&item.ID, &item.UserID, &item.UserEmail, &item.UserName, &item.Subject, &item.Category, &item.Priority, &item.Status, &item.LatestMessage, &lastMessageAt, &item.CreatedAt, &item.UpdatedAt, &closed); err != nil {
		return nil, err
	}
	if lastMessageAt.Valid {
		value := lastMessageAt.Time
		item.LastMessageAt = &value
	}
	if closed.Valid {
		value := closed.Time
		item.ClosedAt = &value
	}
	return &item, nil
}
func scanSupportTicketMessage(scan func(...any) error) (*service.SupportTicketMessage, error) {
	var item service.SupportTicketMessage
	if err := scan(&item.ID, &item.TicketID, &item.SenderType, &item.SenderUserID, &item.SenderName, &item.Content, &item.CreatedAt); err != nil {
		return nil, err
	}
	return &item, nil
}
func (r *supportTicketRepository) Create(ctx context.Context, ticket *service.SupportTicket, message *service.SupportTicketMessage, attachments []service.SupportTicketAttachmentInput) (*service.SupportTicketDetail, error) {
	if r == nil || r.db == nil || ticket == nil || message == nil {
		return nil, errors.New("invalid support ticket repository request")
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	row := tx.QueryRowContext(ctx, "INSERT INTO support_tickets (user_id,subject,category,priority,status) VALUES ($1,$2,$3,$4,$5) RETURNING "+supportTicketColumns, ticket.UserID, ticket.Subject, ticket.Category, ticket.Priority, ticket.Status)
	created, err := scanSupportTicket(row.Scan)
	if err != nil {
		return nil, err
	}
	message.TicketID = created.ID
	row = tx.QueryRowContext(ctx, "INSERT INTO support_ticket_messages (ticket_id,sender_type,sender_user_id,content) VALUES ($1,$2,$3,$4) RETURNING id,ticket_id,sender_type,sender_user_id,(SELECT COALESCE(username,email,'') FROM users WHERE id=$3),content,created_at", message.TicketID, message.SenderType, message.SenderUserID, message.Content)
	createdMessage, err := scanSupportTicketMessage(row.Scan)
	if err != nil {
		return nil, err
	}
	createdAttachments := make([]service.SupportTicketAttachmentMetadata, 0, len(attachments))
	for _, attachment := range attachments {
		metadata := service.SupportTicketAttachmentMetadata{}
		err := tx.QueryRowContext(ctx, `INSERT INTO support_ticket_attachments (ticket_id,file_name,content_type,size_bytes,content)
 VALUES ($1,$2,$3,$4,$5) RETURNING id,file_name,content_type,size_bytes,created_at`, created.ID, attachment.FileName, attachment.ContentType, len(attachment.Content), attachment.Content).
			Scan(&metadata.ID, &metadata.FileName, &metadata.ContentType, &metadata.SizeBytes, &metadata.CreatedAt)
		if err != nil {
			return nil, err
		}
		createdAttachments = append(createdAttachments, metadata)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	created.LastMessageAt = &createdMessage.CreatedAt
	created.LatestMessage = createdMessage.Content
	return &service.SupportTicketDetail{SupportTicket: *created, Messages: []service.SupportTicketMessage{*createdMessage}, Attachments: createdAttachments}, nil
}
func normalizeRepoFilter(filter service.SupportTicketFilter) service.SupportTicketFilter {
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.PageSize < 1 {
		filter.PageSize = service.SupportTicketDefaultPageSize
	}
	if filter.PageSize > service.SupportTicketMaxPageSize {
		filter.PageSize = service.SupportTicketMaxPageSize
	}
	filter.Query = strings.TrimSpace(filter.Query)
	return filter
}
func (r *supportTicketRepository) list(ctx context.Context, filter service.SupportTicketFilter, userOnly bool, userID int64) (*service.SupportTicketPage, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("nil support ticket repository")
	}
	filter = normalizeRepoFilter(filter)
	where := []string{"1=1"}
	args := make([]any, 0, 8)
	next := 1
	if userOnly {
		where = append(where, fmt.Sprintf("t.user_id=$%d", next))
		args = append(args, userID)
		next++
	}
	if filter.Status != "" {
		where = append(where, fmt.Sprintf("t.status=$%d", next))
		args = append(args, filter.Status)
		next++
	}
	if filter.Category != "" {
		where = append(where, fmt.Sprintf("t.category=$%d", next))
		args = append(args, filter.Category)
		next++
	}
	if filter.Priority != "" {
		where = append(where, fmt.Sprintf("t.priority=$%d", next))
		args = append(args, filter.Priority)
		next++
	}
	if filter.UserID > 0 {
		where = append(where, fmt.Sprintf("t.user_id=$%d", next))
		args = append(args, filter.UserID)
		next++
	}
	if filter.Query != "" {
		where = append(where, fmt.Sprintf("(t.subject ILIKE $%d OR u.email ILIKE $%d OR COALESCE(u.username,'') ILIKE $%d OR EXISTS (SELECT 1 FROM support_ticket_messages sm WHERE sm.ticket_id=t.id AND sm.content ILIKE $%d))", next, next, next, next))
		args = append(args, "%"+filter.Query+"%")
		next++
	}
	predicate := strings.Join(where, " AND ")
	var total int64
	if err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM support_tickets t JOIN users u ON u.id=t.user_id WHERE "+predicate, args...).Scan(&total); err != nil {
		return nil, err
	}
	offset := (filter.Page - 1) * filter.PageSize
	listArgs := append(append([]any{}, args...), filter.PageSize, offset)
	query := "SELECT t.id,t.user_id,u.email,COALESCE(u.username,''),t.subject,t.category,t.priority,t.status,COALESCE((SELECT m.content FROM support_ticket_messages m WHERE m.ticket_id=t.id ORDER BY m.created_at DESC,m.id DESC LIMIT 1),''),(SELECT m.created_at FROM support_ticket_messages m WHERE m.ticket_id=t.id ORDER BY m.created_at DESC,m.id DESC LIMIT 1),t.created_at,t.updated_at,t.closed_at FROM support_tickets t JOIN users u ON u.id=t.user_id WHERE " + predicate + fmt.Sprintf(" ORDER BY t.updated_at DESC,t.id DESC LIMIT $%d OFFSET $%d", next, next+1)
	rows, err := r.db.QueryContext(ctx, query, listArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]service.SupportTicket, 0)
	for rows.Next() {
		item, e := scanSupportTicketWithUser(rows.Scan)
		if e != nil {
			return nil, e
		}
		items = append(items, *item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &service.SupportTicketPage{Items: items, Total: total, Page: filter.Page, PageSize: filter.PageSize}, nil
}
func (r *supportTicketRepository) ListUser(ctx context.Context, userID int64, filter service.SupportTicketFilter) (*service.SupportTicketPage, error) {
	return r.list(ctx, filter, true, userID)
}
func (r *supportTicketRepository) ListAdmin(ctx context.Context, filter service.SupportTicketFilter) (*service.SupportTicketPage, error) {
	return r.list(ctx, filter, false, 0)
}
func (r *supportTicketRepository) detail(ctx context.Context, ticketID int64, userID *int64) (*service.SupportTicketDetail, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("nil support ticket repository")
	}
	where := "t.id=$1"
	args := []any{ticketID}
	if userID != nil {
		where += " AND t.user_id=$2"
		args = append(args, *userID)
	}
	query := "SELECT t.id,t.user_id,u.email,COALESCE(u.username,''),t.subject,t.category,t.priority,t.status,COALESCE((SELECT m.content FROM support_ticket_messages m WHERE m.ticket_id=t.id ORDER BY m.created_at DESC,m.id DESC LIMIT 1),''),(SELECT m.created_at FROM support_ticket_messages m WHERE m.ticket_id=t.id ORDER BY m.created_at DESC,m.id DESC LIMIT 1),t.created_at,t.updated_at,t.closed_at FROM support_tickets t JOIN users u ON u.id=t.user_id WHERE " + where
	ticket, err := scanSupportTicketWithUser(r.db.QueryRowContext(ctx, query, args...).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrSupportTicketNotFound
	}
	if err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx, "SELECT m.id,m.ticket_id,m.sender_type,m.sender_user_id,COALESCE(u.username,u.email,''),m.content,m.created_at FROM support_ticket_messages m JOIN users u ON u.id=m.sender_user_id WHERE m.ticket_id=$1 ORDER BY m.created_at ASC,m.id ASC", ticketID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	messages := make([]service.SupportTicketMessage, 0)
	for rows.Next() {
		item, e := scanSupportTicketMessage(rows.Scan)
		if e != nil {
			return nil, e
		}
		messages = append(messages, *item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	attachmentRows, err := r.db.QueryContext(ctx, `SELECT id,file_name,content_type,size_bytes,created_at FROM support_ticket_attachments WHERE ticket_id=$1 ORDER BY id`, ticketID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = attachmentRows.Close() }()
	attachments := make([]service.SupportTicketAttachmentMetadata, 0)
	for attachmentRows.Next() {
		item := service.SupportTicketAttachmentMetadata{}
		if err := attachmentRows.Scan(&item.ID, &item.FileName, &item.ContentType, &item.SizeBytes, &item.CreatedAt); err != nil {
			return nil, err
		}
		attachments = append(attachments, item)
	}
	if err := attachmentRows.Err(); err != nil {
		return nil, err
	}
	return &service.SupportTicketDetail{SupportTicket: *ticket, Messages: messages, Attachments: attachments}, nil
}
func (r *supportTicketRepository) GetUser(ctx context.Context, userID, ticketID int64) (*service.SupportTicketDetail, error) {
	return r.detail(ctx, ticketID, &userID)
}
func (r *supportTicketRepository) GetAdmin(ctx context.Context, ticketID int64) (*service.SupportTicketDetail, error) {
	return r.detail(ctx, ticketID, nil)
}
func (r *supportTicketRepository) getAttachment(ctx context.Context, ticketID, attachmentID int64, userID *int64) (*service.SupportTicketAttachmentFile, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("nil support ticket repository")
	}
	where := "a.ticket_id=$1 AND a.id=$2"
	args := []any{ticketID, attachmentID}
	if userID != nil {
		where += " AND t.user_id=$3"
		args = append(args, *userID)
	}
	item := &service.SupportTicketAttachmentFile{}
	err := r.db.QueryRowContext(ctx, `SELECT a.id,a.file_name,a.content_type,a.size_bytes,a.created_at,a.content
 FROM support_ticket_attachments a JOIN support_tickets t ON t.id=a.ticket_id WHERE `+where, args...).
		Scan(&item.ID, &item.FileName, &item.ContentType, &item.SizeBytes, &item.CreatedAt, &item.Content)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrSupportTicketAttachmentNotFound
	}
	return item, err
}
func (r *supportTicketRepository) GetUserAttachment(ctx context.Context, userID, ticketID, attachmentID int64) (*service.SupportTicketAttachmentFile, error) {
	return r.getAttachment(ctx, ticketID, attachmentID, &userID)
}
func (r *supportTicketRepository) GetAdminAttachment(ctx context.Context, ticketID, attachmentID int64) (*service.SupportTicketAttachmentFile, error) {
	return r.getAttachment(ctx, ticketID, attachmentID, nil)
}
func (r *supportTicketRepository) reply(ctx context.Context, actorID, ticketID int64, content, senderType, nextStatus string, userOnly bool) (*service.SupportTicketDetail, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	where := "id=$1"
	args := []any{ticketID}
	if userOnly {
		where += " AND user_id=$2"
		args = append(args, actorID)
	}
	var status string
	if err := tx.QueryRowContext(ctx, "SELECT status FROM support_tickets WHERE "+where+" FOR UPDATE", args...).Scan(&status); errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrSupportTicketNotFound
	} else if err != nil {
		return nil, err
	}
	if status == service.SupportTicketStatusClosed {
		return nil, service.ErrSupportTicketClosed
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO support_ticket_messages (ticket_id,sender_type,sender_user_id,content) VALUES ($1,$2,$3,$4)", ticketID, senderType, actorID, content)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE support_tickets SET status=$2,updated_at=NOW(),closed_at=NULL WHERE id=$1", ticketID, nextStatus); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if userOnly {
		return r.GetUser(ctx, actorID, ticketID)
	}
	return r.GetAdmin(ctx, ticketID)
}
func (r *supportTicketRepository) ReplyUser(ctx context.Context, userID, ticketID int64, content string) (*service.SupportTicketDetail, error) {
	return r.reply(ctx, userID, ticketID, content, service.SupportTicketSenderUser, service.SupportTicketStatusPendingAdmin, true)
}
func (r *supportTicketRepository) ReplyAdmin(ctx context.Context, adminID, ticketID int64, content string) (*service.SupportTicketDetail, error) {
	return r.reply(ctx, adminID, ticketID, content, service.SupportTicketSenderAdmin, service.SupportTicketStatusPendingUser, false)
}
func (r *supportTicketRepository) CloseUser(ctx context.Context, userID, ticketID int64) error {
	result, err := r.db.ExecContext(ctx, "UPDATE support_tickets SET status=$3,closed_at=NOW(),updated_at=NOW() WHERE id=$1 AND user_id=$2 AND status<>$3", ticketID, userID, service.SupportTicketStatusClosed)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return service.ErrSupportTicketNotFound
	}
	return nil
}
func (r *supportTicketRepository) UpdateAdmin(ctx context.Context, ticketID int64, input service.SupportTicketAdminUpdate) error {
	sets := make([]string, 0, 4)
	args := []any{ticketID}
	next := 2
	if input.Status != nil {
		sets = append(sets, fmt.Sprintf("status=$%d", next))
		args = append(args, *input.Status)
		next++
		if *input.Status == service.SupportTicketStatusClosed {
			sets = append(sets, "closed_at=NOW()")
		} else {
			sets = append(sets, "closed_at=NULL")
		}
	}
	if input.Priority != nil {
		sets = append(sets, fmt.Sprintf("priority=$%d", next))
		args = append(args, *input.Priority)
	}
	if len(sets) == 0 {
		return service.ErrSupportTicketInvalid
	}
	sets = append(sets, "updated_at=NOW()")
	result, err := r.db.ExecContext(ctx, "UPDATE support_tickets SET "+strings.Join(sets, ",")+" WHERE id=$1", args...)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return service.ErrSupportTicketNotFound
	}
	return nil
}

var _ service.SupportTicketRepository = (*supportTicketRepository)(nil)
