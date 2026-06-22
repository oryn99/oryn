-- Oryn v0 — initial schema
-- Run with: psql $DATABASE_URL -f migrations/001_init.sql

CREATE TABLE IF NOT EXISTS organizations (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    created_at  TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS api_keys (
    id              TEXT PRIMARY KEY,
    organization_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    key_hash        TEXT NOT NULL UNIQUE,
    key_prefix      TEXT NOT NULL,
    created_at      TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_api_keys_hash ON api_keys(key_hash);
CREATE INDEX IF NOT EXISTS idx_api_keys_org  ON api_keys(organization_id);

CREATE TABLE IF NOT EXISTS verifications (
    id              TEXT PRIMARY KEY,
    organization_id TEXT NOT NULL REFERENCES organizations(id),
    type            TEXT NOT NULL DEFAULT 'kyc',
    country         TEXT NOT NULL,
    wallet_address  TEXT,
    status          TEXT NOT NULL DEFAULT 'pending',
    provider_job_id TEXT,
    decision        TEXT,
    risk_score      INT,
    created_at      TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at      TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_verifications_org        ON verifications(organization_id);
CREATE INDEX IF NOT EXISTS idx_verifications_provider   ON verifications(provider_job_id);
CREATE INDEX IF NOT EXISTS idx_verifications_status     ON verifications(status);

CREATE TABLE IF NOT EXISTS verification_results (
    id              TEXT PRIMARY KEY,
    verification_id TEXT NOT NULL REFERENCES verifications(id),
    provider_raw    TEXT,
    decision        TEXT NOT NULL,
    risk_score      INT NOT NULL DEFAULT 0,
    created_at      TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS audit_events (
    id              TEXT NOT NULL,
    organization_id TEXT NOT NULL,
    event_type      TEXT NOT NULL,
    resource_id     TEXT NOT NULL,
    payload         JSONB,
    created_at      TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

-- audit_events is append-only — no primary key constraint to allow high-volume inserts
CREATE INDEX IF NOT EXISTS idx_audit_org        ON audit_events(organization_id);
CREATE INDEX IF NOT EXISTS idx_audit_resource   ON audit_events(resource_id);
CREATE INDEX IF NOT EXISTS idx_audit_event_type ON audit_events(event_type);
CREATE INDEX IF NOT EXISTS idx_audit_created    ON audit_events(created_at DESC);
