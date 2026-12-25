package domain

import "errors"

var (
	ErrTaskNotFound       = errors.New("task not found")
	ErrUserNotFound       = errors.New("user not found")
	ErrSessionNotFound    = errors.New("session not found")
	ErrOutboxEmpty        = errors.New("no outbox message due")
	ErrTaskInProgress     = errors.New("task is running")
	ErrTaskFailed         = errors.New("task failed")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrPasswordTooLong    = errors.New("password exceeds 72 bytes")
)