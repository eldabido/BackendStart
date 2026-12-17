package httpapi

import (
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"

	"task-service1/internal/postgres"
	"task-service1/internal/rabbitmq"
	"task-service1/internal/service"
	"task-service1/internal/taskmessage"
)

// Создание задачи.
func createTaskHandler(w http.ResponseWriter, r *http.Request, store *postgres.TaskStore, publisher *rabbitmq.TaskPublisher) {
	var input taskmessage.TaskInput
	err := json.NewDecoder(r.Body).Decode(&input)
	if err != nil || input.Image == "" || input.Filter.Name == "" {
		http.Error(w, "invalid task input", http.StatusBadRequest)
		return
	}
	id, err := service.CreateTask(r.Context(), input, store, publisher)
	if errors.Is(err, service.ErrPublishTask) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	// Возвращаем ID таски после подтверждения от RabbitMQ.
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"task_id": id})
}

// Получение статуса задачи.
func GetTaskStatusHandler(w http.ResponseWriter, r *http.Request, store *postgres.TaskStore) {
	id := r.PathValue("task_id")
	task, err := store.Get(r.Context(), id)
	// Если задачи с таким ID нет, возвращаем 404.
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": task.Status})
}

// Получить результат задачи.
func GetTaskResultHandler(w http.ResponseWriter, r *http.Request, store *postgres.TaskStore) {
	id := r.PathValue("task_id")
	result, err := service.GetTaskResult(r.Context(), id, store)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if errors.Is(err, service.ErrTaskInProgress) {
		http.Error(w, "task is running", http.StatusConflict)
		return
	}
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	// Если формат png, возвращаем обратно байты.
	if r.URL.Query().Get("format") == "png" {
		data, err := base64.StdEncoding.DecodeString(result)
		if err != nil {
			http.Error(w, "invalid image result", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write(data)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"result": result})
}

func completeTaskHandler(w http.ResponseWriter, r *http.Request, store *postgres.TaskStore, completeToken string) {
	// Процессор вызывает POST /complete, когда картинка готова, передаём общий секрет внутри Complete-Token.
	providedToken := r.Header.Get("Complete-Token")
	// Если не совпали токены запроса, отмена.
	if completeToken == "" || subtle.ConstantTimeCompare([]byte(providedToken), []byte(completeToken)) != 1 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	// Читаем ID и картинку.
	var input taskmessage.CompleteRequest
	err := json.NewDecoder(r.Body).Decode(&input)
	if err != nil || input.TaskID == "" || input.Result == "" {
		http.Error(w, "invalid task input", http.StatusBadRequest)
		return
	}
	// Сохраняем картинку в базе и меняем статус.
	finished, err := store.Finish(r.Context(), input.TaskID, input.Result)
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	if !finished {
		http.NotFound(w, r)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
