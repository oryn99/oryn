package services

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
	"oryn/internal/audit"
)

type WalletService struct {
	db    *sql.DB
	audit *audit.Logger
}

func NewWalletService(db *sql.DB, audit *audit.Logger) *WalletService {
	return &WalletService{db: db, audit: audit}
}

type WalletLinkInput struct {
	OrganizationID string
	Address        string
	Network        string
	IdentityID     string // verification ID to link to
}

type Wallet struct {
	ID             string    `json:"id"`
	OrganizationID string    `json:"organization_id"`
	Address        string    `json:"address"`
	Network        string    `json:"network"`
	IdentityID     string    `json:"identity_id,omitempty"`
	Status         string    `json:"status"`
	RiskScore      int       `json:"risk_score"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (s *WalletService) Link(ctx context.Context, input WalletLinkInput) (*Wallet, error) {
	id := uuid.NewString()
	now := time.Now().UTC()

	network := input.Network
	if network == "" {
		network = "stellar"
	}

	// Determine status based on whether an identity is linked
	status := "unverified"
	riskScore := 50
	if input.IdentityID != "" {
		// Check if the linked verification is approved
		var decision sql.NullString
		s.db.QueryRowContext(ctx, `
			SELECT decision FROM verifications WHERE id = $1 AND organization_id = $2
		`, input.IdentityID, input.OrganizationID).Scan(&decision)

		if decision.Valid && decision.String == "approved" {
			status = "verified"
			riskScore = 10
		} else if decision.Valid {
			status = "linked"
			riskScore = 35
		}
	}

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO wallets (id, organization_id, address, network, identity_id, status, risk_score, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)
		ON CONFLICT (organization_id, address)
		DO UPDATE SET identity_id=$5, status=$6, risk_score=$7, updated_at=$8
	`, id, input.OrganizationID, input.Address, network, input.IdentityID, status, riskScore, now)
	if err != nil {
		return nil, fmt.Errorf("wallet: upsert: %w", err)
	}

	s.audit.Log(ctx, input.OrganizationID, "wallet.linked", id, map[string]interface{}{
		"address":     input.Address,
		"network":     network,
		"identity_id": input.IdentityID,
		"status":      status,
	})

	return &Wallet{
		ID:             id,
		OrganizationID: input.OrganizationID,
		Address:        input.Address,
		Network:        network,
		IdentityID:     input.IdentityID,
		Status:         status,
		RiskScore:      riskScore,
		CreatedAt:      now,
		UpdatedAt:      now,
	}, nil
}

func (s *WalletService) GetByAddress(ctx context.Context, orgID, address string) (*Wallet, error) {
	w := &Wallet{}
	var identityID sql.NullString

	err := s.db.QueryRowContext(ctx, `
		SELECT id, organization_id, address, network, identity_id, status, risk_score, created_at, updated_at
		FROM wallets
		WHERE organization_id = $1 AND address = $2
	`, orgID, address).Scan(
		&w.ID, &w.OrganizationID, &w.Address, &w.Network,
		&identityID, &w.Status, &w.RiskScore, &w.CreatedAt, &w.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("wallet: not found")
	}
	if err != nil {
		return nil, fmt.Errorf("wallet: query: %w", err)
	}

	w.IdentityID = identityID.String
	return w, nil
}
