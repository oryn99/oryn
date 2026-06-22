package services

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
	"oryn/internal/audit"
	"oryn/internal/models"
	"oryn/internal/providers"
)

type VerificationService struct {
	db       *sql.DB
	provider providers.IdentityProvider
	audit    *audit.Logger
}

func NewVerificationService(db *sql.DB, provider providers.IdentityProvider, audit *audit.Logger) *VerificationService {
	return &VerificationService{db: db, provider: provider, audit: audit}
}

type CreateVerificationInput struct {
	OrganizationID string
	Type           string
	Country        string
	WalletAddress  string
	FirstName      string
	LastName       string
	IDNumber       string
	IDType         string
}

// Create starts a new verification, calls the provider, and persists state.
func (s *VerificationService) Create(ctx context.Context, input CreateVerificationInput) (*models.Verification, error) {
	id := uuid.NewString()
	now := time.Now().UTC()

	// Persist verification in pending state
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO verifications (id, organization_id, type, country, wallet_address, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, id, input.OrganizationID, input.Type, input.Country, input.WalletAddress, models.StatusPending, now, now)
	if err != nil {
		return nil, fmt.Errorf("verification: insert: %w", err)
	}

	s.audit.Log(ctx, input.OrganizationID, "verification.created", id, map[string]interface{}{
		"type": input.Type, "country": input.Country,
	})

	// Call the provider
	providerReq := providers.VerificationRequest{
		JobID:     id,
		Type:      input.Type,
		Country:   input.Country,
		FirstName: input.FirstName,
		LastName:  input.LastName,
		IDNumber:  input.IDNumber,
		IDType:    input.IDType,
	}

	startResult, err := s.provider.StartVerification(ctx, providerReq)
	if err != nil {
		// Update to failed but don't lose the record
		s.db.ExecContext(ctx, `UPDATE verifications SET status=$1, updated_at=$2 WHERE id=$3`,
			models.StatusFailed, time.Now().UTC(), id)
		s.audit.Log(ctx, input.OrganizationID, "verification.provider_error", id, map[string]interface{}{"error": err.Error()})
		return nil, fmt.Errorf("verification: provider call failed: %w", err)
	}

	// Update with provider job ID and mark as called
	_, err = s.db.ExecContext(ctx, `
		UPDATE verifications SET status=$1, provider_job_id=$2, updated_at=$3 WHERE id=$4
	`, models.StatusProviderCalled, startResult.ProviderJobID, time.Now().UTC(), id)
	if err != nil {
		return nil, fmt.Errorf("verification: update provider job id: %w", err)
	}

	s.audit.Log(ctx, input.OrganizationID, "verification.provider_called", id, map[string]interface{}{
		"provider_job_id": startResult.ProviderJobID,
	})

	// Some providers (e.g. Smile ID ID verification) return final results synchronously.
	if startResult.SyncResult != nil {
		if err := s.finalizeVerification(ctx, id, input.OrganizationID, startResult.SyncResult, "verification.sync_result_received"); err != nil {
			return nil, fmt.Errorf("verification: finalize sync result: %w", err)
		}
	}

	return s.GetByID(ctx, input.OrganizationID, id)
}

// GetByID fetches a single verification scoped to an organization.
func (s *VerificationService) GetByID(ctx context.Context, orgID, id string) (*models.Verification, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, organization_id, type, country, wallet_address, status, provider_job_id, decision, risk_score, created_at, updated_at
		FROM verifications
		WHERE id = $1 AND organization_id = $2
	`, id, orgID)

	v := &models.Verification{}
	var walletAddress, providerJobID sql.NullString
	var decision sql.NullString
	var riskScore sql.NullInt64

	err := row.Scan(&v.ID, &v.OrganizationID, &v.Type, &v.Country,
		&walletAddress, &v.Status, &providerJobID, &decision, &riskScore,
		&v.CreatedAt, &v.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("verification: not found")
	}
	if err != nil {
		return nil, fmt.Errorf("verification: scan: %w", err)
	}

	v.WalletAddress = walletAddress.String
	v.ProviderJobID = providerJobID.String
	if decision.Valid {
		d := models.Decision(decision.String)
		v.Decision = &d
	}
	if riskScore.Valid {
		rs := int(riskScore.Int64)
		v.RiskScore = &rs
	}

	return v, nil
}

// HandleWebhook processes an incoming provider webhook, runs the decision engine,
// and persists the final result.
func (s *VerificationService) HandleWebhook(ctx context.Context, payload []byte, signature string) error {
	// Validate signature first — reject anything unsigned
	if err := s.provider.ValidateWebhookSignature(payload, signature); err != nil {
		return fmt.Errorf("webhook: signature invalid: %w", err)
	}

	result, err := s.provider.ParseWebhookEvent(payload)
	if err != nil {
		return fmt.Errorf("webhook: parse: %w", err)
	}

	// Find the verification by provider job ID
	row := s.db.QueryRowContext(ctx, `
		SELECT id, organization_id FROM verifications WHERE provider_job_id = $1
	`, result.ProviderJobID)

	var verificationID, orgID string
	if err := row.Scan(&verificationID, &orgID); err == sql.ErrNoRows {
		return fmt.Errorf("webhook: no verification found for provider job %s", result.ProviderJobID)
	} else if err != nil {
		return fmt.Errorf("webhook: lookup: %w", err)
	}

	return s.finalizeVerification(ctx, verificationID, orgID, result, "verification.webhook_received")
}

func (s *VerificationService) finalizeVerification(ctx context.Context, verificationID, orgID string, result *providers.ProviderResult, auditEvent string) error {
	s.audit.Log(ctx, orgID, auditEvent, verificationID, map[string]interface{}{
		"provider_job_id": result.ProviderJobID,
		"result_code":     result.ResultCode,
	})

	decision, riskScore := Evaluate(result)

	resultID := uuid.NewString()
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO verification_results (id, verification_id, provider_raw, decision, risk_score)
		VALUES ($1, $2, $3, $4, $5)
	`, resultID, verificationID, result.Raw, string(decision), riskScore)
	if err != nil {
		return fmt.Errorf("verification: insert result: %w", err)
	}

	_, err = s.db.ExecContext(ctx, `
		UPDATE verifications
		SET status=$1, decision=$2, risk_score=$3, updated_at=$4
		WHERE id=$5
	`, models.StatusCompleted, string(decision), riskScore, time.Now().UTC(), verificationID)
	if err != nil {
		return fmt.Errorf("verification: update verification: %w", err)
	}

	s.audit.Log(ctx, orgID, "verification.decision_made", verificationID, map[string]interface{}{
		"decision":   decision,
		"risk_score": riskScore,
	})

	return nil
}
