package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"github.com/google/uuid"
	"net/http"
	"sync"
	"time"
	"encoding/base64"
	"task-service1/internal/taskmessage"
)

type Task struct {
	Status string
	Result string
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

func (s *TaskStore) Delete(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.tasks, id)
}

func (s *TaskStore) Finish(id, result string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	task, ok := s.tasks[id]
	if (!ok) {
		return false
	}
	if (task.Status == "ready") {
		return true
	}
	task.Status = "ready"
	task.Result = result
	s.tasks[id] = task
	return true
}

func createTaskHandler(w http.ResponseWriter, r *http.Request, store *TaskStore, publisher *TaskPublisher) {
	var input taskmessage.TaskInput
	err := json.NewDecoder(r.Body).Decode(&input)
	if (err != nil || input.Image == "" || input.Filter.Name == "") {
		http.Error(w, "invalid task input", http.StatusBadRequest)
		return
	}
	id := uuid.NewString()
	store.Create(id)
	message := taskmessage.TaskMessage{TaskID: id, Input: input}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	err = publisher.Publish(ctx, message)
	if (err != nil) {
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
	if (err != nil || input.TaskID == "" || input.Result == "") {
		http.Error(w, "invalid task input", http.StatusBadRequest)
		return
	}
	if (!store.Finish(input.TaskID, input.Result)) {
		http.NotFound(w, r)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
