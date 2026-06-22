package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"oryn/internal/http/middleware"
	"oryn/internal/services"
)

type VerificationHandler struct {
	svc *services.VerificationService
}

func NewVerificationHandler(svc *services.VerificationService) *VerificationHandler {
	return &VerificationHandler{svc: svc}
}

func (h *VerificationHandler) Create(w http.ResponseWriter, r *http.Request) {
	orgID := middleware.OrgIDFromContext(r.Context())

	var input struct {
		Type          string `json:"type"`
		Country       string `json:"country"`
		WalletAddress string `json:"wallet_address"`
		FirstName     string `json:"first_name"`
		LastName      string `json:"last_name"`
		IDNumber      string `json:"id_number"`
		IDType        string `json:"id_type"`
	}

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	if input.Type == "" || input.Country == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "type and country are required"})
		return
	}

	verification, err := h.svc.Create(r.Context(), services.CreateVerificationInput{
		OrganizationID: orgID,
		Type:           input.Type,
		Country:        input.Country,
		WalletAddress:  input.WalletAddress,
		FirstName:      input.FirstName,
		LastName:       input.LastName,
		IDNumber:       input.IDNumber,
		IDType:         input.IDType,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusCreated, verification)
}

func (h *VerificationHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	orgID := middleware.OrgIDFromContext(r.Context())
	id := chi.URLParam(r, "id")

	verification, err := h.svc.GetByID(r.Context(), orgID, id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, verification)
}
