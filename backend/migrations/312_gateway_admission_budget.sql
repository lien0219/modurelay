-- Capacity is not money and these grants are not request/connection counts.
-- Grants intentionally have no TTL: an old process may still be serving SSE.
CREATE TABLE gateway_admission_policy (
    singleton BOOLEAN PRIMARY KEY DEFAULT true CHECK (singleton),
    site_regular_limit INTEGER NOT NULL CHECK (site_regular_limit >= 2),
    site_reserved_limit INTEGER NOT NULL CHECK (site_reserved_limit >= 0),
    reserved_user_id BIGINT NOT NULL CHECK (reserved_user_id >= 0),
    CHECK ((site_reserved_limit = 0) = (reserved_user_id = 0))
);

CREATE TABLE gateway_admission_grants (
    grant_id UUID PRIMARY KEY,
    owner_label VARCHAR(128) NOT NULL,
    regular_slots INTEGER NOT NULL CHECK (regular_slots >= 2),
    reserved_slots INTEGER NOT NULL CHECK (reserved_slots >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
