-- Match even when the Ops trace is missing or a billing command used a forced key.
CREATE INDEX CONCURRENTLY IF NOT EXISTS billing_hold_intent_reservation_idx
 ON ops_billing_intents ((NULLIF(payload->>'BalanceReservationID','')))
 WHERE NULLIF(payload->>'BalanceReservationID','') IS NOT NULL;
CREATE INDEX CONCURRENTLY IF NOT EXISTS billing_hold_intent_review_idx
 ON ops_billing_intents ((payload#>>'{ReviewHold,id}'))
 WHERE (payload#>>'{ReviewHold,id}') IS NOT NULL;
CREATE INDEX CONCURRENTLY IF NOT EXISTS billing_hold_origin_client_idx
 ON billing_balance_reservations (user_id,(hold_origin->>'client'))
 WHERE hold_origin->>'client' IS NOT NULL;
CREATE INDEX CONCURRENTLY IF NOT EXISTS billing_hold_gateway_idx
 ON billing_balance_reservations (user_id,gateway_request_id);
