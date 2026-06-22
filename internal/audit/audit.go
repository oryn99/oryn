package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"

	"github.com/google/uuid"
)

type Logger struct {
	db *sql.DB
}

func New(db *sql.DB) *Logger {
	return &Logger{db: db}
}

// Log writes an immutable audit event. It never returns an error to the caller
// because audit failure must not block the main flow — it logs and continues.
func (l *Logger) Log(ctx context.Context, orgID, eventType, resourceID string, payload interface{}) {
	raw, err := json.Marshal(payload)
	if err != nil {
		log.Printf("audit: failed to marshal payload for event %s: %v", eventType, err)
		return
	}

	_, err = l.db.ExecContext(ctx, `
		INSERT INTO audit_events (id, organization_id, event_type, resource_id, payload)
		VALUES ($1, $2, $3, $4, $5)
	`, uuid.NewString(), orgID, eventType, resourceID, raw)

	if err != nil {
		log.Printf("audit: failed to write event %s for resource %s: %v", eventType, resourceID, err)
	}
}

// List fetches audit events for an organization, newest first.
func (l *Logger) List(ctx context.Context, orgID string, limit int) ([]map[string]interface{}, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}

	rows, err := l.db.QueryContext(ctx, `
		SELECT id, organization_id, event_type, resource_id, payload, created_at
		FROM audit_events
		WHERE organization_id = $1
		ORDER BY created_at DESC
		LIMIT $2
	`, orgID, limit)
	if err != nil {
		return nil, fmt.Errorf("audit: query: %w", err)
	}
	defer rows.Close()

	var events []map[string]interface{}
	for rows.Next() {
		var (
			id, orgID2, eventType, resourceID string
			payload                           []byte
			createdAt                         interface{}
		)
		if err := rows.Scan(&id, &orgID2, &eventType, &resourceID, &payload, &createdAt); err != nil {
			return nil, fmt.Errorf("audit: scan: %w", err)
		}
		var p interface{}
		json.Unmarshal(payload, &p)

		events = append(events, map[string]interface{}{
			"id":              id,
			"organization_id": orgID2,
			"event_type":      eventType,
			"resource_id":     resourceID,
			"payload":         p,
			"created_at":      createdAt,
		})
	}

	return events, nil
}
