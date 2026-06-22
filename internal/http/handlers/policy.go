package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"oryn/internal/http/middleware"
	"oryn/internal/services"
)

type PolicyHandler struct {
	svc *services.PolicyService
}

func NewPolicyHandler(svc *services.PolicyService) *PolicyHandler {
	return &PolicyHandler{svc: svc}
}

func (h *PolicyHandler) Create(w http.ResponseWriter, r *http.Request) {
	orgID := middleware.OrgIDFromContext(r.Context())

	var input struct {
		Name     string `json:"name"`
		Country  string `json:"country"`
		IDType   string `json:"id_type"`
		AmountGt int    `json:"amount_gt"`
		Action   string `json:"action"`
	}

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	if input.Name == "" || input.Action == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name and action are required"})
		return
	}

	policy, err := h.svc.Create(r.Context(), services.CreatePolicyInput{
		OrganizationID: orgID,
		Name:           input.Name,
		Country:        input.Country,
		IDType:         input.IDType,
		AmountGt:       input.AmountGt,
		Action:         input.Action,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusCreated, policy)
}

func (h *PolicyHandler) List(w http.ResponseWriter, r *http.Request) {
	orgID := middleware.OrgIDFromContext(r.Context())

	policies, err := h.svc.List(r.Context(), orgID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{"data": policies, "count": len(policies)})
}

func (h *PolicyHandler) Delete(w http.ResponseWriter, r *http.Request) {
	orgID := middleware.OrgIDFromContext(r.Context())
	id := chi.URLParam(r, "id")

	if err := h.svc.Delete(r.Context(), orgID, id); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (h *PolicyHandler) Evaluate(w http.ResponseWriter, r *http.Request) {
	orgID := middleware.OrgIDFromContext(r.Context())

	var input struct {
		Country  string `json:"country"`
		IDType   string `json:"id_type"`
		AmountGt int    `json:"amount_gt"`
	}

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	result, err := h.svc.Evaluate(r.Context(), orgID, services.EvaluationContext{
		Country:  input.Country,
		IDType:   input.IDType,
		AmountGt: input.AmountGt,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, result)
}
