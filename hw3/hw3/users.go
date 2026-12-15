package main

import (
	"encoding/json"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"net/http"
	"sync"
)

type User struct {
	ID           string
	Username     string
	PasswordHash []byte
}

type UserStore struct {
	users map[string]User
	mu    sync.Mutex
}

type credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func NewUserStore() *UserStore {
	userStore := &UserStore{
		users: make(map[string]User),
	}
	return userStore
}

func (s *UserStore) Create(user User) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.users[user.Username]; exists {
		return false
	}
	s.users[user.Username] = user
	return true
}

func (s *UserStore) Get(username string) (User, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, exists := s.users[username]
	return user, exists
}

func registerHandler(w http.ResponseWriter, r *http.Request, store *UserStore) {
	var input credentials
	err := json.NewDecoder(r.Body).Decode(&input)
	if err != nil || input.Username == "" || input.Password == "" {
		http.Error(w, "invalid registration data", http.StatusBadRequest)
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)

	if err == bcrypt.ErrPasswordTooLong {
		http.Error(w, "password exceeds 72 bytes", http.StatusBadRequest)
		return
	} else if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	id := uuid.NewString()
	if (!store.Create(User{ID: id, Username: input.Username, PasswordHash: hash})) {
		http.Error(w, "user already exists", http.StatusConflict)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func loginHandler(w http.ResponseWriter, r *http.Request, users *UserStore, sessions *SessionStore) {
	var input credentials
	err := json.NewDecoder(r.Body).Decode(&input)
	if err != nil || input.Password == "" {
		http.Error(w, "invalid registration data", http.StatusBadRequest)
		return
	}

	user, ok := users.Get(input.Username)
	if !ok {
		http.Error(w, "invalid credentials", http.StatusUnauthorized)
		return
	}
	err = bcrypt.CompareHashAndPassword(user.PasswordHash, []byte(input.Password))
	if err != nil {
		http.Error(w, "invalid credentials", http.StatusUnauthorized)
		return
	}

	token, err := sessions.Create(user.ID)
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"token": token})
}
