package kafka

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
	kafkago "github.com/segmentio/kafka-go"
)

const EventTopic = "match_updates"

type Producer struct {
	writer *kafkago.Writer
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

// Close releases the Kafka writer resources.
func (p *Producer) Close() error {
	return p.writer.Close()
}
