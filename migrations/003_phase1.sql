-- Compliance Policies
CREATE TABLE IF NOT EXISTS policies (
    id              TEXT PRIMARY KEY,
    organization_id TEXT NOT NULL REFERENCES organizations(id),
    name            TEXT NOT NULL,
    country         TEXT,
    id_type         TEXT,
    amount_gt       INT,
    action          TEXT NOT NULL,
    enabled         BOOLEAN DEFAULT TRUE,
    created_at      TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_policies_org ON policies(organization_id);

-- KYB (Business Verification)
CREATE TABLE IF NOT EXISTS kyb_checks (
    id                  TEXT PRIMARY KEY,
    organization_id     TEXT NOT NULL REFERENCES organizations(id),
    business_name       TEXT NOT NULL,
    country             TEXT NOT NULL,
    registration_number TEXT NOT NULL,
    status              TEXT NOT NULL DEFAULT 'pending',
    decision            TEXT,
    risk_score          INT,
    provider_job_id     TEXT,
    provider_raw        TEXT,
    created_at          TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at          TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_kyb_org ON kyb_checks(organization_id);

-- Wallet Linking
CREATE TABLE IF NOT EXISTS wallets (
    id              TEXT PRIMARY KEY,
    organization_id TEXT NOT NULL REFERENCES organizations(id),
    address         TEXT NOT NULL,
    network         TEXT NOT NULL DEFAULT 'stellar',
    identity_id     TEXT,
    status          TEXT NOT NULL DEFAULT 'unverified',
    risk_score      INT DEFAULT 0,
    created_at      TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at      TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    UNIQUE(organization_id, address)
);
CREATE INDEX IF NOT EXISTS idx_wallets_org     ON wallets(organization_id);
CREATE INDEX IF NOT EXISTS idx_wallets_address ON wallets(address);

-- Usage Metering
CREATE TABLE IF NOT EXISTS usage_events (
    id              TEXT PRIMARY KEY,
    organization_id TEXT NOT NULL REFERENCES organizations(id),
    event_type      TEXT NOT NULL,
    resource_id     TEXT,
    created_at      TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_usage_org  ON usage_events(organization_id);
CREATE INDEX IF NOT EXISTS idx_usage_type ON usage_events(event_type);
CREATE INDEX IF NOT EXISTS idx_usage_date ON usage_events(created_at);
