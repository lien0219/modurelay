-- Keep a row to lock while publishing a checkout order. Explicit admin values
-- override legacy server config; inherit lets existing config keep working.
INSERT INTO settings (key, value, updated_at)
VALUES ('crypto_recharge_enabled', 'inherit', now())
ON CONFLICT (key) DO NOTHING;
