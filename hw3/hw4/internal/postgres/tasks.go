package postgres

import (
	"context"
	"database/sql"
	"task-service1/internal/domain"
	"errors"

	"github.com/google/uuid"
)

type TaskStore struct {
	db *sql.DB
}

func NewTaskStore(db *sql.DB) *TaskStore {
	return &TaskStore{db: db}
}

// Create сохраняет задачу с владельцем и сообщение с картинкой и фильтром.
func (s *TaskStore) Create(ctx context.Context, id, userID string, payload []byte) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO tasks (id, status, user_id)
		VALUES ($1::text::uuid, 'in_progress', $2::text::uuid)
	`, id, userID); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO task_outbox (task_id, payload)
		VALUES ($1::text::uuid, $2)
	`, id, payload); err != nil {
		return err
	}

	return tx.Commit()

}

func (s *TaskStore) Get(ctx context.Context, id, userID string) (domain.Task, error) {
	taskID, err := uuid.Parse(id)
	if err != nil {
		return domain.Task{}, domain.ErrTaskNotFound
	}

	var task domain.Task
	err = s.db.QueryRowContext(ctx, `
		SELECT status, result, error_message
		FROM tasks
		WHERE id = $1::text::uuid AND user_id = $2::text::uuid
	`, taskID.String(), userID).Scan(&task.Status, &task.Result, &task.Error)

	if errors.Is(err, sql.ErrNoRows) {
		return domain.Task{}, domain.ErrTaskNotFound
	}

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

func (s *TaskStore) Finish(ctx context.Context, id, result, processingError string) (bool, error) {
	taskID, err := uuid.Parse(id)
	if err != nil {
		return false, nil
	}
	status := "ready"
	if processingError != "" {
		status = "failed"
	}

	updated, err := s.db.ExecContext(ctx, `
		UPDATE tasks
		SET result = CASE WHEN status = 'in_progress' THEN $2 ELSE result END,
		    error_message = CASE WHEN status = 'in_progress' THEN $3 ELSE error_message END,
		    status = CASE WHEN status = 'in_progress' THEN $4 ELSE status END
		WHERE id = $1::text::uuid
	`, taskID.String(), result, processingError, status)
	if err != nil {
		return false, err
	}

	count, err := updated.RowsAffected()
	return count > 0, err
}

func (s *TaskStore) NextOutbox(ctx context.Context) (string, []byte, error) {
	var id string
	var payload []byte
	err := s.db.QueryRowContext(ctx, `
		SELECT o.task_id::text, o.payload
		FROM task_outbox o
		JOIN tasks t ON t.id = o.task_id
		WHERE t.status = 'in_progress'
			AND o.next_attempt_at <= now()
		ORDER BY o.next_attempt_at, o.task_id
		LIMIT 1
	`).Scan(&id, &payload)

	if (err == sql.ErrNoRows) {
		return "", nil, domain.ErrOutboxEmpty
	}
	return id, payload, err
}

func (s *TaskStore) MarkOutboxPublished(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE task_outbox
		SET published_at = now(),
				next_attempt_at = now() + interval '1 minute'
		WHERE task_id = $1::text::uuid
	`, id)
	return err
}

func (s *TaskStore) RetryOutbox(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE task_outbox
		SET next_attempt_at = now() + interval '1 second'
		WHERE task_id = $1::text::uuid
	`, id)
	return err
}
