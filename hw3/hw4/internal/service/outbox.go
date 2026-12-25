package service

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"time"

	"task-service1/internal/taskmessage"
	"task-service1/internal/domain"
)

func RunOutbox(ctx context.Context, store OutboxRepository, publisher TaskPublisher) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := publishNext(ctx, store, publisher); err != nil {
				log.Printf("publish outbox message: %v", err)
			}
		}
	}
}

func publishNext(ctx context.Context, store OutboxRepository, publisher TaskPublisher) error {
	readCtx, cancelRead := context.WithTimeout(ctx, 3*time.Second)
	id, payload, err := store.NextOutbox(readCtx)
	cancelRead()

	if errors.Is(err, domain.ErrOutboxEmpty) {
		return nil
	}
	if err != nil {
		return err
	}

	var message taskmessage.TaskMessage
	err = json.Unmarshal(payload, &message)
	if err == nil {
		publishCtx, cancelPublish := context.WithTimeout(ctx, 5*time.Second)
		err = publisher.Publish(publishCtx, message)
		cancelPublish()
	}

	writeCtx, cancelWrite := context.WithTimeout(ctx, 3*time.Second)
	defer cancelWrite()

	if err != nil {
		return errors.Join(err, store.RetryOutbox(writeCtx, id))
	}
	return store.MarkOutboxPublished(writeCtx, id)
}