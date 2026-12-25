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
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	// Читаем адрес RabbitMQ, адрес API и общий токен.
	amqpURL := os.Getenv("AMQP_URL")
	completeURL := os.Getenv("COMPLETE_URL")
	completeToken := os.Getenv("COMPLETE_TOKEN")
	if amqpURL == "" || completeURL == "" || completeToken == "" {
		return errors.New("AMQP_URL, COMPLETE_URL and COMPLETE_TOKEN are required")
	}

	// Ограничиваем время HTTP-запроса
	client := &http.Client{Timeout: 5 * time.Second}

	// Отдельный сервер для метрик.
	metricsMux := http.NewServeMux()
	metricsMux.Handle("GET /metrics", promhttp.Handler())
	// Сервер для метрик.
	go func() {
		if err := http.ListenAndServe(":2112", metricsMux); err != nil {
			log.Fatalf("metrics server: %v", err)
		}
	}()
	for {
		if err := consume(amqpURL, client, completeURL, completeToken); err != nil {
			log.Printf("RabbitMQ consumer stopped: %v", err)
		}
		time.Sleep(time.Second)
	}
}

func consume(amqpURL string, client *http.Client, completeURL, completeToken string) error {
	conn, err := amqp.Dial(amqpURL)
	if err != nil {
		return fmt.Errorf("connect to RabbitMQ: %w", err)
	}
	defer conn.Close()

	channel, err := conn.Channel()
	if err != nil {
		return fmt.Errorf("open RabbitMQ channel: %w", err)
	}
	// Объявляем очередь, в которую API отправляет задачи.
	if _, err := channel.QueueDeclare(
		taskmessage.QueueName, true, false, false, false, nil,
	); err != nil {
		return fmt.Errorf("declare task queue: %w", err)
	}
	// RabbitMQ выдаёт этому потребителю максимум одну задачу.
	if err := channel.Qos(1, 0, false); err != nil {
		return fmt.Errorf("set prefetch count: %w", err)
	}
	// Подписываемся на очередь.
	deliveries, err := channel.Consume(
		taskmessage.QueueName, "", false, false, false, false, nil,
	)
	if err != nil {
		return fmt.Errorf("subscribe to task queue: %w", err)
	}

	for delivery := range deliveries {
		if err := handleDelivery(delivery, client, completeURL, completeToken); err != nil {
			return err
		}
	}

	return errors.New("RabbitMQ delivery channel closed")
}

func handleDelivery(
	delivery amqp.Delivery,
	client *http.Client,
	completeURL, completeToken string,
) error {
	var message taskmessage.TaskMessage
	// Читаем JSON из сообщения, некорректное сообщение отклоняем.
	if err := json.Unmarshal(delivery.Body, &message); err != nil {
		log.Printf("decode task message: %v", err)
		return delivery.Nack(false, false)
	}

	if message.TaskID == "" {
		log.Print("task message has no task_id")
		return delivery.Nack(false, false)
	}

	// Сбор метрики, замеряем время.
	startedAt := time.Now()
	result, err := processImage(message.Input)
	imageProcessingDuration.Observe(time.Since(startedAt).Seconds())
	complete := taskmessage.CompleteRequest{TaskID: message.TaskID}
	if err != nil {
		log.Printf("process task %s: %v", message.TaskID, err)
		complete.Error = err.Error()
	} else {
		complete.Result = result
		// Счетчик успешных фильтров.
		imageFiltersApplied.WithLabelValues(message.Input.Filter.Name).Inc()
	}
	status, err := completeResult(client, completeURL, completeToken, complete)
	if err != nil || (status >= 500 && status < 600) {
		log.Printf("complete task %s failed: status=%d, error=%v", message.TaskID, status, err)
		time.Sleep(time.Second)
		return delivery.Nack(false, true)
	}

	switch status {
	case http.StatusNoContent:
		return delivery.Ack(false)
	case http.StatusNotFound:
		return delivery.Nack(false, false)
	default:
		return fmt.Errorf("complete task %s returned unexpected HTTP status %d", message.TaskID, status)
	}
}