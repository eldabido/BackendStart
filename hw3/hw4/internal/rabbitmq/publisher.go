package rabbitmq

import (
	"context"
	"encoding/json"
	"errors"
	amqp "github.com/rabbitmq/amqp091-go"
	"sync"
	"task-service1/internal/taskmessage"
)

// Отправляет задачи в RabbitMQ через общий канал.
type TaskPublisher struct {
	conn    *amqp.Connection
	channel *amqp.Channel
	mu      sync.Mutex
}

func NewTaskPublisher(amqpURL string) (*TaskPublisher, error) {
	conn, err := amqp.Dial(amqpURL)
	if err != nil {
		return nil, err
	}
	// Открываем канал для отправки сообщений внутри соединения с RabbitMQ.
	channel, err := conn.Channel()
	if err != nil {
		conn.Close()
		return nil, err
	}
	// Создаём очередь, если её ещё нет. Первый true сохраняет очередь при перезапуске RabbitMQ.
	_, err = channel.QueueDeclare(taskmessage.QueueName, true, false, false, false, nil)
	if err != nil {
		conn.Close()
		return nil, err
	}
	// Включаем подтверждения, чтобы RabbitMQ сообщал результат публикации.
	if err := channel.Confirm(false); err != nil {
		conn.Close()
		return nil, err
	}
	return &TaskPublisher{conn: conn, channel: channel}, nil
}

func (p *TaskPublisher) Publish(ctx context.Context, message taskmessage.TaskMessage) error {
	// Превращаем структуру задачи в JSON, который прочитает процессор.
	body, err := json.Marshal(message)
	if err != nil {
		return err
	}

	// HTTP-запросы могут публиковать задачи одновременно.
	// Мьютекс позволяет им по очереди отправлять сообщения через общий канал.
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
