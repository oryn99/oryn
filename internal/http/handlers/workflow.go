package handlers

import (
	"encoding/json"
	"net/http"

	"oryn/internal/http/middleware"
	"oryn/internal/services"
)

type WorkflowHandler struct {
	svc *services.WorkflowService
}

func NewWorkflowHandler(svc *services.WorkflowService) *WorkflowHandler {
	return &WorkflowHandler{svc: svc}
}

func (h *WorkflowHandler) Create(w http.ResponseWriter, r *http.Request) {
	orgID := middleware.OrgIDFromContext(r.Context())

	var input struct {
		Name  string                   `json:"name"`
		Steps []services.WorkflowStep  `json:"steps"`
	}

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if input.Name == "" || len(input.Steps) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name and steps are required"})
		return
	}

	wf, err := h.svc.Create(r.Context(), orgID, input.Name, input.Steps)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusCreated, wf)
}

func (h *WorkflowHandler) Execute(w http.ResponseWriter, r *http.Request) {
	orgID := middleware.OrgIDFromContext(r.Context())

	var input struct {
		WorkflowID string `json:"workflow_id"`
		ExternalID string `json:"external_id"`
		Country    string `json:"country"`
		FullName   string `json:"full_name"`
		IDNumber   string `json:"id_number"`
		IDType     string `json:"id_type"`
	}

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if input.WorkflowID == "" || input.ExternalID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "workflow_id and external_id are required"})
		return
	}

	execution, err := h.svc.Execute(r.Context(), services.ExecuteInput{
		OrganizationID: orgID,
		WorkflowID:     input.WorkflowID,
		ExternalID:     input.ExternalID,
		Country:        input.Country,
		FullName:       input.FullName,
		IDNumber:       input.IDNumber,
		IDType:         input.IDType,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, execution)
}
