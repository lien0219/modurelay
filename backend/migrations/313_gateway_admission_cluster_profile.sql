-- A protected cluster stays pinned after its last Pod drains. On compatible
-- binaries, missing or stale configuration must not reopen unprotected entry.
ALTER TABLE gateway_admission_policy
    ADD COLUMN require_cluster_profile BOOLEAN NOT NULL DEFAULT FALSE;
