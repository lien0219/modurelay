-- Platform balances and activity amounts have always used the same 1:1 unit.
-- Normalize the old activity currency label without changing any monetary value,
-- configuration version, qualification, inventory or reward identity.
-- The migration runner executes this file in a single transaction. These locks
-- prevent concurrent writes while the two configuration triggers are disabled.
LOCK TABLE activity_lottery_configs, activity_benefit_configs,
    activity_lottery_qualifications, activity_reward_ledger IN ACCESS EXCLUSIVE MODE;

-- Unexpected currencies require an explicit data review instead of relabeling
-- a potentially different monetary unit.
DO $$
BEGIN
    IF EXISTS (
        SELECT currency FROM activity_lottery_configs WHERE currency NOT IN ('CNY', 'USD')
        UNION ALL
        SELECT currency FROM activity_benefit_configs WHERE currency NOT IN ('CNY', 'USD')
        UNION ALL
        SELECT currency FROM activity_lottery_qualifications WHERE currency NOT IN ('CNY', 'USD')
        UNION ALL
        SELECT currency FROM activity_reward_ledger WHERE currency NOT IN ('CNY', 'USD')
    ) THEN
        RAISE EXCEPTION 'unexpected activity currency; review amounts before USD normalization';
    END IF;
END;
$$;

ALTER TABLE activity_lottery_configs DISABLE TRIGGER activity_lottery_configs_immutable;
ALTER TABLE activity_benefit_configs DISABLE TRIGGER activity_benefit_configs_immutable;

UPDATE activity_lottery_configs SET currency = 'USD' WHERE currency = 'CNY';
UPDATE activity_benefit_configs SET currency = 'USD' WHERE currency = 'CNY';
UPDATE activity_lottery_qualifications SET currency = 'USD' WHERE currency = 'CNY';
UPDATE activity_reward_ledger SET currency = 'USD' WHERE currency = 'CNY';

ALTER TABLE activity_lottery_configs ENABLE TRIGGER activity_lottery_configs_immutable;
ALTER TABLE activity_benefit_configs ENABLE TRIGGER activity_benefit_configs_immutable;

ALTER TABLE activity_lottery_configs ALTER COLUMN currency SET DEFAULT 'USD';
ALTER TABLE activity_benefit_configs ALTER COLUMN currency SET DEFAULT 'USD';
ALTER TABLE activity_lottery_qualifications ALTER COLUMN currency SET DEFAULT 'USD';
ALTER TABLE activity_reward_ledger ALTER COLUMN currency SET DEFAULT 'USD';

ALTER TABLE activity_lottery_configs
    DROP CONSTRAINT activity_lottery_configs_currency_check,
    ADD CONSTRAINT activity_lottery_configs_currency_check CHECK (currency = 'USD');
ALTER TABLE activity_benefit_configs
    DROP CONSTRAINT activity_benefit_configs_currency_check,
    ADD CONSTRAINT activity_benefit_configs_currency_check CHECK (currency = 'USD');
ALTER TABLE activity_lottery_qualifications
    ADD CONSTRAINT activity_lottery_qualifications_currency_check CHECK (currency = 'USD');
ALTER TABLE activity_reward_ledger
    ADD CONSTRAINT activity_reward_ledger_currency_check CHECK (currency = 'USD');
