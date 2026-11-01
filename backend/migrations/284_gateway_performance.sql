-- Request-time display and independent upstream diagnostics. Existing rows
-- intentionally remain NULL; readers apply the historical first-token fallback.
ALTER TABLE usage_logs
    ADD COLUMN IF NOT EXISTS display_first_token_ms INTEGER,
    ADD COLUMN IF NOT EXISTS upstream_internal_ttft_ms INTEGER,
    ADD COLUMN IF NOT EXISTS first_output_ms INTEGER,
    ADD COLUMN IF NOT EXISTS upstream_header_ms INTEGER,
    ADD COLUMN IF NOT EXISTS ttft_display_source VARCHAR(32),
    ADD COLUMN IF NOT EXISTS upstream_ttft_source VARCHAR(64),
    ADD COLUMN IF NOT EXISTS gateway_duration_ms INTEGER;
