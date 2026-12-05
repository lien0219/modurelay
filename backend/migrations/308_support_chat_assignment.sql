-- Ownership is independent of a staff member's online presence lease.
ALTER TABLE support_chat_conversations
    ADD COLUMN assignee_admin_id BIGINT REFERENCES users(id) ON DELETE SET NULL;

CREATE INDEX support_chat_assignee_updated_idx ON support_chat_conversations (assignee_admin_id, updated_at DESC, id DESC)
    WHERE assignee_admin_id IS NOT NULL;
