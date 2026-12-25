package rabbitmq

import (
	"context"
	"encoding/json"
	"errors"
	amqp "github.com/rabbitmq/amqp091-go"
	"sync"
	"time"
	"task-service1/internal/taskmessage"
)

// Отправляет задачи в RabbitMQ через общий канал.
type TaskPublisher struct {
	conn    *amqp.Connection
	channel *amqp.Channel
	mu      sync.Mutex
	amqpURL    string // Для восстановки канала после перезапуска
	retryAfter time.Time
}

func NewTaskPublisher(amqpURL string) (*TaskPublisher, error) {
	if amqpURL == "" {
		return nil, errors.New("AMQP_URL is required")
	}
	if _, err := amqp.ParseURI(amqpURL); err != nil {
		return nil, err
	}
	return &TaskPublisher{amqpURL: amqpURL}, nil
}

func (p *TaskPublisher) connect() error {
	conn, err := amqp.DialConfig(p.amqpURL, amqp.Config{
		Dial: amqp.DefaultDial(2 * time.Second),
	})
	if err != nil {
		return err
	}
	// Открываем канал для отправки сообщений внутри соединения с RabbitMQ.
	channel, err := conn.Channel()
	if err != nil {
		conn.Close()
		return err
	}
	// Создаём очередь, если её ещё нет. Первый true сохраняет очередь при перезапуске RabbitMQ.
	_, err = channel.QueueDeclare(taskmessage.QueueName, true, false, false, false, nil)
	if err != nil {
		conn.Close()
		return err
	}
	// Включаем подтверждения, чтобы RabbitMQ сообщал результат публикации.
	if err := channel.Confirm(false); err != nil {
		conn.Close()
		return err
	}
	p.conn = conn
	p.channel = channel
	return nil
}

func (p *TaskPublisher) Publish(ctx context.Context, message taskmessage.TaskMessage) error {
	// Превращаем структуру задачи в JSON, который прочитает процессор.
	body, err := json.Marshal(message)
	if err != nil {
		return err
	}

	// Под одним мьютексом проверяем канал, при необходимости пересоздаём его и отправляем сообщение.
	p.mu.Lock()
	// Здесь проверяем подключение RabbitMQ и обрабатываем ситуацию его отключения.
	if p.conn == nil || p.conn.IsClosed() || p.channel == nil || p.channel.IsClosed() {
		if time.Now().Before(p.retryAfter) {
			p.mu.Unlock()
			return errors.New("RabbitMQ reconnect pending")
		}

		if p.conn != nil && !p.conn.IsClosed() {
			_ = p.conn.CloseDeadline(time.Now().Add(time.Second))
		}
		p.conn, p.channel = nil, nil

		if err := p.connect(); err != nil {
			p.retryAfter = time.Now().Add(time.Second)
			p.mu.Unlock()
			return err
		}
	}

	if err := ctx.Err(); err != nil {
		p.mu.Unlock()
		return err
	}

	confirmation, err := p.channel.PublishWithDeferredConfirmWithContext(
		ctx,
		"",
		taskmessage.QueueName,
		false,
		false,
		amqp.Publishing{
			Body:         body,
			ContentType:  "application/json",
			DeliveryMode: amqp.Persistent,
		},
	)
	p.mu.Unlock()
	if err != nil {
		return err
	}
	// Ждём подтверждение именно для этого сообщения. Канал уже разблокирован,
	// поэтому другие запросы в это время могут отправлять свои задачи.
	acked, err := confirmation.WaitContext(ctx)
	if err != nil {
		return err
	}
	if !acked {
		return errors.New("RabbitMQ did not confirm the message")
	}
	return nil
}
