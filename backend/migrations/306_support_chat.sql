-- Live support is separate from the authenticated support-ticket workflow.
CREATE TABLE IF NOT EXISTS support_chat_conversations (
    id BIGSERIAL PRIMARY KEY,
    visitor_hash BYTEA NOT NULL UNIQUE CHECK (octet_length(visitor_hash) = 32),
    status VARCHAR(12) NOT NULL DEFAULT 'waiting' CHECK (status IN ('waiting', 'active', 'closed')),
    last_visitor_message_id BIGINT NOT NULL DEFAULT 0,
    admin_read_through BIGINT NOT NULL DEFAULT 0,
    latest_message VARCHAR(2000) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    visitor_expires_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS support_chat_messages (
    id BIGSERIAL PRIMARY KEY,
    conversation_id BIGINT NOT NULL REFERENCES support_chat_conversations(id) ON DELETE CASCADE,
    sender VARCHAR(12) NOT NULL CHECK (sender IN ('visitor', 'admin')),
    admin_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    client_id UUID NOT NULL,
    content VARCHAR(2000) NOT NULL CHECK (char_length(content) > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (conversation_id, sender, client_id)
);

CREATE INDEX IF NOT EXISTS support_chat_messages_conversation_idx ON support_chat_messages (conversation_id, id DESC);
CREATE INDEX IF NOT EXISTS support_chat_open_updated_idx ON support_chat_conversations (updated_at DESC, id DESC) WHERE status <> 'closed';
CREATE INDEX IF NOT EXISTS support_chat_closed_updated_idx ON support_chat_conversations (updated_at DESC, id DESC) WHERE status = 'closed';
