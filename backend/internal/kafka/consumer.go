package kafka

import (
	"context"
	"fmt"

	kafkago "github.com/segmentio/kafka-go"
)

type messageReader interface {
	FetchMessage(ctx context.Context) (kafkago.Message, error)
	CommitMessages(ctx context.Context, messages ...kafkago.Message) error
}

func consumeOne(ctx context.Context, reader messageReader, processor EventProcessor) error {
	message, err := reader.FetchMessage(ctx)
	if err != nil {
		return fmt.Errorf("fetch Kafka message: %w", err)
	}

	if err := processPayload(ctx, message.Value, processor); err != nil {
		return fmt.Errorf("process Kafka message at partition %d offset %d: %w",
			message.Partition, message.Offset, err)
	}

	if err := reader.CommitMessages(ctx, message); err != nil {
		return fmt.Errorf("commit Kafka message at partition %d offset %d: %w",
			message.Partition, message.Offset, err)
	}

	return nil
}

func Run(ctx context.Context, reader messageReader, processor EventProcessor) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		if err := consumeOne(ctx, reader, processor); err != nil {
			return err
		}
	}
}
