package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"task-service1/internal/domain"
	"task-service1/internal/service"
)

type credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// Регистрация.
func registerHandler(w http.ResponseWriter, r *http.Request, auth *service.AuthService) {
	var input credentials
	err := json.NewDecoder(r.Body).Decode(&input)
	if err != nil || input.Username == "" || input.Password == "" {
		http.Error(w, "invalid registration data", http.StatusBadRequest)
		return
	}

	created, err := auth.Register(r.Context(), input.Username, input.Password)
	if errors.Is(err, domain.ErrPasswordTooLong) {
		http.Error(w, "password exceeds 72 bytes", http.StatusBadRequest)
		return
	} else if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	if !created {
		http.Error(w, "user already exists", http.StatusConflict)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

// Авторизация.
func loginHandler(w http.ResponseWriter, r *http.Request, auth *service.AuthService) {
	var input credentials
	err := json.NewDecoder(r.Body).Decode(&input)
	if err != nil || input.Password == "" {
		http.Error(w, "invalid registration data", http.StatusBadRequest)
		return
	}

	token, err := auth.Login(r.Context(), input.Username, input.Password)
	if errors.Is(err, domain.ErrInvalidCredentials) {
		http.Error(w, "invalid credentials", http.StatusUnauthorized)
		return
	}
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"token": token})
}
