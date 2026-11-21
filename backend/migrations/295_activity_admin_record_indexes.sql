-- Support bounded newest-first admin event pages without changing event history.
CREATE INDEX IF NOT EXISTS activity_lottery_draws_admin_time_idx
    ON activity_lottery_draws(created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS activity_lottery_draws_admin_activity_time_idx
    ON activity_lottery_draws(activity_id, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS activity_benefit_claims_admin_time_idx
    ON activity_benefit_claims(created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS activity_benefit_claims_admin_activity_time_idx
    ON activity_benefit_claims(activity_id, created_at DESC, id DESC);
