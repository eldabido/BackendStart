package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"

	"task-service1/internal/postgres"
	"task-service1/internal/rabbitmq"
	"task-service1/internal/taskmessage"
)

var ErrPublishTask = errors.New("publish task")
var ErrTaskInProgress = errors.New("task is running")

// Логика создания задачи.
func CreateTask(requestCtx context.Context, input taskmessage.TaskInput, store *postgres.TaskStore, publisher *rabbitmq.TaskPublisher) (string, error) {
	id := uuid.NewString()
	if err := store.Create(requestCtx, id); err != nil {
		return "", err
	}

	message := taskmessage.TaskMessage{TaskID: id, Input: input}
	// Должно быть время ожидания подтверждения сообщения от RabbitMQ.
	ctx, cancel := context.WithTimeout(requestCtx, 5*time.Second)
	defer cancel()
	// Если HTTP-запрос был отменен, отдельный таймер для удаления.
	if err := publisher.Publish(ctx, message); err != nil {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.WithoutCancel(requestCtx), 5*time.Second)
		defer cleanupCancel()
		if err := store.Delete(cleanupCtx, id); err != nil {
			log.Printf("delete task %s after publish error: %v", id, err)
		}
		return "", fmt.Errorf("%w: %w", ErrPublishTask, err)
	}
	return id, nil
}

// Получение задачи из базы.
func GetTaskResult(ctx context.Context, id string, store *postgres.TaskStore) (string, error) {
	task, err := store.Get(ctx, id)
	if err != nil {
		return "", err
	}
	// Задача пока обрабатывается, результат недоступен.
	if task.Status == "in_progress" {
		return "", ErrTaskInProgress
	}
	return task.Result, nil
}
