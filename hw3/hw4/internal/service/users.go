package service

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"task-service1/internal/domain"
)

type AuthService struct {
	users    UserRepository
	sessions SessionRepository
}

func NewAuthService(users UserRepository, sessions SessionRepository) *AuthService {
	return &AuthService{users: users, sessions: sessions}
}

func (s *AuthService) UserIDByToken(ctx context.Context, token string) (string, error) {
	session, err := s.sessions.Get(ctx, token)
	if err != nil {
		return "", err
	}
	return session.UserID, nil
}

// Логика регистрации.
func (s *AuthService) Register(ctx context.Context, username, password string) (bool, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if (errors.Is(err, bcrypt.ErrPasswordTooLong)) {
		return false, domain.ErrPasswordTooLong
	}

	if err != nil {
		return false, err
	}

	id := uuid.NewString()
	return s.users.Create(ctx, domain.User{
		ID:           id,
		Username:     username,
		PasswordHash: hash,
	})
}

// Логика входа.
func (s *AuthService) Login(ctx context.Context, username, password string) (string, error) {
	user, err := s.users.Get(ctx, username)
	if (errors.Is(err, domain.ErrUserNotFound)) {
		return "", domain.ErrInvalidCredentials
	}
	if err != nil {
		return "", err
	}
	err = bcrypt.CompareHashAndPassword(user.PasswordHash, []byte(password))
	if err != nil {
		return "", domain.ErrInvalidCredentials
	}

	return s.sessions.Create(ctx, user.ID)
}
