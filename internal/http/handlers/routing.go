package handlers

import (
	"encoding/json"
	"net/http"

	"oryn/internal/http/middleware"
	"oryn/internal/services"
)

type RoutingHandler struct {
	svc *services.RoutingService
}

func NewRoutingHandler(svc *services.RoutingService) *RoutingHandler {
	return &RoutingHandler{svc: svc}
}

func (h *RoutingHandler) SetRoute(w http.ResponseWriter, r *http.Request) {
	orgID := middleware.OrgIDFromContext(r.Context())

	var input struct {
		Country  string `json:"country"`
		Provider string `json:"provider"`
		Priority int    `json:"priority"`
	}

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if input.Country == "" || input.Provider == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "country and provider are required"})
		return
	}
	if input.Priority == 0 {
		input.Priority = 1
	}

	route, err := h.svc.SetRoute(r.Context(), orgID, input.Country, input.Provider, input.Priority)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusCreated, route)
}

func (h *RoutingHandler) List(w http.ResponseWriter, r *http.Request) {
	orgID := middleware.OrgIDFromContext(r.Context())

	routes, err := h.svc.List(r.Context(), orgID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{"data": routes, "count": len(routes)})
}

func (h *RoutingHandler) Resolve(w http.ResponseWriter, r *http.Request) {
	orgID := middleware.OrgIDFromContext(r.Context())
	country := r.URL.Query().Get("country")
	if country == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "country query param is required"})
		return
	}

	provider, err := h.svc.Resolve(r.Context(), orgID, country)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"country": country, "provider": provider})
}
