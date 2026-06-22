CREATE TABLE IF NOT EXISTS aml_checks (
    id              TEXT PRIMARY KEY,
    organization_id TEXT NOT NULL REFERENCES organizations(id),
    full_name       TEXT NOT NULL,
    country         TEXT NOT NULL,
    dob             TEXT,
    provider_job_id TEXT,
    status          TEXT NOT NULL DEFAULT 'pending',
    decision        TEXT,
    risk_score      INT,
    flags           JSONB,
    provider_raw    TEXT,
    created_at      TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at      TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_aml_org    ON aml_checks(organization_id);
CREATE INDEX IF NOT EXISTS idx_aml_status ON aml_checks(status);
