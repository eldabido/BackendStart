package postgres

import (
	"context"
	"errors"
	"database/sql"

	"task-service1/internal/domain"
)

type UserStore struct {
	db *sql.DB
}

func NewUserStore(db *sql.DB) *UserStore {
	return &UserStore{db: db}
}

func (s *UserStore) Create(ctx context.Context, user domain.User) (bool, error) {
	// Добавляем пользователя уже через SQL.
	result, err := s.db.ExecContext(ctx, `
		INSERT INTO users (id, username, password_hash)
		VALUES ($1::text::uuid, $2, $3)
		ON CONFLICT (username) DO NOTHING
	`, user.ID, user.Username, user.PasswordHash)
	if err != nil {
		return false, err
	}

	count, err := result.RowsAffected()
	return count > 0, err
}

func (s *UserStore) Get(ctx context.Context, username string) (domain.User, error) {
	var user domain.User
	// Получаем пользователя уже через SQL.
	err := s.db.QueryRowContext(ctx, `
		SELECT id::text, username, password_hash
		FROM users
		WHERE username = $1
	`, username).Scan(&user.ID, &user.Username, &user.PasswordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.User{}, domain.ErrUserNotFound
	}
	return user, err
}
