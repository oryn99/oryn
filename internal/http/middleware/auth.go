package middleware

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
)

type contextKey string

const OrgIDKey contextKey = "organization_id"

type AuthMiddleware struct {
	db *sql.DB
}

func NewAuth(db *sql.DB) *AuthMiddleware {
	return &AuthMiddleware{db: db}
}

// Authenticate validates the Bearer API key and injects the organization ID into context.
func (a *AuthMiddleware) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			writeError(w, http.StatusUnauthorized, "missing Authorization header")
			return
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || parts[0] != "Bearer" {
			writeError(w, http.StatusUnauthorized, "invalid Authorization format, expected: Bearer <key>")
			return
		}

		rawKey := parts[1]
		if rawKey == "" {
			writeError(w, http.StatusUnauthorized, "empty API key")
			return
		}

		// Hash the provided key and look it up
		hash := hashKey(rawKey)

		var orgID string
		err := a.db.QueryRowContext(r.Context(), `
			SELECT organization_id FROM api_keys WHERE key_hash = $1
		`, hash).Scan(&orgID)

		if err == sql.ErrNoRows {
			writeError(w, http.StatusUnauthorized, "invalid API key")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "auth lookup failed")
			return
		}

		// Inject org ID into context — all handlers read from here
		ctx := context.WithValue(r.Context(), OrgIDKey, orgID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// OrgIDFromContext extracts the organization ID injected by the auth middleware.
func OrgIDFromContext(ctx context.Context) string {
	v, _ := ctx.Value(OrgIDKey).(string)
	return v
}

func hashKey(key string) string {
	h := sha256.Sum256([]byte(key))
	return hex.EncodeToString(h[:])
}

func writeError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
