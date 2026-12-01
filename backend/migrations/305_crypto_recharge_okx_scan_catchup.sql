-- Track head catch-up and the last full overlapping scan independently.
ALTER TABLE crypto_recharge_okx_scan_progress
    ADD COLUMN catchup_pending BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN overlap_through TIMESTAMPTZ;

-- Retain the previously verified range when upgrading existing progress.
UPDATE crypto_recharge_okx_scan_progress SET overlap_through = covered_through;
