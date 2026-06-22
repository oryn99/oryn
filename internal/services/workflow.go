package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"oryn/internal/audit"
)

type WorkflowService struct {
	db    *sql.DB
	audit *audit.Logger
	aml   *AMLService
	kyb   *KYBService
}

func NewWorkflowService(db *sql.DB, audit *audit.Logger, aml *AMLService, kyb *KYBService) *WorkflowService {
	return &WorkflowService{db: db, audit: audit, aml: aml, kyb: kyb}
}

type WorkflowStep struct {
	Type   string            `json:"type"`   // "kyc", "aml", "kyb", "policy_check"
	Config map[string]string `json:"config"` // step-specific config
}

type Workflow struct {
	ID             string         `json:"id"`
	OrganizationID string         `json:"organization_id"`
	Name           string         `json:"name"`
	Steps          []WorkflowStep `json:"steps"`
	Enabled        bool           `json:"enabled"`
	CreatedAt      time.Time      `json:"created_at"`
}

type WorkflowExecution struct {
	ID             string                   `json:"id"`
	OrganizationID string                   `json:"organization_id"`
	WorkflowID     string                   `json:"workflow_id"`
	ExternalID     string                   `json:"external_id"`
	Status         string                   `json:"status"`
	CurrentStep    int                      `json:"current_step"`
	Results        []map[string]interface{} `json:"results"`
	FinalDecision  string                   `json:"final_decision"`
	CreatedAt      time.Time                `json:"created_at"`
}

func (s *WorkflowService) Create(ctx context.Context, orgID, name string, steps []WorkflowStep) (*Workflow, error) {
	id := uuid.NewString()
	now := time.Now().UTC()

	stepsJSON, err := json.Marshal(steps)
	if err != nil {
		return nil, fmt.Errorf("workflow: marshal steps: %w", err)
	}

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO workflows (id, organization_id, name, steps, enabled, created_at)
		VALUES ($1, $2, $3, $4, true, $5)
	`, id, orgID, name, stepsJSON, now)
	if err != nil {
		return nil, fmt.Errorf("workflow: insert: %w", err)
	}

	s.audit.Log(ctx, orgID, "workflow.created", id, map[string]interface{}{
		"name":  name,
		"steps": len(steps),
	})

	return &Workflow{
		ID:             id,
		OrganizationID: orgID,
		Name:           name,
		Steps:          steps,
		Enabled:        true,
		CreatedAt:      now,
	}, nil
}

type ExecuteInput struct {
	OrganizationID string
	WorkflowID     string
	ExternalID     string
	Country        string
	FullName       string
	IDNumber       string
	IDType         string
}

// Execute runs a workflow end-to-end synchronously (Phase 2 v1 — async in Phase 3)
func (s *WorkflowService) Execute(ctx context.Context, input ExecuteInput) (*WorkflowExecution, error) {
	// Load workflow
	var stepsRaw []byte
	var wf Workflow
	err := s.db.QueryRowContext(ctx, `
		SELECT id, organization_id, name, steps FROM workflows WHERE id=$1 AND organization_id=$2
	`, input.WorkflowID, input.OrganizationID).Scan(&wf.ID, &wf.OrganizationID, &wf.Name, &stepsRaw)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("workflow: not found")
	}
	if err != nil {
		return nil, fmt.Errorf("workflow: load: %w", err)
	}
	json.Unmarshal(stepsRaw, &wf.Steps)

	execID := uuid.NewString()
	now := time.Now().UTC()
	results := []map[string]interface{}{}

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO workflow_executions (id, organization_id, workflow_id, external_id, status, current_step, results, created_at, updated_at)
		VALUES ($1, $2, $3, $4, 'running', 0, '[]', $5, $5)
	`, execID, input.OrganizationID, input.WorkflowID, input.ExternalID, now)
	if err != nil {
		return nil, fmt.Errorf("workflow: create execution: %w", err)
	}

	s.audit.Log(ctx, input.OrganizationID, "workflow.execution_started", execID, map[string]interface{}{
		"workflow_id": input.WorkflowID,
		"external_id": input.ExternalID,
	})

	finalDecision := "approved"

	// Execute each step
	for i, step := range wf.Steps {
		stepResult := map[string]interface{}{
			"step":  i + 1,
			"type":  step.Type,
		}

		switch step.Type {
		case "aml":
			result, err := s.aml.RunCheck(ctx, AMLCheckInput{
				OrganizationID: input.OrganizationID,
				FullName:       input.FullName,
				Country:        input.Country,
			})
			if err != nil {
				stepResult["status"] = "error"
				stepResult["error"] = err.Error()
				finalDecision = "manual_review"
			} else {
				stepResult["status"] = "completed"
				stepResult["decision"] = result.Decision
				stepResult["risk_score"] = result.RiskScore
				if result.Decision == "fail" {
					finalDecision = "rejected"
				}
			}

		case "kyb":
			result, err := s.kyb.RunCheck(ctx, KYBInput{
				OrganizationID:     input.OrganizationID,
				BusinessName:       input.FullName,
				Country:            input.Country,
				RegistrationNumber: input.IDNumber,
			})
			if err != nil {
				stepResult["status"] = "error"
				stepResult["error"] = err.Error()
				finalDecision = "manual_review"
			} else {
				stepResult["status"] = "completed"
				stepResult["decision"] = result.Decision
				stepResult["risk_score"] = result.RiskScore
			}

		default:
			stepResult["status"] = "skipped"
			stepResult["note"] = fmt.Sprintf("step type '%s' handled asynchronously", step.Type)
		}

		results = append(results, stepResult)

		// Stop if rejected
		if finalDecision == "rejected" {
			break
		}
	}

	resultsJSON, _ := json.Marshal(results)
	s.db.ExecContext(ctx, `
		UPDATE workflow_executions
		SET status='completed', results=$1, final_decision=$2, updated_at=$3
		WHERE id=$4
	`, resultsJSON, finalDecision, time.Now().UTC(), execID)

	s.audit.Log(ctx, input.OrganizationID, "workflow.execution_completed", execID, map[string]interface{}{
		"final_decision": finalDecision,
		"steps_run":      len(results),
	})

	return &WorkflowExecution{
		ID:             execID,
		OrganizationID: input.OrganizationID,
		WorkflowID:     input.WorkflowID,
		ExternalID:     input.ExternalID,
		Status:         "completed",
		CurrentStep:    len(results),
		Results:        results,
		FinalDecision:  finalDecision,
		CreatedAt:      now,
	}, nil
}
