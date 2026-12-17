package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"task-service1/internal/taskmessage"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	amqpURL := os.Getenv("AMQP_URL")
	commitURL := os.Getenv("COMMIT_URL")
	commitToken := os.Getenv("COMMIT_TOKEN")
	if amqpURL == "" || commitURL == "" || commitToken == "" {
		return errors.New("AMQP_URL, COMMIT_URL and COMMIT_TOKEN are required")
	}

	conn, err := amqp.Dial(amqpURL)
	if err != nil {
		return fmt.Errorf("connect to RabbitMQ: %w", err)
	}
	defer conn.Close()

	channel, err := conn.Channel()
	if err != nil {
		return fmt.Errorf("open RabbitMQ channel: %w", err)
	}

	if _, err := channel.QueueDeclare(
		taskmessage.QueueName, true, false, false, false, nil,
	); err != nil {
		return fmt.Errorf("declare task queue: %w", err)
	}

	if err := channel.Qos(1, 0, false); err != nil {
		return fmt.Errorf("set prefetch count: %w", err)
	}

	deliveries, err := channel.Consume(
		taskmessage.QueueName, "", false, false, false, false, nil,
	)
	if err != nil {
		return fmt.Errorf("subscribe to task queue: %w", err)
	}

	client := &http.Client{Timeout: 5 * time.Second}

	for delivery := range deliveries {
		if err := handleDelivery(delivery, client, commitURL, commitToken); err != nil {
			return err
		}
	}

	return errors.New("RabbitMQ delivery channel closed")
}

func handleDelivery(
	delivery amqp.Delivery,
	client *http.Client,
	commitURL, commitToken string,
) error {
	var message taskmessage.TaskMessage
	if err := json.Unmarshal(delivery.Body, &message); err != nil {
		log.Printf("decode task message: %v", err)
		return delivery.Nack(false, false)
	}

	if message.TaskID == "" {
		log.Print("task message has no task_id")
		return delivery.Nack(false, false)
	}

	result, err := processImage(message.Input)
	if err != nil {
		log.Printf("process task %s: %v", message.TaskID, err)
		return delivery.Nack(false, false)
	}

	commit := taskmessage.CommitRequest{
		TaskID: message.TaskID,
		Result: result,
	}
	status, err := commitResult(client, commitURL, commitToken, commit)
	if err != nil || (status >= 500 && status < 600) {
		log.Printf("commit task %s failed: status=%d, error=%v", message.TaskID, status, err)
		time.Sleep(time.Second)
		return delivery.Nack(false, true)
	}

	switch status {
	case http.StatusNoContent:
		return delivery.Ack(false)
	case http.StatusNotFound:
		return delivery.Nack(false, false)
	default:
		return fmt.Errorf("commit task %s returned unexpected HTTP status %d", message.TaskID, status)
	}
}