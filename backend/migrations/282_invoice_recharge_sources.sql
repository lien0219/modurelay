-- Match independent redemptions against every payment lifecycle without a full
-- payment-order scan per code. Existing invoice amount_cents remain CNY cents;
-- platform wallet units map to these amounts 1:1 without rewriting old records.
CREATE INDEX IF NOT EXISTS idx_payment_orders_recharge_code
    ON payment_orders (recharge_code)
    WHERE recharge_code <> '';
