package main

import (
	"log"
	"net/http"
	"os"
)

func main() {
	taskStore := NewTaskStore()
	userStore := NewUserStore()
	sessionStore := NewSessionStore()
	amqp_url := os.Getenv("AMQP_URL")
	taskPublisher, err := NewTaskPublisher(amqp_url)
	if (err != nil) {
		log.Println("err with task publisher")
		return
	}
	commitToken := os.Getenv("COMMIT_TOKEN")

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
	mux.HandleFunc("POST /commit", func(w http.ResponseWriter, r *http.Request) {
		commitTaskHandler(w, r, taskStore, commitToken)
	})

	log.Println("Server is running on port 8000")
	if err := http.ListenAndServe(":8000", mux); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
