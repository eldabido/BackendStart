package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"task-service1/internal/domain"
	"task-service1/internal/service"
)

type userIDContextKey struct{}

// Проверка аутентификации.
func requireAuth(auth *service.AuthService, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Fields(r.Header.Get("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "invalid credentials", http.StatusUnauthorized)
			return
		}

		userID, err := auth.UserIDByToken(r.Context(), parts[1])
		if errors.Is(err, domain.ErrSessionNotFound) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if err != nil {
			http.Error(w, "session store unavailable", http.StatusServiceUnavailable)
			return
		}
		ctx := context.WithValue(r.Context(), userIDContextKey{}, userID)
		next(w, r.WithContext(ctx))
	}
}
