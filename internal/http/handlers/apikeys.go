package handlers

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"
)

type APIKeyHandler struct {
	db *sql.DB
}

func NewAPIKeyHandler(db *sql.DB) *APIKeyHandler {
	return &APIKeyHandler{db: db}
}

func (h *APIKeyHandler) Create(w http.ResponseWriter, r *http.Request) {
	var input struct {
		OrganizationID string `json:"organization_id"`
		Name           string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if input.OrganizationID == "" || input.Name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "organization_id and name are required"})
		return
	}

	// Verify org exists
	var exists bool
	h.db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM organizations WHERE id=$1)`, input.OrganizationID).Scan(&exists)
	if !exists {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "organization not found"})
		return
	}

	// Generate a secure random key with oryn_ prefix
	rawKey := "oryn_" + generateSecureToken(32)
	hash := hashAPIKey(rawKey)
	prefix := rawKey[:12] // store prefix for display only

	id := uuid.NewString()
	now := time.Now().UTC()

	_, err := h.db.ExecContext(r.Context(), `
		INSERT INTO api_keys (id, organization_id, name, key_hash, key_prefix, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, id, input.OrganizationID, input.Name, hash, prefix, now)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to create API key"})
		return
	}

	// Return the raw key ONCE — it is never stored in plaintext
	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"id":              id,
		"organization_id": input.OrganizationID,
		"name":            input.Name,
		"key":             rawKey, // shown once only
		"key_prefix":      prefix,
		"created_at":      now,
		"note":            "Store this key securely. It will not be shown again.",
	})
}

func generateSecureToken(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func hashAPIKey(key string) string {
	h := sha256.Sum256([]byte(key))
	return hex.EncodeToString(h[:])
}
