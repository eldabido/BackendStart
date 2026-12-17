package postgres

import (
	"context"
	"database/sql"

	"github.com/google/uuid"
)

type Task struct {
	Status string
	Result string
}

type TaskStore struct {
	db *sql.DB
}

func NewTaskStore(db *sql.DB) *TaskStore {
	return &TaskStore{db: db}
}

func (s *TaskStore) Create(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO tasks (id, status)
		VALUES ($1::text::uuid, 'in_progress')
	`, id)
	return err
}

func (s *TaskStore) Get(ctx context.Context, id string) (Task, error) {
	taskID, err := uuid.Parse(id)
	if err != nil {
		return Task{}, sql.ErrNoRows
	}

	var task Task
	err = s.db.QueryRowContext(ctx, `
		SELECT status, result
		FROM tasks
		WHERE id = $1::text::uuid
	`, taskID.String()).Scan(&task.Status, &task.Result)
	return task, err
}

func (s *TaskStore) Delete(ctx context.Context, id string) error {
	// Удаление из базы.
	_, err := s.db.ExecContext(ctx, `
		DELETE FROM tasks
		WHERE id = $1::text::uuid AND status = 'in_progress'
	`, id)
	return err
}

func (s *TaskStore) Finish(ctx context.Context, id, result string) (bool, error) {
	taskID, err := uuid.Parse(id)
	if err != nil {
		return false, nil
	}

	updated, err := s.db.ExecContext(ctx, `
		UPDATE tasks
		SET result = CASE WHEN status = 'ready' THEN result ELSE $2 END,
		    status = 'ready'
		WHERE id = $1::text::uuid
	`, taskID.String(), result)
	if err != nil {
		return false, err
	}

	count, err := updated.RowsAffected()
	return count > 0, err
}
