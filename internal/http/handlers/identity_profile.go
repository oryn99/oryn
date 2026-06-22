package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"oryn/internal/http/middleware"
	"oryn/internal/services"
)

type IdentityProfileHandler struct {
	svc *services.IdentityProfileService
}

func NewIdentityProfileHandler(svc *services.IdentityProfileService) *IdentityProfileHandler {
	return &IdentityProfileHandler{svc: svc}
}

func (h *IdentityProfileHandler) Create(w http.ResponseWriter, r *http.Request) {
	orgID := middleware.OrgIDFromContext(r.Context())

	var input struct {
		ExternalID string `json:"external_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input.ExternalID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "external_id is required"})
		return
	}

	profile, err := h.svc.Upsert(r.Context(), orgID, input.ExternalID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusCreated, profile)
}

func (h *IdentityProfileHandler) Get(w http.ResponseWriter, r *http.Request) {
	orgID := middleware.OrgIDFromContext(r.Context())
	externalID := chi.URLParam(r, "external_id")

	profile, err := h.svc.Get(r.Context(), orgID, externalID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, profile)
}

func (h *IdentityProfileHandler) Update(w http.ResponseWriter, r *http.Request) {
	orgID := middleware.OrgIDFromContext(r.Context())
	externalID := chi.URLParam(r, "external_id")

	var input struct {
		KYCStatus string `json:"kyc_status"`
		KYCScore  int    `json:"kyc_score"`
		AMLStatus string `json:"aml_status"`
		AMLScore  int    `json:"aml_score"`
		KYBStatus string `json:"kyb_status"`
		KYBScore  int    `json:"kyb_score"`
	}

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	if input.KYCStatus != "" {
		h.svc.UpdateKYC(r.Context(), orgID, externalID, input.KYCStatus, input.KYCScore)
	}
	if input.AMLStatus != "" {
		h.svc.UpdateAML(r.Context(), orgID, externalID, input.AMLStatus, input.AMLScore)
	}
	if input.KYBStatus != "" {
		h.svc.UpdateKYB(r.Context(), orgID, externalID, input.KYBStatus, input.KYBScore)
	}

	profile, err := h.svc.Get(r.Context(), orgID, externalID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, profile)
}
