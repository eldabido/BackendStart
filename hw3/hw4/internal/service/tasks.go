package service

import (
	"context"
	"fmt"
	"encoding/json"

	"github.com/google/uuid"

	"task-service1/internal/domain"
	"task-service1/internal/taskmessage"
)

type TaskService struct {
	store TaskRepository
}

func NewTaskService(store TaskRepository) *TaskService {
	return &TaskService{store: store}
}

// Логика создания задачи.
func (s *TaskService) CreateTask(requestCtx context.Context, input taskmessage.TaskInput, userID string) (string, error) {
	id := uuid.NewString()
	message := taskmessage.TaskMessage{TaskID: id, Input: input}
	payload, err := json.Marshal(message)
	if err != nil {
		return "", err
	}

	if err := s.store.Create(requestCtx, id, userID, payload); err != nil {
		return "", err
	}
	return id, nil
}

// GetTaskResult возвращает результат готовой задачи или причину сбоя.
func (s *TaskService) GetTaskResult(ctx context.Context, id, userID string) (string, error) {
	task, err := s.store.Get(ctx, id, userID)
	if err != nil {
		return "", err
	}
	// Задача пока обрабатывается, результат недоступен.
	if task.Status == "in_progress" {
		return "", domain.ErrTaskInProgress
	}
	if task.Status == "failed" {
		return "", fmt.Errorf("%w: %s", domain.ErrTaskFailed, task.Error)
	}
	return task.Result, nil
}

func (s *TaskService) GetTaskStatus(ctx context.Context, id, userID string) (domain.Task, error) {
	return s.store.Get(ctx, id, userID)
}

func (s *TaskService) CompleteTask(ctx context.Context, id, result, processingError string) error {
	finished, err := s.store.Finish(ctx, id, result, processingError)
	if err != nil {
		return err
	}
	if !finished {
		return domain.ErrTaskNotFound
	}
	return nil
}
