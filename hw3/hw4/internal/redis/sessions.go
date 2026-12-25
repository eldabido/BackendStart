package redis

import (
	"context"
	"errors"
	"crypto/rand"
	"encoding/hex"

	"github.com/redis/go-redis/v9"

	"task-service1/internal/domain"
)

// Работает через Redis.

type SessionStore struct {
	client *redis.Client
}

func NewSessionStore(client *redis.Client) *SessionStore {
	return &SessionStore{client: client}
}

func (s *SessionStore) Create(ctx context.Context, userID string) (string, error) {
	code := make([]byte, 32)
	if _, err := rand.Read(code); err != nil {
		return "", err
	}
	token := hex.EncodeToString(code)
	if err := s.client.Set(ctx, "session:"+token, userID, 0).Err(); err != nil {
		return "", err
	}
	return token, nil
}

func (s *SessionStore) Get(ctx context.Context, token string) (domain.Session, error) {
	userID, err := s.client.Get(ctx, "session:"+token).Result()
		if errors.Is(err, redis.Nil) {
			return domain.Session{}, domain.ErrSessionNotFound
		}
	if err != nil {
		return domain.Session{}, err
	}
	return domain.Session{SessionID: token, UserID: userID}, nil
}
