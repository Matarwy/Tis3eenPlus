package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
	kafkago "github.com/segmentio/kafka-go"
)

const EventTopic = "match_updates"

type messageWriter interface {
	WriteMessages(context.Context, ...kafkago.Message) error
	Close() error
}

type Producer struct {
	writer messageWriter
}

// NewProducer creates a Kafka writer using the configured broker
func NewProducer(broker string) *Producer {
	writer := &kafkago.Writer{
		Addr:         kafkago.TCP(broker),
		Topic:        EventTopic,
		Balancer:     &kafkago.Hash{},
		RequiredAcks: kafkago.RequireOne,
		BatchTimeout: 5 * time.Millisecond,
		Compression:  kafkago.Lz4,
		Async:        false,
	}

	return &Producer{writer: writer}
}

// Publish sends one event to Kafka.
func (p *Producer) Publish(ctx context.Context, event models.Event) error {
	value, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("marshal event: %w", err)
	}

	key := strconv.FormatInt(event.MatchID, 10)

	err = p.writer.WriteMessages(ctx, kafkago.Message{
		Key:   []byte(key),
		Value: value,
	})
	if err != nil {
		return fmt.Errorf("publish event to Kafka: %w", err)
	}

	return nil
}

// PublishBatch sends events together and returns any per-message write errors.
func (p *Producer) PublishBatch(ctx context.Context, events []models.Event) ([]error, error) {
	if len(events) == 0 {
		return nil, nil
	}

	messages := make([]kafkago.Message, 0, len(events))
	for _, event := range events {
		value, err := json.Marshal(event)
		if err != nil {
			return nil, fmt.Errorf("marshal event: %w", err)
		}

		messages = append(messages, kafkago.Message{
			Key:   []byte(strconv.FormatInt(event.MatchID, 10)),
			Value: value,
		})
	}

	err := p.writer.WriteMessages(ctx, messages...)
	if err == nil {
		return nil, nil
	}

	var writeErrors kafkago.WriteErrors
	if errors.As(err, &writeErrors) {
		return []error(writeErrors), nil
	}

	return nil, fmt.Errorf("publish batch to Kafka: %w", err)
}

// Close releases the Kafka writer resources.
func (p *Producer) Close() error {
	return p.writer.Close()
}
