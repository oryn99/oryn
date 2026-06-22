package services

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
	"oryn/internal/audit"
)

type RoutingService struct {
	db    *sql.DB
	audit *audit.Logger
}

func NewRoutingService(db *sql.DB, audit *audit.Logger) *RoutingService {
	return &RoutingService{db: db, audit: audit}
}

type ProviderRoute struct {
	ID             string    `json:"id"`
	OrganizationID string    `json:"organization_id"`
	Country        string    `json:"country"`
	Provider       string    `json:"provider"`
	Priority       int       `json:"priority"`
	Enabled        bool      `json:"enabled"`
	CreatedAt      time.Time `json:"created_at"`
}

func (s *RoutingService) SetRoute(ctx context.Context, orgID, country, provider string, priority int) (*ProviderRoute, error) {
	id := uuid.NewString()
	now := time.Now().UTC()

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO provider_routes (id, organization_id, country, provider, priority, enabled, created_at)
		VALUES ($1, $2, $3, $4, $5, true, $6)
		ON CONFLICT DO NOTHING
	`, id, orgID, country, provider, priority, now)
	if err != nil {
		return nil, fmt.Errorf("routing: insert: %w", err)
	}

	s.audit.Log(ctx, orgID, "routing.route_set", id, map[string]interface{}{
		"country":  country,
		"provider": provider,
		"priority": priority,
	})

	return &ProviderRoute{
		ID:             id,
		OrganizationID: orgID,
		Country:        country,
		Provider:       provider,
		Priority:       priority,
		Enabled:        true,
		CreatedAt:      now,
	}, nil
}

// Resolve returns the best provider for a given country.
// Falls back to smileid if no custom route is set.
func (s *RoutingService) Resolve(ctx context.Context, orgID, country string) (string, error) {
	var provider string
	err := s.db.QueryRowContext(ctx, `
		SELECT provider FROM provider_routes
		WHERE organization_id=$1 AND country=$2 AND enabled=true
		ORDER BY priority ASC
		LIMIT 1
	`, orgID, country).Scan(&provider)

	if err == sql.ErrNoRows {
		return "smileid", nil // default provider
	}
	if err != nil {
		return "smileid", nil // fail safe to default
	}

	return provider, nil
}

func (s *RoutingService) List(ctx context.Context, orgID string) ([]ProviderRoute, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, organization_id, country, provider, priority, enabled, created_at
		FROM provider_routes
		WHERE organization_id=$1
		ORDER BY country, priority
	`, orgID)
	if err != nil {
		return nil, fmt.Errorf("routing: list: %w", err)
	}
	defer rows.Close()

	var routes []ProviderRoute
	for rows.Next() {
		var r ProviderRoute
		rows.Scan(&r.ID, &r.OrganizationID, &r.Country, &r.Provider, &r.Priority, &r.Enabled, &r.CreatedAt)
		routes = append(routes, r)
	}
	if routes == nil {
		routes = []ProviderRoute{}
	}
	return routes, nil
}
