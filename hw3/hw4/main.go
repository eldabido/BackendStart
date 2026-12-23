package main

import (
	"log"
	"net/http"
	"os"
	"context"

	"task-service1/internal/httpapi"
	"task-service1/internal/postgres"
	"task-service1/internal/rabbitmq"
	"task-service1/internal/redis"
	"task-service1/internal/service"
)

func main() {
	// Подключение базы данных.
	db, err := postgres.OpenPostgres(os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatalf("Failed to prepare PostgreSQL: %v", err)
	}
	defer db.Close()

	redisClient, err := redis.OpenRedis(os.Getenv("REDIS_ADDR"))
	if err != nil {
		log.Fatalf("Failed to connect to Redis: %v", err)
	}
	defer redisClient.Close()

	taskStore := postgres.NewTaskStore(db)
	userStore := postgres.NewUserStore(db)
	sessionStore := redis.NewSessionStore(redisClient)
	amqp_url := os.Getenv("AMQP_URL")
	taskPublisher, err := rabbitmq.NewTaskPublisher(amqp_url)
	if err != nil {
		log.Println("err with task publisher")
		return
	}
	completeToken := os.Getenv("COMPLETE_TOKEN")

	taskService := service.NewTaskService(taskStore)
	authService := service.NewAuthService(userStore, sessionStore)

	go service.RunOutbox(context.Background(), taskStore, taskPublisher)

	mux := httpapi.NewRouter(taskService, authService, completeToken)

	log.Println("Server is running on port 8000")
	if err := http.ListenAndServe(":8000", mux); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
