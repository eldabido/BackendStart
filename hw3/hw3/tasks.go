package main

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"sync"
	"task-service1/internal/taskmessage"
	"time"

	"github.com/google/uuid"
)

type Task struct {
	Status string
	Result string
	UserID string
	Error  string
}

type TaskStore struct {
	tasks map[string]Task
	mu    sync.Mutex
}

func NewTaskStore() *TaskStore {
	taskStore := &TaskStore{
		tasks: make(map[string]Task),
	}
	return taskStore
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

func (s *TaskStore) Delete(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.tasks, id)
}

func (s *TaskStore) Finish(id, result, processingError string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	task, ok := s.tasks[id]
	if !ok {
		return false
	}
	if task.Status == "ready" || task.Status == "failed" {
		return true
	}
	task.Status = "ready"
	if processingError != "" {
		task.Status = "failed"
	}
	task.Result = result
	task.Error = processingError
	s.tasks[id] = task
	return true
}

func createTaskHandler(w http.ResponseWriter, r *http.Request, store *TaskStore, publisher *TaskPublisher) {
	var input taskmessage.TaskInput
	err := json.NewDecoder(r.Body).Decode(&input)
	if err != nil || input.Image == "" || input.Filter.Name == "" {
		http.Error(w, "invalid task input", http.StatusBadRequest)
		return
	}
	userID, ok := r.Context().Value(userIDContextKey{}).(string)
	if !ok || userID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if _, err := taskmessage.DecodeTaskImage(input); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	id := uuid.NewString()
	store.Create(id, userID)
	message := taskmessage.TaskMessage{TaskID: id, Input: input}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	err = publisher.Publish(ctx, message)
	if err != nil {
		store.Delete(id)
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}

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
	response := map[string]string{"status": task.Status}
	if task.Status == "failed" {
		response["error"] = task.Error
	}
	json.NewEncoder(w).Encode(response)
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
	if task.Status == "failed" {
		http.Error(w, task.Error, http.StatusConflict)
		return
	}
	if r.URL.Query().Get("format") == "png" {
		data, err := base64.StdEncoding.DecodeString(task.Result)
		if err != nil {
			http.Error(w, "invalid image result", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write(data)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"result": task.Result})
}

func commitTaskHandler(w http.ResponseWriter, r *http.Request, store *TaskStore, commitToken string) {
	providedToken := r.Header.Get("X-Commit-Token")
	if commitToken == "" || subtle.ConstantTimeCompare([]byte(providedToken), []byte(commitToken)) != 1 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	var input taskmessage.CommitRequest
	err := json.NewDecoder(r.Body).Decode(&input)

	hasResult := input.Result != ""
	hasError := input.Error != ""

	if err != nil || input.TaskID == "" || hasResult == hasError {
		http.Error(w, "invalid task input", http.StatusBadRequest)
		return
	}
	if !store.Finish(input.TaskID, input.Result, input.Error) {
		http.NotFound(w, r)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
