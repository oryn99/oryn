# Oryn

**Compliance orchestration API for financial applications.**

Oryn connects identity providers, AML systems, and blockchain wallets into a single programmable trust API. Phase 0 proves the core loop: KYC request → Smile ID → decision → audit trail.

## Stack

- Go 1.22 + chi router
- PostgreSQL 15
- Docker + docker-compose
- Smile ID (identity provider)

## Quick Start

```bash
# 1. Clone and configure
cp .env.example .env
# Fill in your Smile ID credentials in .env

# 2. Start everything
docker-compose up --build

# 3. Run migrations (auto-applied via docker-compose volume)
# Or manually:
psql $DATABASE_URL -f migrations/001_init.sql
```

## API Endpoints

| Method | Path | Auth | Description |
|--------|------|------|-------------|
| POST | `/organizations` | None | Create an organization |
| POST | `/apikeys` | None | Generate an API key |
| POST | `/verifications` | Bearer | Start a KYC verification |
| GET | `/verifications/:id` | Bearer | Get verification status |
| POST | `/webhooks/smileid` | HMAC | Receive Smile ID webhook |
| GET | `/audit-events` | Bearer | List audit events |

## Authentication

All protected routes require:

```
Authorization: Bearer oryn_<your_key>
```

API keys are hashed (SHA-256) before storage. The raw key is shown **once** on creation.

## Postman

Import `postman/oryn.postman_collection.json` and run requests 1–6 in order. Collection variables (`org_id`, `api_key`, `verification_id`) are auto-populated by test scripts.

## Architecture

```
Client → Oryn API → IdentityProvider interface → Smile ID adapter
                  ↓
            Decision Engine (rules-based, deterministic)
                  ↓
            Audit Logger (append-only, Postgres)
```

The `IdentityProvider` interface means Smile ID is fully isolated. Swapping to Sumsub or Persona in Phase 2 requires zero changes to business logic.

## Project Structure

```
oryn/
├── cmd/api/main.go              # entrypoint
├── internal/
│   ├── config/                  # env config
│   ├── db/                      # postgres connection
│   ├── providers/               # IdentityProvider interface + Smile ID adapter
│   ├── services/                # verification orchestration + decision engine
│   ├── audit/                   # append-only audit logger
│   └── http/
│       ├── router.go            # route wiring
│       ├── middleware/auth.go   # API key validation + org resolution
│       └── handlers/            # one file per resource
├── migrations/001_init.sql      # full schema
├── postman/                     # importable Postman collection
├── Dockerfile
├── docker-compose.yml
└── .env.example
```

## Decision Engine

Pure rules, no AI, fully deterministic:

| Smile ID Code | Decision | Base Risk Score |
|---------------|----------|-----------------|
| 0810 | `approved` | 15 |
| 0820 / 0822 / 0823 | `rejected` | 85 |
| anything else | `manual_review` | 50 |

Additional signals (liveness, selfie match, document check) adjust the score ±10–15 points.

## Webhook Security

Smile ID webhooks are verified via HMAC-SHA256 using `SMILE_WEBHOOK_SECRET`. Invalid signatures are rejected before any processing.

## Phase Roadmap

- **Phase 0** (this) — KYC orchestration, audit trail, API key auth
- **Phase 1** — KYB, AML screening, compliance policy engine, wallet linking
- **Phase 2** — Multi-provider routing, workflow engine, Stellar transaction monitoring
- **Phase 3** — Identity graph, verifiable credentials, cross-chain compliance
