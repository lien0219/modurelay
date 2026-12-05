-- New replies retain their sending identity even after a profile changes or
-- the user is deleted. Do not invent send-time snapshots for historical rows.
ALTER TABLE support_chat_messages
    ADD COLUMN admin_author_id BIGINT,
    ADD COLUMN admin_author_username TEXT,
    ADD COLUMN admin_author_email TEXT;

CREATE INDEX support_chat_latest_admin_reply_idx
    ON support_chat_messages (conversation_id, id DESC) WHERE sender = 'admin';
