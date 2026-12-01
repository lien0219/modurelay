CREATE TABLE crypto_recharge_okx_scan_progress (
    scope TEXT PRIMARY KEY,
    revision BIGINT NOT NULL CHECK (revision > 0),
    covered_through TIMESTAMPTZ,
    scan_started_at TIMESTAMPTZ,
    scan_cutoff TIMESTAMPTZ,
    cursor_ms BIGINT NOT NULL CHECK (cursor_ms >= 0),
    CHECK ((cursor_ms = 0) = (scan_started_at IS NULL)),
    CHECK (cursor_ms > 0 OR scan_cutoff IS NULL)
);

-- Let older unconfirmed deposits take turns being refreshed without changing
-- the timestamp of the last actual observation from OKX.
ALTER TABLE crypto_recharge_deposits ADD COLUMN state_checked_at TIMESTAMPTZ;
