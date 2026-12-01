-- Independent chain checkout. Do not reinterpret any historical OKX rows or
-- modify the checksums of 299/300. NULL profile_id is the original OKX lane.
CREATE TABLE crypto_recharge_profiles (
    id UUID PRIMARY KEY,
    provider TEXT NOT NULL CHECK (provider IN ('coinpayments', 'okx')),
    name TEXT NOT NULL,
    region TEXT NOT NULL,
    sealed TEXT NOT NULL,
    pilot_users BIGINT[] NOT NULL,
    min_cents BIGINT NOT NULL CHECK (min_cents > 0),
    max_cents BIGINT NOT NULL CHECK (max_cents >= min_cents),
    daily_cents BIGINT NOT NULL CHECK (daily_cents >= max_cents),
    webhook_origin TEXT NOT NULL DEFAULT '',
    checked_at TIMESTAMPTZ,
    healthy BOOLEAN NOT NULL DEFAULT FALSE,
    min_units BIGINT NOT NULL DEFAULT 0 CHECK (min_units >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE crypto_recharge_admission (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    profile_id UUID REFERENCES crypto_recharge_profiles(id),
    mode TEXT NOT NULL DEFAULT 'off' CHECK (mode IN ('off', 'pilot', 'public')),
    CHECK (mode = 'off' OR profile_id IS NOT NULL)
);
INSERT INTO crypto_recharge_admission (id) VALUES (1);

ALTER TABLE crypto_recharge_orders ADD COLUMN profile_id UUID REFERENCES crypto_recharge_profiles(id);
CREATE INDEX idx_crypto_recharge_orders_profile ON crypto_recharge_orders (profile_id, status);

CREATE TABLE crypto_recharge_merchant_orders (
    id UUID PRIMARY KEY,
    user_id BIGINT NOT NULL,
    request_id UUID NOT NULL,
    quote_id TEXT NOT NULL,
    profile_id UUID NOT NULL REFERENCES crypto_recharge_profiles(id),
    invoice_id UUID,
    amount_cny_cents BIGINT NOT NULL CHECK (amount_cny_cents > 0),
    payable_cny_cents BIGINT NOT NULL CHECK (payable_cny_cents > 0),
    credit_cents BIGINT NOT NULL CHECK (credit_cents > 0),
    pay_units BIGINT NOT NULL DEFAULT 0 CHECK (pay_units >= 0),
    estimate_units BIGINT NOT NULL CHECK (estimate_units > 0),
    rate NUMERIC NOT NULL CHECK (rate > 0),
    rate_updated_at TIMESTAMPTZ NOT NULL,
    address TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL CHECK (status IN ('preparing','pending','confirming','completed','expired','needs_review')),
    review_reason TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL CHECK (expires_at > created_at),
    submitted_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    next_check TIMESTAMPTZ,
    failures INTEGER NOT NULL DEFAULT 0 CHECK (failures >= 0),
    UNIQUE (user_id, request_id),
    UNIQUE (profile_id, invoice_id),
    CHECK ((status = 'completed') = (completed_at IS NOT NULL)),
    CHECK (address = '' OR (invoice_id IS NOT NULL AND pay_units > 0))
);
CREATE UNIQUE INDEX idx_crypto_merchant_address ON crypto_recharge_merchant_orders (address) WHERE address <> '';
CREATE INDEX idx_crypto_merchant_user ON crypto_recharge_merchant_orders (user_id, created_at DESC);
CREATE INDEX idx_crypto_merchant_ready ON crypto_recharge_merchant_orders (next_check) WHERE next_check IS NOT NULL;
CREATE INDEX idx_crypto_merchant_created ON crypto_recharge_merchant_orders (created_at);

-- A payout notification, including repeated delivery, cannot claim another credit.
CREATE TABLE crypto_recharge_merchant_receipts (
    tx_hash TEXT PRIMARY KEY,
    order_id UUID NOT NULL UNIQUE REFERENCES crypto_recharge_merchant_orders(id),
    gross_units BIGINT NOT NULL CHECK (gross_units > 0),
    net_units BIGINT NOT NULL CHECK (net_units > 0 AND net_units <= gross_units),
    received_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_chain_okx_tx_hash ON crypto_recharge_deposits (lower(tx_id));

-- Signed provider callbacks act only as deduplicated polling hints.
CREATE TABLE crypto_recharge_merchant_wakes (
    profile_id UUID NOT NULL REFERENCES crypto_recharge_profiles(id),
    digest BYTEA NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (profile_id, digest)
);
CREATE INDEX idx_chain_merchant_wakes_at ON crypto_recharge_merchant_wakes (received_at);

CREATE TABLE crypto_recharge_credit_outbox (
    order_id UUID PRIMARY KEY REFERENCES crypto_recharge_merchant_orders(id),
    user_id BIGINT NOT NULL,
    next_try TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE crypto_recharge_admin_events (
    id BIGSERIAL PRIMARY KEY,
    profile_id UUID REFERENCES crypto_recharge_profiles(id),
    user_id BIGINT NOT NULL,
    action TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
