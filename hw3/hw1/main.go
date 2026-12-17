package main

import (
	"log"
	"net/http"
	"encoding/json"
	"github.com/google/uuid"
	"sync"
	"time"
)

type Task struct {
	Status string
	Result string
}

type TaskStore struct {
	tasks map[string]Task
	mu sync.Mutex
}

func (s *TaskStore) Create(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tasks[id] = Task{Status: "in_progress"}
}

func (s *TaskStore) Get(id string) (Task, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	task, exists := s.tasks[id]
	return task, exists
}

func (s *TaskStore) Finish(id string, result string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	task := s.tasks[id]
	task.Status = "ready"
	task.Result = result
	s.tasks[id] = task
}

func createTaskHandler(w http.ResponseWriter, r *http.Request, store *TaskStore) {
	id := uuid.NewString()
	store.Create(id)
	go func() {
		time.Sleep(2 * time.Second)
		store.Finish(id, "done")
	}()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"task_id": id})
}	

func GetTaskStatusHandler(w http.ResponseWriter, r *http.Request, store *TaskStore) {
	id := r.PathValue("task_id")
	task, ok := store.Get(id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": task.Status})
}

func GetTaskResultHandler(w http.ResponseWriter, r *http.Request, store *TaskStore) {
	id := r.PathValue("task_id")
	task, ok := store.Get(id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if task.Status == "in_progress" {
		http.Error(w, "task is running", http.StatusConflict)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"result": task.Result})
}

func NewTaskStore() *TaskStore {
	taskStore := &TaskStore{
		tasks: make(map[string]Task),
	}
	return taskStore
}

func main() {
	taskStore := NewTaskStore()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /task", func(w http.ResponseWriter, r *http.Request) {
		createTaskHandler(w, r, taskStore)
	})
	mux.HandleFunc("GET /status/{task_id}", func(w http.ResponseWriter, r *http.Request) {
		GetTaskStatusHandler(w, r, taskStore)
	})

	mux.HandleFunc("GET /result/{task_id}", func(w http.ResponseWriter, r *http.Request) {
		GetTaskResultHandler(w, r, taskStore)
	})

	log.Println("Server is running on port 8000")
	if err := http.ListenAndServe(":8000", mux); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}