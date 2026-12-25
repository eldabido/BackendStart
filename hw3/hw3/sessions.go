package main

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"sync"
	"net/http"
	"context"
)

type userIDContextKey struct{}

type Session struct {
	SessionID string
	UserID    string
}

type SessionStore struct {
	sessions map[string]Session
	mu       sync.Mutex
}

func NewSessionStore() *SessionStore {
	sessionStore := &SessionStore{
		sessions: make(map[string]Session),
	}
	return sessionStore
}

func (s *SessionStore) Create(userID string) (string, error) {
	code := make([]byte, 32)
	if _, err := rand.Read(code); err != nil {
		return "", err
	}
	token := hex.EncodeToString(code)
	s.mu.Lock()
	defer s.mu.Unlock()

	s.sessions[token] = Session{SessionID: token, UserID: userID}
	return token, nil
}

func (s *SessionStore) Get(token string) (Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, exists := s.sessions[token]
	return session, exists
}

func requireAuth(sessions *SessionStore, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		auth := strings.Fields(r.Header.Get("Authorization"))
		if len(auth) != 2 || !strings.EqualFold(auth[0], "Bearer") {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "invalid credentials", http.StatusUnauthorized)
			return
		}

		session, ok := sessions.Get(auth[1])
		if !ok {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		ctx := context.WithValue(r.Context(), userIDContextKey{}, session.UserID)
		next(w, r.WithContext(ctx))
	}
}
