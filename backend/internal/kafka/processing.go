package kafka

import (
	"context"
	"fmt"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
)

type EventProcessor interface {
	ProcessEvent(ctx context.Context, event models.Event) error
}

func processPayload(ctx context.Context, payload []byte, processor EventProcessor) error {
	event, err := decodeEvent(payload)
	if err != nil {
		return err
	}

	if err := processor.ProcessEvent(ctx, event); err != nil {
		return fmt.Errorf("process Kafka event for match %d: %w", event.MatchID, err)
	}

	return nil
}
