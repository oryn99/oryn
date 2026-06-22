-- Identity State Machine
CREATE TABLE IF NOT EXISTS identity_profiles (
    id              TEXT PRIMARY KEY,
    organization_id TEXT NOT NULL REFERENCES organizations(id),
    external_id     TEXT NOT NULL, -- customer's own user ID
    kyc_status      TEXT DEFAULT 'none',
    kyc_score       INT,
    aml_status      TEXT DEFAULT 'none',
    aml_score       INT,
    kyb_status      TEXT DEFAULT 'none',
    kyb_score       INT,
    wallet_address  TEXT,
    composite_score INT,
    risk_level      TEXT DEFAULT 'unknown',
    allowed         BOOLEAN DEFAULT FALSE,
    created_at      TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at      TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    UNIQUE(organization_id, external_id)
);
CREATE INDEX IF NOT EXISTS idx_profiles_org        ON identity_profiles(organization_id);
CREATE INDEX IF NOT EXISTS idx_profiles_external   ON identity_profiles(external_id);
CREATE INDEX IF NOT EXISTS idx_profiles_allowed    ON identity_profiles(allowed);

-- Workflow Definitions
CREATE TABLE IF NOT EXISTS workflows (
    id              TEXT PRIMARY KEY,
    organization_id TEXT NOT NULL REFERENCES organizations(id),
    name            TEXT NOT NULL,
    steps           JSONB NOT NULL,
    enabled         BOOLEAN DEFAULT TRUE,
    created_at      TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_workflows_org ON workflows(organization_id);

-- Workflow Executions
CREATE TABLE IF NOT EXISTS workflow_executions (
    id              TEXT PRIMARY KEY,
    organization_id TEXT NOT NULL REFERENCES organizations(id),
    workflow_id     TEXT NOT NULL REFERENCES workflows(id),
    external_id     TEXT NOT NULL,
    status          TEXT NOT NULL DEFAULT 'running',
    current_step    INT DEFAULT 0,
    results         JSONB DEFAULT '[]',
    final_decision  TEXT,
    created_at      TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at      TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_executions_org ON workflow_executions(organization_id);

-- Provider Registry (multi-provider routing)
CREATE TABLE IF NOT EXISTS provider_routes (
    id              TEXT PRIMARY KEY,
    organization_id TEXT NOT NULL REFERENCES organizations(id),
    country         TEXT NOT NULL,
    provider        TEXT NOT NULL, -- 'smileid', 'sumsub', 'persona'
    priority        INT DEFAULT 1,
    enabled         BOOLEAN DEFAULT TRUE,
    created_at      TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_routes_org     ON provider_routes(organization_id);
CREATE INDEX IF NOT EXISTS idx_routes_country ON provider_routes(country);

-- Stellar Transaction Monitoring
CREATE TABLE IF NOT EXISTS transaction_monitors (
    id              TEXT PRIMARY KEY,
    organization_id TEXT NOT NULL REFERENCES organizations(id),
    wallet_address  TEXT NOT NULL,
    network         TEXT DEFAULT 'stellar',
    enabled         BOOLEAN DEFAULT TRUE,
    created_at      TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS flagged_transactions (
    id              TEXT PRIMARY KEY,
    organization_id TEXT NOT NULL REFERENCES organizations(id),
    wallet_address  TEXT NOT NULL,
    tx_hash         TEXT,
    amount          TEXT,
    asset           TEXT,
    flag_reason     TEXT NOT NULL,
    risk_score      INT DEFAULT 50,
    status          TEXT DEFAULT 'flagged',
    created_at      TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_flagged_org    ON flagged_transactions(organization_id);
CREATE INDEX IF NOT EXISTS idx_flagged_wallet ON flagged_transactions(wallet_address);
