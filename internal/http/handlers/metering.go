package handlers

import (
	"net/http"

	"oryn/internal/http/middleware"
	"oryn/internal/services"
)

type MeteringHandler struct {
	svc *services.MeteringService
}

func NewMeteringHandler(svc *services.MeteringService) *MeteringHandler {
	return &MeteringHandler{svc: svc}
}

func (h *MeteringHandler) GetSummary(w http.ResponseWriter, r *http.Request) {
	orgID := middleware.OrgIDFromContext(r.Context())

	summary, err := h.svc.GetSummary(r.Context(), orgID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, summary)
}
