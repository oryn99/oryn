package handlers

import (
	"io"
	"net/http"

	"oryn/internal/services"
)

type WebhookHandler struct {
	svc *services.VerificationService
}

func NewWebhookHandler(svc *services.VerificationService) *WebhookHandler {
	return &WebhookHandler{svc: svc}
}

func (h *WebhookHandler) SmileID(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "failed to read body"})
		return
	}

	// Smile ID sends the signature in this header
	signature := r.Header.Get("X-Smile-Signature")

	if err := h.svc.HandleWebhook(r.Context(), body, signature); err != nil {
		// Log but return 200 to prevent Smile ID retrying on auth failures
		// Return 400 only on parse errors
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	w.WriteHeader(http.StatusOK)
}
