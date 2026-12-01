-- Separate from payment_orders: amounts use integer cents and USDT micro-units.
-- Deposit addresses are never reissued, including after cancellation/expiry.
CREATE TABLE IF NOT EXISTS crypto_recharge_deposits (
    deposit_id TEXT PRIMARY KEY,
    address TEXT NOT NULL,
    tx_id TEXT NOT NULL,
    amount_units BIGINT NOT NULL CHECK (amount_units >= 0),
    provider_state TEXT NOT NULL,
    received_at TIMESTAMPTZ NOT NULL,
    observed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_crypto_recharge_deposits_address ON crypto_recharge_deposits (address, received_at);

CREATE TABLE IF NOT EXISTS crypto_recharge_orders (
    id UUID PRIMARY KEY,
    user_id BIGINT NOT NULL,
    request_id UUID NOT NULL,
    quote_id TEXT NOT NULL,
    amount_cny_cents BIGINT NOT NULL CHECK (amount_cny_cents > 0),
    payable_cny_cents BIGINT NOT NULL CHECK (payable_cny_cents > 0),
    credit_cents BIGINT NOT NULL CHECK (credit_cents > 0),
    pay_units BIGINT NOT NULL CHECK (pay_units > 0),
    rate NUMERIC NOT NULL CHECK (rate > 0),
    rate_updated_at TIMESTAMPTZ NOT NULL,
    address TEXT NOT NULL UNIQUE,
    status TEXT NOT NULL CHECK (status IN ('pending', 'confirming', 'completed', 'expired', 'needs_review')),
    review_reason TEXT NOT NULL DEFAULT '',
    paid_deposit_id TEXT UNIQUE REFERENCES crypto_recharge_deposits(deposit_id),
    created_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL CHECK (expires_at > created_at),
    completed_at TIMESTAMPTZ,
    UNIQUE (user_id, request_id),
    CHECK ((status = 'completed') = (completed_at IS NOT NULL AND paid_deposit_id IS NOT NULL))
);
CREATE INDEX IF NOT EXISTS idx_crypto_recharge_orders_user ON crypto_recharge_orders (user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS crypto_recharge_runtime (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    rate NUMERIC CHECK (rate > 0),
    rate_updated_at TIMESTAMPTZ,
    rate_requested_at TIMESTAMPTZ,
    verified_pool TEXT NOT NULL DEFAULT '',
    min_deposit_units BIGINT NOT NULL DEFAULT 0 CHECK (min_deposit_units >= 0),
    checked_at TIMESTAMPTZ
);
INSERT INTO crypto_recharge_runtime (id) VALUES (1) ON CONFLICT (id) DO NOTHING;
