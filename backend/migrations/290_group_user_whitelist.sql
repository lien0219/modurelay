-- Independent invocation authorization. No existing group type, visibility,
-- account binding, subscription, or billing column is changed. Missing settings
-- mean disabled for every historical, newly created, and duplicated group.
CREATE TABLE IF NOT EXISTS group_user_whitelist_settings (
    group_id BIGINT PRIMARY KEY REFERENCES groups(id) ON DELETE CASCADE,
    whitelist_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    revision BIGINT NOT NULL DEFAULT 1 CHECK (revision > 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by BIGINT REFERENCES users(id) ON DELETE SET NULL
);

CREATE TABLE IF NOT EXISTS group_user_whitelist_members (
    group_id BIGINT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    PRIMARY KEY (group_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_group_user_whitelist_members_user
    ON group_user_whitelist_members(user_id);

-- A commit-ordered revision, rather than a sequence: rolled-back writes must
-- never make a newer snapshot look older, or acknowledge uncommitted policies.
-- This row is touched only by control-plane changes, never by API usage/billing.
CREATE TABLE IF NOT EXISTS group_user_whitelist_revision (
    id SMALLINT PRIMARY KEY CHECK (id = 1),
    revision BIGINT NOT NULL DEFAULT 0 CHECK (revision >= 0)
);
INSERT INTO group_user_whitelist_revision(id, revision)
VALUES (1, 0) ON CONFLICT (id) DO NOTHING;

CREATE OR REPLACE FUNCTION bump_group_user_whitelist_revision()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    UPDATE group_user_whitelist_revision SET revision = revision + 1 WHERE id = 1;
    RETURN NULL;
END;
$$;

DROP TRIGGER IF EXISTS trg_group_user_whitelist_settings_revision ON group_user_whitelist_settings;
CREATE TRIGGER trg_group_user_whitelist_settings_revision
AFTER INSERT OR UPDATE OR DELETE ON group_user_whitelist_settings
FOR EACH STATEMENT EXECUTE FUNCTION bump_group_user_whitelist_revision();

DROP TRIGGER IF EXISTS trg_group_user_whitelist_members_revision ON group_user_whitelist_members;
CREATE TRIGGER trg_group_user_whitelist_members_revision
AFTER INSERT OR UPDATE OR DELETE ON group_user_whitelist_members
FOR EACH STATEMENT EXECUTE FUNCTION bump_group_user_whitelist_revision();

DROP TRIGGER IF EXISTS trg_group_user_whitelist_groups_revision ON groups;
CREATE TRIGGER trg_group_user_whitelist_groups_revision
AFTER INSERT OR DELETE OR UPDATE OF status, deleted_at ON groups
FOR EACH STATEMENT EXECUTE FUNCTION bump_group_user_whitelist_revision();

-- Email changes intentionally do not affect authorization: membership uses IDs.
-- Balance/quota/timestamps are deliberately excluded from this trigger.
DROP TRIGGER IF EXISTS trg_group_user_whitelist_users_revision ON users;
CREATE TRIGGER trg_group_user_whitelist_users_revision
AFTER DELETE OR UPDATE OF status, deleted_at ON users
FOR EACH STATEMENT EXECUTE FUNCTION bump_group_user_whitelist_revision();

CREATE OR REPLACE FUNCTION remove_deleted_user_whitelist_memberships()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM group_user_whitelist_members WHERE user_id = NEW.id;
    RETURN NEW;
END;
$$;
DROP TRIGGER IF EXISTS trg_group_user_whitelist_user_soft_delete ON users;
CREATE TRIGGER trg_group_user_whitelist_user_soft_delete
AFTER UPDATE OF deleted_at ON users
FOR EACH ROW WHEN (OLD.deleted_at IS NULL AND NEW.deleted_at IS NOT NULL)
EXECUTE FUNCTION remove_deleted_user_whitelist_memberships();
