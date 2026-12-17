package httpapi

import (
	"net/http"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"task-service1/internal/postgres"
	"task-service1/internal/rabbitmq"
	"task-service1/internal/redis"
)

// NewRouter регистрирует HTTP-маршруты и передаёт обработчикам нужные зависимости.
func NewRouter(taskStore *postgres.TaskStore, userStore *postgres.UserStore, sessionStore *redis.SessionStore, taskPublisher *rabbitmq.TaskPublisher, completeToken string) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /task", requireAuth(sessionStore, func(w http.ResponseWriter, r *http.Request) {
		createTaskHandler(w, r, taskStore, taskPublisher)
	}))
	mux.HandleFunc("GET /status/{task_id}", requireAuth(sessionStore, func(w http.ResponseWriter, r *http.Request) {
		GetTaskStatusHandler(w, r, taskStore)
	}))
	mux.HandleFunc("GET /result/{task_id}", requireAuth(sessionStore, func(w http.ResponseWriter, r *http.Request) {
		GetTaskResultHandler(w, r, taskStore)
	}))
	mux.HandleFunc("POST /register", func(w http.ResponseWriter, r *http.Request) {
		registerHandler(w, r, userStore)
	})
	mux.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
		loginHandler(w, r, userStore, sessionStore)
	})
	// Процессор присылает сюда результат, обработчик проверяет общий токен.
	mux.HandleFunc("POST /complete", func(w http.ResponseWriter, r *http.Request) {
		completeTaskHandler(w, r, taskStore, completeToken)
	})
	// Prometheus.
	mux.Handle("GET /metrics", promhttp.Handler())
	return mux
}
