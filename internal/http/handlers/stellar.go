package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"oryn/internal/http/middleware"
	"oryn/internal/services"
)

type StellarHandler struct {
	svc *services.StellarMonitor
}

func NewStellarHandler(svc *services.StellarMonitor) *StellarHandler {
	return &StellarHandler{svc: svc}
}

func (h *StellarHandler) AddMonitor(w http.ResponseWriter, r *http.Request) {
	orgID := middleware.OrgIDFromContext(r.Context())

	var input struct {
		WalletAddress string `json:"wallet_address"`
		Network       string `json:"network"`
	}

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input.WalletAddress == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "wallet_address is required"})
		return
	}

	err := h.svc.AddMonitor(r.Context(), services.MonitorInput{
		OrganizationID: orgID,
		WalletAddress:  input.WalletAddress,
		Network:        input.Network,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusCreated, map[string]string{
		"status":         "monitoring",
		"wallet_address": input.WalletAddress,
	})
}

func (h *StellarHandler) Scan(w http.ResponseWriter, r *http.Request) {
	orgID := middleware.OrgIDFromContext(r.Context())
	address := chi.URLParam(r, "address")

	flagged, err := h.svc.ScanWallet(r.Context(), orgID, address)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"wallet_address":      address,
		"flagged_count":       len(flagged),
		"flagged_transactions": flagged,
	})
}

func (h *StellarHandler) GetFlagged(w http.ResponseWriter, r *http.Request) {
	orgID := middleware.OrgIDFromContext(r.Context())
	address := chi.URLParam(r, "address")

	flagged, err := h.svc.GetFlagged(r.Context(), orgID, address)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"wallet_address":      address,
		"flagged_transactions": flagged,
	})
}
