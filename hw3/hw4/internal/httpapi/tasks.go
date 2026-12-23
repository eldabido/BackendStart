package httpapi

import (
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"io"

	"task-service1/internal/domain"
	"task-service1/internal/service"
	"task-service1/internal/taskmessage"
)

const maxTaskBodyBytes = 8 << 20 // 8 МиБ на весь JSON-запрос.

// ID возвращается после записи задачи и сообщения в PostgreSQL. Отправка в RabbitMQ происходит в фоне.
func createTaskHandler(w http.ResponseWriter, r *http.Request, tasks *service.TaskService) {
	// Ограничиваем размер всего тела запроса.
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxTaskBodyBytes))
	if err != nil {
		var sizeErr *http.MaxBytesError
		if errors.As(err, &sizeErr) {
			http.Error(w, "request body exceeds 8 MiB", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "invalid task input", http.StatusBadRequest)
		return
	}

	var input taskmessage.TaskInput
	err = json.Unmarshal(body, &input)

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
		if errors.Is(err, taskmessage.ErrImageTooLarge) {
			http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	id, err := tasks.CreateTask(r.Context(), input, userID)

	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"task_id": id})
}

// Получение статуса задачи.
func GetTaskStatusHandler(w http.ResponseWriter, r *http.Request, tasks *service.TaskService) {
	id := r.PathValue("task_id")
	userID, ok := r.Context().Value(userIDContextKey{}).(string)
	if !ok || userID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	task, err := tasks.GetTaskStatus(r.Context(), id, userID)
	// Если задачи с таким ID нет, возвращаем 404.
	if errors.Is(err, domain.ErrTaskNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	response := map[string]string{"status": task.Status}
	if task.Status == "failed" {
		response["error"] = task.Error
	}
	json.NewEncoder(w).Encode(response)
}

// Получить результат задачи.
func GetTaskResultHandler(w http.ResponseWriter, r *http.Request, tasks *service.TaskService) {
	id := r.PathValue("task_id")
	userID, ok := r.Context().Value(userIDContextKey{}).(string)
	if !ok || userID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	result, err := tasks.GetTaskResult(r.Context(), id, userID)
	if errors.Is(err, domain.ErrTaskNotFound) {
		http.NotFound(w, r)
		return
	}
	if errors.Is(err, domain.ErrTaskInProgress) {
		http.Error(w, "task is running", http.StatusConflict)
		return
	}
	if errors.Is(err, domain.ErrTaskFailed) {
		http.Error(w, err.Error(), http.StatusConflict)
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

func completeTaskHandler(w http.ResponseWriter, r *http.Request, tasks *service.TaskService, completeToken string) {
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
	hasResult := input.Result != ""
	hasError := input.Error != ""
	if err != nil || input.TaskID == "" || hasResult == hasError {
		http.Error(w, "invalid task input", http.StatusBadRequest)
		return
	}

	// Сохраняем картинку в базе и меняем статус.
	err = tasks.CompleteTask(r.Context(), input.TaskID, input.Result, input.Error)
	if errors.Is(err, domain.ErrTaskNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
