-- Keep the balance policy row lockable during chain order allocation and
-- submission, even on installs that have never saved payment settings.
-- An absent value already means enabled; preserve any explicit choice.
INSERT INTO settings (key, value, updated_at)
VALUES ('BALANCE_PAYMENT_DISABLED', 'false', now())
ON CONFLICT (key) DO NOTHING;
