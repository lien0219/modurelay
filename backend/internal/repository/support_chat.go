package repository

import (
	"context"
	"database/sql"
	"errors"
	"slices"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

const supportChatListSize = 25

type supportChatRepository struct{ db *sql.DB }

func NewSupportChatRepository(db *sql.DB) service.SupportChatRepository {
	return &supportChatRepository{db: db}
}

const chatConversationColumns = `id, status, updated_at, latest_message, last_visitor_message_id > admin_read_through, admin_read_through,
    CASE WHEN visitor_hash IS NULL THEN 'account' ELSE 'guest' END, account_user_id`
const accountChatLatest = "account_user_id = $1 ORDER BY id DESC LIMIT 1"

const chatAdminMessagesSelect = `SELECT m.id, m.sender, m.content, m.created_at,
    COALESCE(m.admin_author_id, m.admin_user_id),
    CASE WHEN m.admin_author_id IS NOT NULL THEN COALESCE(m.admin_author_username, '') ELSE COALESCE(author.username, '') END,
    CASE WHEN m.admin_author_id IS NOT NULL THEN COALESCE(m.admin_author_email, '') ELSE COALESCE(author.email, '') END
    FROM support_chat_messages AS m LEFT JOIN users AS author ON author.id = m.admin_user_id WHERE m.conversation_id = $1`

func scanChatConversation(row interface{ Scan(...any) error }, includeAssignee bool) (service.SupportChatConversation, error) {
	var c service.SupportChatConversation
	var assigneeID sql.NullInt64
	var assigneeName string
	dest := []any{&c.ID, &c.Status, &c.UpdatedAt, &c.LatestMessage, &c.Unread, &c.AdminReadThrough, &c.ParticipantType, &c.AccountUserID}
	if includeAssignee {
		dest = append(dest, &assigneeID, &assigneeName, &c.VisitorExpired, &c.AccountUnavailable)
	}
	err := row.Scan(dest...)
	if assigneeID.Valid {
		c.Assignee = &service.SupportChatAssignee{ID: assigneeID.Int64, Username: assigneeName}
	}
	return c, err
}

func (r *supportChatRepository) GetVisitor(ctx context.Context, hash []byte, after, before int64) (*service.SupportChatDetail, error) {
	return r.getDetail(ctx, "visitor_hash = $1", hash, true, after, before)
}

func (r *supportChatRepository) GetAccount(ctx context.Context, userID, after, before int64) (*service.SupportChatDetail, error) {
	return r.getDetail(ctx, accountChatLatest, userID, true, after, before)
}

func (r *supportChatRepository) GetAdmin(ctx context.Context, id, after, before int64) (*service.SupportChatDetail, error) {
	return r.getDetail(ctx, "id = $1", id, false, after, before)
}

// Read the status and its messages from one snapshot, even when a different
// instance is replying or closing the conversation concurrently.
func (r *supportChatRepository) getDetail(ctx context.Context, predicate string, key any, customer bool, after, before int64) (*service.SupportChatDetail, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	selection := "SELECT " + chatConversationColumns + " FROM support_chat_conversations"
	if !customer {
		selection = chatAdminSelect
	}
	conversation, err := scanChatConversation(tx.QueryRowContext(ctx, selection+" WHERE "+predicate, key), !customer)
	if errors.Is(err, sql.ErrNoRows) {
		if customer {
			return nil, nil
		}
		return nil, service.ErrSupportChatNotFound
	}
	if err != nil {
		return nil, err
	}
	if customer && conversation.ParticipantType == service.SupportChatParticipantGuest {
		var expired bool
		if err := tx.QueryRowContext(ctx, "SELECT visitor_expires_at <= NOW() FROM support_chat_conversations WHERE id = $1", conversation.ID).Scan(&expired); err != nil {
			return nil, err
		}
		if expired {
			return nil, service.ErrSupportChatSession
		}
	}
	if customer {
		clearChatStaffFields(&conversation)
	}
	base := "SELECT m.id, m.sender, m.content, m.created_at FROM support_chat_messages AS m WHERE m.conversation_id = $1"
	if !customer {
		// Historical authors remain visible after disablement, soft deletion, or role changes.
		// Never resolve message attribution through the conversation's current assignee.
		base = chatAdminMessagesSelect
	}
	query, cursor := base+" AND ($2 = 0 OR m.id < $2) ORDER BY m.id DESC LIMIT $3", before
	if after > 0 {
		query, cursor = base+" AND m.id > $2 ORDER BY m.id LIMIT $3", after
	}
	detail := &service.SupportChatDetail{Conversation: conversation, Messages: make([]service.SupportChatMessage, 0)}
	rows, err := tx.QueryContext(ctx, query, conversation.ID, cursor, service.SupportChatMessagePageSize+1)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var m service.SupportChatMessage
		var authorID sql.NullInt64
		var authorName, authorEmail string
		dest := []any{&m.ID, &m.Sender, &m.Content, &m.CreatedAt}
		if !customer {
			dest = append(dest, &authorID, &authorName, &authorEmail)
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		if !customer && m.Sender == service.SupportChatAdmin && authorID.Valid {
			m.AdminSender = &service.SupportChatAuthor{ID: authorID.Int64, Username: authorName, Email: authorEmail}
		}
		detail.Messages = append(detail.Messages, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(detail.Messages) > service.SupportChatMessagePageSize {
		detail.HasOlder = after == 0
		detail.Messages = detail.Messages[:service.SupportChatMessagePageSize]
	}
	if after == 0 {
		slices.Reverse(detail.Messages)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if !customer {
		// This indexed lookup is independent of pagination, including older pages
		// and incremental reads that contain only customer messages.
		m := &service.SupportChatMessage{}
		var authorID sql.NullInt64
		var name, email string
		err := tx.QueryRowContext(ctx, chatAdminMessagesSelect+" AND m.sender = 'admin' ORDER BY m.id DESC LIMIT 1", conversation.ID).
			Scan(&m.ID, &m.Sender, &m.Content, &m.CreatedAt, &authorID, &name, &email)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if err == nil {
			if authorID.Valid {
				m.AdminSender = &service.SupportChatAuthor{ID: authorID.Int64, Username: name, Email: email}
			}
			detail.LatestAdminReply = m
		}
	}
	return detail, tx.Commit()
}

func clearChatStaffFields(c *service.SupportChatConversation) {
	c.LatestMessage = ""
	c.Unread = false
	c.AdminReadThrough = 0
	c.Assignee = nil
	c.VisitorExpired = false
	c.AccountUnavailable = false
}

func (r *supportChatRepository) ListAdmin(ctx context.Context, filter string, page int, adminID int64) (*service.SupportChatList, error) {
	predicate := "status <> 'closed'"
	args := []any{supportChatListSize + 1, (page - 1) * supportChatListSize}
	switch filter {
	case service.SupportChatClosed:
		predicate = "status = 'closed'"
	case service.SupportChatFilterUnassigned:
		predicate += " AND staff.assigned_id IS NULL"
	case service.SupportChatFilterMine:
		predicate += " AND assignee_admin_id = $3 AND staff.assigned_id IS NOT NULL"
		args = append(args, adminID)
	}
	rows, err := r.db.QueryContext(ctx, chatAdminSelect+" WHERE "+predicate+" ORDER BY updated_at DESC, id DESC LIMIT $1 OFFSET $2", args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	result := &service.SupportChatList{Items: make([]service.SupportChatConversation, 0)}
	for rows.Next() {
		item, err := scanChatConversation(rows, true)
		if err != nil {
			return nil, err
		}
		result.Items = append(result.Items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(result.Items) > supportChatListSize {
		result.HasMore = true
		result.Items = result.Items[:supportChatListSize]
	}
	return result, nil
}

// The sidebar shows 99+ at 100, so there is no need to scan every unread row.
func (r *supportChatRepository) CountAdminUnread(ctx context.Context) (int, error) {
	var count int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM (
		SELECT 1 FROM support_chat_conversations AS c
		JOIN support_chat_messages AS m ON m.conversation_id = c.id
		WHERE c.status <> 'closed'
		  AND c.last_visitor_message_id > c.admin_read_through
		  AND m.id > c.admin_read_through
		  AND m.sender = 'visitor'
		LIMIT 100
	) AS unread_messages`).Scan(&count)
	return count, err
}

func (r *supportChatRepository) SendVisitor(ctx context.Context, hash []byte, id int64, message service.SupportChatMessageInput) (*service.SupportChatSendResult, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if id == 0 {
		if _, err := tx.ExecContext(ctx, `INSERT INTO support_chat_conversations (visitor_hash, visitor_expires_at)
            VALUES ($1, NOW() + $2 * INTERVAL '1 day') ON CONFLICT (visitor_hash) DO NOTHING`, hash, service.SupportChatSessionDays); err != nil {
			return nil, err
		}
	}
	var conversationID int64
	var status string
	var expired bool
	err = tx.QueryRowContext(ctx, `SELECT id,status,visitor_expires_at <= NOW() FROM support_chat_conversations
        WHERE visitor_hash = $1 AND ($2 = 0 OR id = $2) FOR UPDATE`, hash, id).Scan(&conversationID, &status, &expired)
	if errors.Is(err, sql.ErrNoRows) || expired {
		return nil, service.ErrSupportChatSession
	}
	if err != nil {
		return nil, err
	}
	if err := addChatMessage(ctx, tx, conversationID, status, service.SupportChatVisitor, nil, message); err != nil {
		return nil, err
	}
	return finishChatSend(ctx, tx, conversationID, message.ClientID, true)
}

// An account can open the same chat from multiple devices. Serialize starts
// on the owner row and require an explicit current closed ID before replacing it.
func (r *supportChatRepository) StartAccount(ctx context.Context, userID, previousID int64) (*service.SupportChatConversation, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	var owner int64
	err = tx.QueryRowContext(ctx, "SELECT id FROM users WHERE id = $1 FOR NO KEY UPDATE", userID).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrSupportChatSession
	}
	if err != nil {
		return nil, err
	}
	conversation, err := scanChatConversation(tx.QueryRowContext(ctx,
		"SELECT "+chatConversationColumns+" FROM support_chat_conversations WHERE "+accountChatLatest+" FOR UPDATE", owner), false)
	if errors.Is(err, sql.ErrNoRows) && previousID != 0 {
		return nil, service.ErrSupportChatNotFound
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if errors.Is(err, sql.ErrNoRows) || (conversation.ID == previousID && conversation.Status == service.SupportChatClosed) {
		conversation, err = scanChatConversation(tx.QueryRowContext(ctx,
			"INSERT INTO support_chat_conversations (account_user_id) VALUES ($1) RETURNING "+chatConversationColumns, owner), false)
		if err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	clearChatStaffFields(&conversation)
	return &conversation, nil
}

func (r *supportChatRepository) SendAccount(ctx context.Context, userID, id int64, message service.SupportChatMessageInput) (*service.SupportChatSendResult, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	var status string
	err = tx.QueryRowContext(ctx, "SELECT status FROM support_chat_conversations WHERE id = $1 AND account_user_id = $2 FOR UPDATE", id, userID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrSupportChatNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := addChatMessage(ctx, tx, id, status, service.SupportChatVisitor, nil, message); err != nil {
		return nil, err
	}
	return finishChatSend(ctx, tx, id, message.ClientID, true)
}

func (r *supportChatRepository) SendAdmin(ctx context.Context, id, adminID int64, message service.SupportChatMessageInput) (*service.SupportChatSendResult, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	state, err := lockSupportChatForAdmin(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if !state.ownedBy(adminID) {
		return nil, service.ErrSupportChatAssignmentConflict
	}
	if state.orphaned {
		return nil, service.ErrSupportChatAccountUnavailable
	}
	if state.expired {
		return nil, service.ErrSupportChatVisitorExpired
	}
	if err := addChatMessage(ctx, tx, id, state.status, service.SupportChatAdmin, adminID, message); err != nil {
		return nil, err
	}
	return finishChatSend(ctx, tx, id, message.ClientID, false)
}

// The caller holds the conversation row lock. Inserts, close and read-state
// changes therefore never reorder the message cursor within a conversation.
func addChatMessage(ctx context.Context, tx *sql.Tx, id int64, status, sender string, adminID any, message service.SupportChatMessageInput) error {
	var existing string
	err := tx.QueryRowContext(ctx, `SELECT content FROM support_chat_messages
        WHERE conversation_id = $1 AND sender = $2 AND client_id = $3`, id, sender, message.ClientID).Scan(&existing)
	if err == nil {
		if existing != message.Content {
			return service.ErrSupportChatInvalid
		}
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if status == service.SupportChatClosed {
		return service.ErrSupportChatClosed
	}
	var messageID int64
	insert := `INSERT INTO support_chat_messages (conversation_id,sender,admin_user_id,client_id,content)
        VALUES ($1,$2,$3,$4,$5) RETURNING id`
	if sender == service.SupportChatAdmin {
		insert = `INSERT INTO support_chat_messages (conversation_id,sender,admin_user_id,client_id,content,admin_author_id,admin_author_username,admin_author_email)
            SELECT $1,$2,u.id,$4,$5,u.id,COALESCE(u.username,''),u.email FROM users AS u WHERE u.id = $3 RETURNING id`
	}
	if err := tx.QueryRowContext(ctx, insert, id, sender, adminID, message.ClientID, message.Content).Scan(&messageID); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE support_chat_conversations SET updated_at = NOW(), latest_message = $2,
        status = CASE WHEN $3 = 'admin' THEN 'active' ELSE status END,
        last_visitor_message_id = CASE WHEN $3 = 'visitor' THEN $4 ELSE last_visitor_message_id END WHERE id = $1`, id, message.Content, sender, messageID)
	return err
}

// Read the saved message in the write transaction, including idempotent retries.
// Customer receipts never select staff account fields.
func finishChatSend(ctx context.Context, tx *sql.Tx, id int64, clientID string, customer bool) (*service.SupportChatSendResult, error) {
	selection := chatAdminSelect
	sender := service.SupportChatAdmin
	query := chatAdminMessagesSelect + " AND m.sender = $2 AND m.client_id = $3"
	if customer {
		selection = "SELECT " + chatConversationColumns + " FROM support_chat_conversations"
		sender = service.SupportChatVisitor
		query = "SELECT m.id,m.sender,m.content,m.created_at FROM support_chat_messages AS m WHERE m.conversation_id = $1 AND m.sender = $2 AND m.client_id = $3"
	}
	conversation, err := scanChatConversation(tx.QueryRowContext(ctx, selection+" WHERE id = $1", id), !customer)
	if err != nil {
		return nil, err
	}
	result := &service.SupportChatSendResult{Conversation: conversation}
	m := &result.Message
	dest := []any{&m.ID, &m.Sender, &m.Content, &m.CreatedAt}
	var authorID sql.NullInt64
	var name, email string
	if !customer {
		dest = append(dest, &authorID, &name, &email)
	}
	if err := tx.QueryRowContext(ctx, query, id, sender, clientID).Scan(dest...); err != nil {
		return nil, err
	}
	if customer {
		clearChatStaffFields(&result.Conversation)
	} else if authorID.Valid {
		m.AdminSender = &service.SupportChatAuthor{ID: authorID.Int64, Username: name, Email: email}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *supportChatRepository) MarkAdminRead(ctx context.Context, id, through, adminID int64) error {
	// A read in flight when a thread is transferred may complete as a no-op.
	_, err := r.db.ExecContext(ctx, `UPDATE support_chat_conversations SET admin_read_through = LEAST($2,last_visitor_message_id)
        WHERE id = $1 AND assignee_admin_id = $3 AND status <> 'closed'
          AND admin_read_through < LEAST($2,last_visitor_message_id)`, id, through, adminID)
	return err
}

func (r *supportChatRepository) CloseAdmin(ctx context.Context, id, adminID int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	state, err := lockSupportChatForAdmin(ctx, tx, id)
	if err != nil {
		return err
	}
	if !state.ownedBy(adminID) {
		return service.ErrSupportChatAssignmentConflict
	}
	if state.status != service.SupportChatClosed {
		if _, err := tx.ExecContext(ctx, `UPDATE support_chat_conversations SET status = 'closed', updated_at = NOW() WHERE id = $1`, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}
