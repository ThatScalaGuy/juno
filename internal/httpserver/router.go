package httpserver

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/ThatScalaGuy/juno/internal/auth"
	"github.com/ThatScalaGuy/juno/internal/jobs"
	"github.com/ThatScalaGuy/juno/internal/logging"
)

func NewRouter(manager *jobs.Manager, maxCodeSize int64, authManager *auth.Manager, logger logging.Logger) http.Handler {
	handlers := NewHandlers(manager, maxCodeSize, logger)

	mux := http.NewServeMux()

	wrap := func(h http.HandlerFunc) http.HandlerFunc {
		return withAuthAndRate(authManager, logger, h)
	}

	mux.HandleFunc("POST /", wrap(handlers.PostRoot))
	
	mux.HandleFunc("GET /jobs", wrap(handlers.GetJobs))

	mux.HandleFunc("GET /{id}", wrap(handlers.GetJob))

	return mux
}

func withAuthAndRate(authManager *auth.Manager, logger logging.Logger, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {

		if authManager == nil {
			next(w, r)
			return
		}

		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			writeAuthError(w, http.StatusUnauthorized, "missing authorization header")
			return
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || parts[0] != "Bearer" {
			writeAuthError(w, http.StatusUnauthorized, "malformed authorization header, expected 'Bearer <token>'")
			return
		}

		token := strings.TrimSpace(parts[1])
		if token == "" {
			writeAuthError(w, http.StatusUnauthorized, "missing token in authorization header")
			return
		}

		if !authManager.ValidateToken(token) {
			writeAuthError(w, http.StatusForbidden, "invalid token")
			return
		}

		if !authManager.Allow(token) {
			writeAuthError(w, http.StatusTooManyRequests, "rate limit exceeded")
			return
		}

		ctx := auth.WithToken(r.Context(), token)
		next(w, r.WithContext(ctx))
	}
}

func writeAuthError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(ErrorResponse{Error: message})
}
