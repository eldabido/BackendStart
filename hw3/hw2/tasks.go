package main

import (
	"encoding/json"
	"github.com/google/uuid"
	"net/http"
	"sync"
	"time"
)

type Task struct {
	Status string
	Result string
	UserID string
}

type TaskStore struct {
	tasks map[string]Task
	mu    sync.Mutex
}

func (s *TaskStore) Create(id, userID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tasks[id] = Task{Status: "in_progress", UserID: userID}
}

func (s *TaskStore) Get(id, userID string) (Task, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	task, ok := s.tasks[id]
	if !ok || task.UserID != userID {
		return Task{}, false
	}
	return task, true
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
	userID, ok := r.Context().Value(userIDContextKey{}).(string)
	if !ok || userID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	id := uuid.NewString()
	store.Create(id, userID)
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
	userID, ok := r.Context().Value(userIDContextKey{}).(string)
	if !ok || userID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	task, ok := store.Get(id, userID)
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": task.Status})
}

func GetTaskResultHandler(w http.ResponseWriter, r *http.Request, store *TaskStore) {
	id := r.PathValue("task_id")
	userID, ok := r.Context().Value(userIDContextKey{}).(string)
	if !ok || userID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	task, ok := store.Get(id, userID)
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
