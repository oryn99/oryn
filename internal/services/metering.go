package services

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
)

type MeteringService struct {
	db *sql.DB
}

func NewMeteringService(db *sql.DB) *MeteringService {
	return &MeteringService{db: db}
}

type UsageSummary struct {
	OrganizationID string         `json:"organization_id"`
	Period         string         `json:"period"`
	Breakdown      map[string]int `json:"breakdown"`
	Total          int            `json:"total"`
}

// Track records a usage event for billing purposes
func (s *MeteringService) Track(ctx context.Context, orgID, eventType, resourceID string) {
	s.db.ExecContext(ctx, `
		INSERT INTO usage_events (id, organization_id, event_type, resource_id, created_at)
		VALUES ($1, $2, $3, $4, $5)
	`, uuid.NewString(), orgID, eventType, resourceID, time.Now().UTC())
}

// GetSummary returns usage counts per event type for an org
func (s *MeteringService) GetSummary(ctx context.Context, orgID string) (*UsageSummary, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT event_type, COUNT(*) as count
		FROM usage_events
		WHERE organization_id = $1
		AND created_at >= date_trunc('month', NOW())
		GROUP BY event_type
		ORDER BY count DESC
	`, orgID)
	if err != nil {
		return nil, fmt.Errorf("metering: query: %w", err)
	}
	defer rows.Close()

	breakdown := map[string]int{}
	total := 0

	for rows.Next() {
		var eventType string
		var count int
		if err := rows.Scan(&eventType, &count); err != nil {
			return nil, fmt.Errorf("metering: scan: %w", err)
		}
		breakdown[eventType] = count
		total += count
	}

	now := time.Now().UTC()
	return &UsageSummary{
		OrganizationID: orgID,
		Period:         fmt.Sprintf("%d-%02d", now.Year(), now.Month()),
		Breakdown:      breakdown,
		Total:          total,
	}, nil
}
