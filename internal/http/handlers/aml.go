package handlers

import (
	"encoding/json"
	"net/http"

	"oryn/internal/http/middleware"
	"oryn/internal/services"
)

type AMLHandler struct {
	svc *services.AMLService
}

func NewAMLHandler(svc *services.AMLService) *AMLHandler {
	return &AMLHandler{svc: svc}
}

func (h *AMLHandler) RunCheck(w http.ResponseWriter, r *http.Request) {
	orgID := middleware.OrgIDFromContext(r.Context())

	var input struct {
		FullName string `json:"full_name"`
		Country  string `json:"country"`
		DOB      string `json:"dob"`
	}

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	if input.FullName == "" || input.Country == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "full_name and country are required"})
		return
	}

	result, err := h.svc.RunCheck(r.Context(), services.AMLCheckInput{
		OrganizationID: orgID,
		FullName:       input.FullName,
		Country:        input.Country,
		DOB:            input.DOB,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusCreated, result)
}
