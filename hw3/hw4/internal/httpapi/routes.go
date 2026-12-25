package httpapi

import (
	"net/http"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"task-service1/internal/service"
)

// NewRouter регистрирует HTTP-маршруты и передаёт обработчикам нужные зависимости.
func NewRouter(tasks *service.TaskService, auth *service.AuthService, completeToken string) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /task", requireAuth(auth, func(w http.ResponseWriter, r *http.Request) {
		createTaskHandler(w, r, tasks)
	}))
	mux.HandleFunc("GET /status/{task_id}", requireAuth(auth, func(w http.ResponseWriter, r *http.Request) {
		GetTaskStatusHandler(w, r, tasks)
	}))
	mux.HandleFunc("GET /result/{task_id}", requireAuth(auth, func(w http.ResponseWriter, r *http.Request) {
		GetTaskResultHandler(w, r, tasks)
	}))
	mux.HandleFunc("POST /register", func(w http.ResponseWriter, r *http.Request) {
		registerHandler(w, r, auth)
	})
	mux.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
		loginHandler(w, r, auth)
	})
	// Процессор присылает сюда результат, обработчик проверяет общий токен.
	mux.HandleFunc("POST /complete", func(w http.ResponseWriter, r *http.Request) {
		completeTaskHandler(w, r, tasks, completeToken)
	})
	// Prometheus.
	mux.Handle("GET /metrics", promhttp.Handler())
	return mux
}
