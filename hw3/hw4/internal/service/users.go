package service

import (
	"context"
	"database/sql"
	"errors"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"task-service1/internal/postgres"
	"task-service1/internal/redis"
)

var ErrPasswordTooLong = bcrypt.ErrPasswordTooLong
var ErrInvalidCredentials = errors.New("invalid credentials")

// Логика регистрации.
func Register(ctx context.Context, username, password string, store *postgres.UserStore) (bool, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)

	if err != nil {
		return false, err
	}

	id := uuid.NewString()
	return store.Create(ctx, postgres.User{
		ID:           id,
		Username:     username,
		PasswordHash: hash,
	})
}

// Логика входа.
func Login(ctx context.Context, username, password string, users *postgres.UserStore, sessions *redis.SessionStore) (string, error) {
	user, err := users.Get(ctx, username)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrInvalidCredentials
	}
	if err != nil {
		return "", err
	}
	err = bcrypt.CompareHashAndPassword(user.PasswordHash, []byte(password))
	if err != nil {
		return "", ErrInvalidCredentials
	}

	return sessions.Create(ctx, user.ID)
}
