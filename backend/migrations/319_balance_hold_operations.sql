-- Append-only request-level provider statements. A match cannot issue a release.
-- Keep contradicting reports: never let a later "unbilled" replace a charge.
CREATE TABLE billing_hold_provider_evidence (
    account_id text NOT NULL CHECK(account_id ~ '^[1-9][0-9]{0,18}$'),
    upstream_request_id text NOT NULL CHECK(length(upstream_request_id) BETWEEN 1 AND 255),
    verdict text NOT NULL CHECK(verdict IN ('billed','unbilled')),
    evidence_ref text NOT NULL CHECK(length(evidence_ref) BETWEEN 3 AND 128),
    imported_at timestamptz NOT NULL DEFAULT now(),
    db_actor text NOT NULL DEFAULT session_user,
    PRIMARY KEY(account_id,upstream_request_id,evidence_ref,verdict)
);

-- A single shared sample, not one full scan per scraper/pod.
CREATE TABLE billing_hold_patrol (
    singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
    sampled_at timestamptz,
    sample jsonb
);
INSERT INTO billing_hold_patrol DEFAULT VALUES;

-- Only terminal proof rows can be moved. Manual audit identities, including
-- globally unique references, remain online; receipts are preserved in full.
CREATE TABLE billing_hold_proof_archive (
    LIKE billing_balance_release_proofs INCLUDING DEFAULTS INCLUDING CONSTRAINTS,
    archived_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY(user_id,reservation_id), CHECK(completed_at IS NOT NULL)
);
CREATE TABLE billing_hold_review_archive (
    user_id bigint NOT NULL, reservation_id uuid NOT NULL,
    receipt jsonb NOT NULL, archived_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY(user_id,reservation_id)
);
