package domain

type Task struct {
	Status string
	Result string
	Error string
}

type User struct {
	ID           string
	Username     string
	PasswordHash []byte
}

type Session struct {
	SessionID string
	UserID    string
}