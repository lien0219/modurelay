-- Signed-in chats have their own owner and never adopt an anonymous Cookie.
-- A deleted user's conversation remains in staff history but is no longer addressable.
ALTER TABLE support_chat_conversations
    ALTER COLUMN visitor_hash DROP NOT NULL,
    ALTER COLUMN visitor_expires_at DROP NOT NULL,
    ADD COLUMN account_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    ADD CONSTRAINT support_chat_conversation_identity_check CHECK (
        (visitor_hash IS NULL AND visitor_expires_at IS NULL) OR
        (visitor_hash IS NOT NULL AND visitor_expires_at IS NOT NULL AND account_user_id IS NULL)
    );

CREATE INDEX support_chat_account_history_idx ON support_chat_conversations (account_user_id, id DESC)
    WHERE account_user_id IS NOT NULL;
CREATE UNIQUE INDEX support_chat_one_open_account_idx ON support_chat_conversations (account_user_id)
    WHERE account_user_id IS NOT NULL AND status <> 'closed';
