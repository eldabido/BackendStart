package service

import (
	"context"

	"task-service1/internal/domain"
	"task-service1/internal/taskmessage"
)

type TaskRepository interface {
	// Create атомарно сохраняет задачу и сообщение для outbox.
	Create(ctx context.Context, id, userID string, payload []byte) error
	Get(ctx context.Context, id, userID string) (domain.Task, error)
	Finish(ctx context.Context, id, result, processingError string) (bool, error)
}

type UserRepository interface {
	Create(ctx context.Context, user domain.User) (bool, error)
	Get(ctx context.Context, username string) (domain.User, error)
}

type SessionRepository interface {
	Create(ctx context.Context, userID string) (string, error)
	Get(ctx context.Context, token string) (domain.Session, error)
}

type OutboxRepository interface {
	NextOutbox(ctx context.Context) (string, []byte, error)
	MarkOutboxPublished(ctx context.Context, id string) error
	RetryOutbox(ctx context.Context, id string) error
}

type TaskPublisher interface {
	Publish(ctx context.Context, message taskmessage.TaskMessage) error
}
