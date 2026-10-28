-- 0003_accounts_and_kyc.sql
-- Add years_experience and verified_at to worker_profiles, and create kyc_verifications table.

ALTER TABLE worker_profiles ADD COLUMN IF NOT EXISTS years_experience SMALLINT CHECK (years_experience >= 0 AND years_experience <= 60);

ALTER TABLE worker_profiles ADD COLUMN IF NOT EXISTS verified_at TIMESTAMPTZ NULL;

CREATE TABLE IF NOT EXISTS kyc_verifications (
    id           BIGSERIAL PRIMARY KEY,
    user_id      BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider     VARCHAR(50) NOT NULL,
    provider_ref VARCHAR(255) NOT NULL UNIQUE,
    status       VARCHAR(20) NOT NULL CHECK (status IN ('pending', 'verified', 'rejected', 'error', 'expired')),
    reason_code  VARCHAR(50) NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at TIMESTAMPTZ NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_kyc_verifications_user_pending
    ON kyc_verifications (user_id) WHERE status = 'pending';
