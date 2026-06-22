package services

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
	"oryn/internal/audit"
)

type IdentityProfileService struct {
	db    *sql.DB
	audit *audit.Logger
}

func NewIdentityProfileService(db *sql.DB, audit *audit.Logger) *IdentityProfileService {
	return &IdentityProfileService{db: db, audit: audit}
}

type IdentityProfile struct {
	ID             string    `json:"id"`
	OrganizationID string    `json:"organization_id"`
	ExternalID     string    `json:"external_id"`
	KYCStatus      string    `json:"kyc_status"`
	KYCScore       *int      `json:"kyc_score,omitempty"`
	AMLStatus      string    `json:"aml_status"`
	AMLScore       *int      `json:"aml_score,omitempty"`
	KYBStatus      string    `json:"kyb_status"`
	KYBScore       *int      `json:"kyb_score,omitempty"`
	WalletAddress  string    `json:"wallet_address,omitempty"`
	CompositeScore *int      `json:"composite_score,omitempty"`
	RiskLevel      string    `json:"risk_level"`
	Allowed        bool      `json:"allowed"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (s *IdentityProfileService) Upsert(ctx context.Context, orgID, externalID string) (*IdentityProfile, error) {
	id := uuid.NewString()
	now := time.Now().UTC()

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO identity_profiles (id, organization_id, external_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $4)
		ON CONFLICT (organization_id, external_id) DO NOTHING
	`, id, orgID, externalID, now)
	if err != nil {
		return nil, fmt.Errorf("profile: upsert: %w", err)
	}

	return s.Get(ctx, orgID, externalID)
}

func (s *IdentityProfileService) Get(ctx context.Context, orgID, externalID string) (*IdentityProfile, error) {
	p := &IdentityProfile{}
	var kycScore, amlScore, kybScore, compositeScore sql.NullInt64
	var walletAddress sql.NullString

	err := s.db.QueryRowContext(ctx, `
		SELECT id, organization_id, external_id,
		       kyc_status, kyc_score, aml_status, aml_score,
		       kyb_status, kyb_score, wallet_address,
		       composite_score, risk_level, allowed, created_at, updated_at
		FROM identity_profiles
		WHERE organization_id = $1 AND external_id = $2
	`, orgID, externalID).Scan(
		&p.ID, &p.OrganizationID, &p.ExternalID,
		&p.KYCStatus, &kycScore, &p.AMLStatus, &amlScore,
		&p.KYBStatus, &kybScore, &walletAddress,
		&compositeScore, &p.RiskLevel, &p.Allowed,
		&p.CreatedAt, &p.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("profile: not found")
	}
	if err != nil {
		return nil, fmt.Errorf("profile: query: %w", err)
	}

	if kycScore.Valid { v := int(kycScore.Int64); p.KYCScore = &v }
	if amlScore.Valid { v := int(amlScore.Int64); p.AMLScore = &v }
	if kybScore.Valid { v := int(kybScore.Int64); p.KYBScore = &v }
	if compositeScore.Valid { v := int(compositeScore.Int64); p.CompositeScore = &v }
	p.WalletAddress = walletAddress.String

	return p, nil
}

func (s *IdentityProfileService) UpdateKYC(ctx context.Context, orgID, externalID, status string, score int) error {
	return s.updateAndRecompute(ctx, orgID, externalID, "kyc_status", "kyc_score", status, score)
}

func (s *IdentityProfileService) UpdateAML(ctx context.Context, orgID, externalID, status string, score int) error {
	return s.updateAndRecompute(ctx, orgID, externalID, "aml_status", "aml_score", status, score)
}

func (s *IdentityProfileService) UpdateKYB(ctx context.Context, orgID, externalID, status string, score int) error {
	return s.updateAndRecompute(ctx, orgID, externalID, "kyb_status", "kyb_score", status, score)
}

func (s *IdentityProfileService) updateAndRecompute(ctx context.Context, orgID, externalID, statusCol, scoreCol, status string, score int) error {
	_, err := s.db.ExecContext(ctx, fmt.Sprintf(`
		UPDATE identity_profiles
		SET %s=$1, %s=$2, updated_at=$3
		WHERE organization_id=$4 AND external_id=$5
	`, statusCol, scoreCol), status, score, time.Now().UTC(), orgID, externalID)
	if err != nil {
		return fmt.Errorf("profile: update %s: %w", statusCol, err)
	}

	return s.recomputeComposite(ctx, orgID, externalID)
}

func (s *IdentityProfileService) recomputeComposite(ctx context.Context, orgID, externalID string) error {
	p, err := s.Get(ctx, orgID, externalID)
	if err != nil {
		return err
	}

	signals := RiskSignals{
		KYCScore: p.KYCScore,
		AMLScore: p.AMLScore,
		KYBScore: p.KYBScore,
	}
	composite := ComputeCompositeRisk(signals)

	// Determine if user is allowed to transact
	allowed := composite.Score <= 30 &&
		p.KYCStatus == "approved" &&
		(p.AMLStatus == "pass" || p.AMLStatus == "none")

	_, err = s.db.ExecContext(ctx, `
		UPDATE identity_profiles
		SET composite_score=$1, risk_level=$2, allowed=$3, updated_at=$4
		WHERE organization_id=$5 AND external_id=$6
	`, composite.Score, composite.Level, allowed, time.Now().UTC(), orgID, externalID)

	if err == nil {
		s.audit.Log(ctx, orgID, "profile.recomputed", externalID, map[string]interface{}{
			"composite_score": composite.Score,
			"risk_level":      composite.Level,
			"allowed":         allowed,
		})
	}

	return err
}
