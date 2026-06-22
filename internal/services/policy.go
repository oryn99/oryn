package services

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
	"oryn/internal/audit"
)

type PolicyService struct {
	db    *sql.DB
	audit *audit.Logger
}

func NewPolicyService(db *sql.DB, audit *audit.Logger) *PolicyService {
	return &PolicyService{db: db, audit: audit}
}

type Policy struct {
	ID             string    `json:"id"`
	OrganizationID string    `json:"organization_id"`
	Name           string    `json:"name"`
	Country        string    `json:"country,omitempty"`
	IDType         string    `json:"id_type,omitempty"`
	AmountGt       int       `json:"amount_gt,omitempty"`
	Action         string    `json:"action"`
	Enabled        bool      `json:"enabled"`
	CreatedAt      time.Time `json:"created_at"`
}

type CreatePolicyInput struct {
	OrganizationID string
	Name           string
	Country        string
	IDType         string
	AmountGt       int
	Action         string
}

func (s *PolicyService) Create(ctx context.Context, input CreatePolicyInput) (*Policy, error) {
	id := uuid.NewString()
	now := time.Now().UTC()

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO policies (id, organization_id, name, country, id_type, amount_gt, action, enabled, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, true, $8)
	`, id, input.OrganizationID, input.Name, input.Country, input.IDType, input.AmountGt, input.Action, now)
	if err != nil {
		return nil, fmt.Errorf("policy: insert: %w", err)
	}

	s.audit.Log(ctx, input.OrganizationID, "policy.created", id, map[string]interface{}{
		"name":   input.Name,
		"action": input.Action,
	})

	return &Policy{
		ID:             id,
		OrganizationID: input.OrganizationID,
		Name:           input.Name,
		Country:        input.Country,
		IDType:         input.IDType,
		AmountGt:       input.AmountGt,
		Action:         input.Action,
		Enabled:        true,
		CreatedAt:      now,
	}, nil
}

func (s *PolicyService) List(ctx context.Context, orgID string) ([]Policy, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, organization_id, name, COALESCE(country,''), COALESCE(id_type,''),
		       COALESCE(amount_gt,0), action, enabled, created_at
		FROM policies
		WHERE organization_id = $1
		ORDER BY created_at DESC
	`, orgID)
	if err != nil {
		return nil, fmt.Errorf("policy: list: %w", err)
	}
	defer rows.Close()

	var policies []Policy
	for rows.Next() {
		var p Policy
		if err := rows.Scan(&p.ID, &p.OrganizationID, &p.Name, &p.Country,
			&p.IDType, &p.AmountGt, &p.Action, &p.Enabled, &p.CreatedAt); err != nil {
			return nil, fmt.Errorf("policy: scan: %w", err)
		}
		policies = append(policies, p)
	}
	if policies == nil {
		policies = []Policy{}
	}
	return policies, nil
}

func (s *PolicyService) Delete(ctx context.Context, orgID, id string) error {
	_, err := s.db.ExecContext(ctx, `
		DELETE FROM policies WHERE id = $1 AND organization_id = $2
	`, id, orgID)
	if err != nil {
		return fmt.Errorf("policy: delete: %w", err)
	}
	s.audit.Log(ctx, orgID, "policy.deleted", id, nil)
	return nil
}

// EvaluationContext holds data about the current request being evaluated
type EvaluationContext struct {
	Country  string
	IDType   string
	AmountGt int
}

// EvaluationResult is the policy engine output
type EvaluationResult struct {
	Triggered bool
	Action    string
	PolicyID  string
	PolicyName string
}

// Evaluate runs all enabled policies for an org against the given context.
// Returns the first matching policy action. Deterministic — pure rules, no AI.
func (s *PolicyService) Evaluate(ctx context.Context, orgID string, ec EvaluationContext) (*EvaluationResult, error) {
	policies, err := s.List(ctx, orgID)
	if err != nil {
		return nil, err
	}

	for _, p := range policies {
		if !p.Enabled {
			continue
		}

		matched := true

		if p.Country != "" && p.Country != ec.Country {
			matched = false
		}
		if p.IDType != "" && p.IDType != ec.IDType {
			matched = false
		}
		if p.AmountGt > 0 && ec.AmountGt <= p.AmountGt {
			matched = false
		}

		if matched {
			return &EvaluationResult{
				Triggered:  true,
				Action:     p.Action,
				PolicyID:   p.ID,
				PolicyName: p.Name,
			}, nil
		}
	}

	return &EvaluationResult{Triggered: false}, nil
}
