-- A durable admission hold is not a debit. In particular, neither a cache
-- miss, a timeout, nor a restarted gateway authorizes removal of a hold.
CREATE TABLE IF NOT EXISTS billing_balance_reservation_totals (
    user_id BIGINT PRIMARY KEY,
    reserved_usd NUMERIC(28,8) NOT NULL CHECK (reserved_usd >= 0)
);

CREATE TABLE IF NOT EXISTS billing_balance_reservations (
    user_id BIGINT NOT NULL,
    reservation_id UUID NOT NULL,
    amount_usd NUMERIC(28,8) NOT NULL CHECK (amount_usd > 0),
    gateway_request_id TEXT NOT NULL DEFAULT '',
    deferred_api_key_id BIGINT,
    deferred_request_id VARCHAR(255),
    CHECK ((deferred_api_key_id IS NULL) = (deferred_request_id IS NULL)),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, reservation_id),
    FOREIGN KEY (user_id) REFERENCES billing_balance_reservation_totals(user_id)
        DEFERRABLE INITIALLY DEFERRED
);

CREATE INDEX IF NOT EXISTS billing_balance_reservations_age_idx
    ON billing_balance_reservations (created_at);

CREATE INDEX IF NOT EXISTS billing_balance_reservations_deferred_idx
    ON billing_balance_reservations (user_id, deferred_api_key_id, deferred_request_id)
    WHERE deferred_request_id IS NOT NULL;
