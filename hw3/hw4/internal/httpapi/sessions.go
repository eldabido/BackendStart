package httpapi

import (
	"errors"
	goredis "github.com/redis/go-redis/v9"
	"net/http"
	"strings"

	"task-service1/internal/redis"
)

// Проверка аутентификации.
func requireAuth(sessions *redis.SessionStore, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		auth := strings.Fields(r.Header.Get("Authorization"))
		if len(auth) != 2 || !strings.EqualFold(auth[0], "Bearer") {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "invalid credentials", http.StatusUnauthorized)
			return
		}

		_, err := sessions.Get(r.Context(), auth[1])
		if errors.Is(err, goredis.Nil) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if err != nil {
			http.Error(w, "session store unavailable", http.StatusServiceUnavailable)
			return
		}
		next(w, r)
	}
}
