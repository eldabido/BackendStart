package main

import (
	"context"
	"encoding/json"
	"errors"
	amqp "github.com/rabbitmq/amqp091-go"
	"sync"
	"task-service1/internal/taskmessage"
)

type TaskPublisher struct {
	conn *amqp.Connection
	channel *amqp.Channel
	mu sync.Mutex
}

func NewTaskPublisher(amqpURL string) (*TaskPublisher, error) {
	conn, err := amqp.Dial(amqpURL)
	if err != nil {
		return nil, err
	}
	channel, err := conn.Channel()
	if err != nil {
		conn.Close()
		return nil, err
	}
	_, err = channel.QueueDeclare(taskmessage.QueueName, true, false, false, false, nil)
	if err != nil {
		conn.Close()
		return nil, err
	}
	if err := channel.Confirm(false); err != nil {
		conn.Close()
		return nil, err
	}
	return &TaskPublisher{conn: conn, channel: channel}, nil
}

func (p *TaskPublisher) Publish(ctx context.Context, message taskmessage.TaskMessage) error {
	body, err := json.Marshal(message)
	if (err != nil) {
		return err
	}

	p.mu.Lock()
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