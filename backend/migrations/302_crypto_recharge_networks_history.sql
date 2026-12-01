-- Preserve prior snapshots and amounts. Existing chain rows are all USDT/TRC20.
ALTER TABLE crypto_recharge_profiles
    ADD COLUMN networks TEXT[] NOT NULL DEFAULT ARRAY['trc20'],
    ADD CONSTRAINT chain_profile_networks CHECK (
        cardinality(networks) BETWEEN 1 AND 6 AND array_position(networks,NULL) IS NULL AND
        networks <@ ARRAY['trc20','erc20','bep20','polygon','arbitrum','solana'] AND
        (provider <> 'okx' OR networks = ARRAY['trc20'])
    );
ALTER TABLE crypto_recharge_merchant_orders
    ADD COLUMN network TEXT NOT NULL DEFAULT 'trc20' CHECK (network IN ('trc20','erc20','bep20','polygon','arbitrum','solana')),
    ALTER COLUMN pay_units TYPE NUMERIC(38,0);
ALTER TABLE crypto_recharge_merchant_receipts
    ADD COLUMN network TEXT NOT NULL DEFAULT 'trc20' CHECK (network IN ('trc20','erc20','bep20','polygon','arbitrum','solana')),
    ALTER COLUMN gross_units TYPE NUMERIC(38,0),
    ALTER COLUMN net_units TYPE NUMERIC(38,0),
    DROP CONSTRAINT crypto_recharge_merchant_receipts_pkey,
    ADD PRIMARY KEY (network, tx_hash);
ALTER TABLE crypto_recharge_admin_events ADD COLUMN order_id UUID;
CREATE INDEX idx_chain_admin_events_order ON crypto_recharge_admin_events (order_id, created_at DESC,id DESC) WHERE order_id IS NOT NULL;
CREATE INDEX idx_chain_okx_user_history ON crypto_recharge_orders (user_id, created_at DESC,id DESC);
CREATE INDEX idx_chain_merchant_user_history ON crypto_recharge_merchant_orders (user_id, created_at DESC,id DESC);
CREATE INDEX idx_chain_okx_admin_history ON crypto_recharge_orders (created_at DESC,id DESC);
CREATE INDEX idx_chain_merchant_admin_history ON crypto_recharge_merchant_orders (created_at DESC,id DESC);
CREATE INDEX idx_chain_okx_completed ON crypto_recharge_orders (completed_at) WHERE status='completed';
CREATE INDEX idx_chain_merchant_completed ON crypto_recharge_merchant_orders (completed_at) WHERE status='completed';
