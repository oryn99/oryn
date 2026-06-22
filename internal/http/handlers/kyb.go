package handlers

import (
	"encoding/json"
	"net/http"

	"oryn/internal/http/middleware"
	"oryn/internal/services"
)

type KYBHandler struct {
	svc *services.KYBService
}

func NewKYBHandler(svc *services.KYBService) *KYBHandler {
	return &KYBHandler{svc: svc}
}

func (h *KYBHandler) RunCheck(w http.ResponseWriter, r *http.Request) {
	orgID := middleware.OrgIDFromContext(r.Context())

	var input struct {
		BusinessName       string `json:"business_name"`
		Country            string `json:"country"`
		RegistrationNumber string `json:"registration_number"`
	}

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	if input.BusinessName == "" || input.Country == "" || input.RegistrationNumber == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "business_name, country, and registration_number are required"})
		return
	}

	result, err := h.svc.RunCheck(r.Context(), services.KYBInput{
		OrganizationID:     orgID,
		BusinessName:       input.BusinessName,
		Country:            input.Country,
		RegistrationNumber: input.RegistrationNumber,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusCreated, result)
}
