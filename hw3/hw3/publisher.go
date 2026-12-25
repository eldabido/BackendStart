package main

import (
	"context"
	"encoding/json"
	"errors"
	amqp "github.com/rabbitmq/amqp091-go"
	"sync"
	"time"
	"task-service1/internal/taskmessage"
)

type TaskPublisher struct {
	conn *amqp.Connection
	channel *amqp.Channel
	mu sync.Mutex
	amqpURL    string // Для восстановки канала после перезапуска
	retryAfter time.Time
}

func (p *TaskPublisher) connect() error {
	conn, err := amqp.DialConfig(p.amqpURL, amqp.Config{
		Dial: amqp.DefaultDial(2 * time.Second),
	})
	if err != nil {
		return err
	}
	channel, err := conn.Channel()
	if err != nil {
		conn.Close()
		return err
	}
	_, err = channel.QueueDeclare(taskmessage.QueueName, true, false, false, false, nil)
	if err != nil {
		conn.Close()
		return err
	}
	if err := channel.Confirm(false); err != nil {
		conn.Close()
		return err
	}
	p.conn = conn
	p.channel = channel
	return nil
}

func NewTaskPublisher(amqpURL string) (*TaskPublisher, error) {
	p := &TaskPublisher{amqpURL: amqpURL}
	if err := p.connect(); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *TaskPublisher) Publish(ctx context.Context, message taskmessage.TaskMessage) error {
	body, err := json.Marshal(message)
	if (err != nil) {
		return err
	}

	p.mu.Lock()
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
	if (err != nil) {
		return err
	}
	acked, err := confirmation.WaitContext(ctx)
	if (err != nil) {
		return err
	}
	if (!acked) {
		return errors.New("RabbitMQ did not confirm the message")
	}
	return nil
}