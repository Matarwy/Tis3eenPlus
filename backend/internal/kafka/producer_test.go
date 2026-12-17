package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
	kafkago "github.com/segmentio/kafka-go"
)

type recordingWriter struct {
	messages []kafkago.Message
	err      error
}

func (w *recordingWriter) WriteMessages(
	_ context.Context,
	messages ...kafkago.Message,
) error {
	w.messages = append(w.messages, messages...)
	return w.err
}

func (w *recordingWriter) Close() error {
	return nil
}

func TestPublishUsesMatchIDAsKafkaKey(t *testing.T) {
	writer := &recordingWriter{}
	producer := &Producer{writer: writer}

	event := models.Event{
		MatchID: 1001,
		Score:   "2-1",
	}

	if err := producer.Publish(context.Background(), event); err != nil {
		t.Fatal(err)
	}

	if len(writer.messages) != 1 {
		t.Fatalf("messages = %d, want 1", len(writer.messages))
	}

	message := writer.messages[0]

	if string(message.Key) != "1001" {
		t.Fatalf("key = %q, want 1001", message.Key)
	}

	if message.Topic != "" {
		t.Fatalf("message topic = %q, want empty (writer topic is configured)", message.Topic)
	}

	var got models.Event
	if err := json.Unmarshal(message.Value, &got); err != nil {
		t.Fatal(err)
	}

	if got.MatchID != event.MatchID || got.Score != event.Score {
		t.Fatalf("event = %+v, want %+v", got, event)
	}
}

func TestPublishBatchUsesMatchIDAsKafkaKey(t *testing.T) {
	writer := &recordingWriter{}
	producer := &Producer{writer: writer}

	events := []models.Event{
		{MatchID: 1001, Score: "1-0"},
		{MatchID: 1002, Score: "0-1"},
		{MatchID: 1001, Score: "2-0"},
	}

	perMessageErrors, err := producer.PublishBatch(context.Background(), events)
	if err != nil {
		t.Fatal(err)
	}
	if len(perMessageErrors) != 0 {
		t.Fatalf("per-message errors = %v, want none", perMessageErrors)
	}

	gotKeys := make([]string, len(writer.messages))
	for i, message := range writer.messages {
		gotKeys[i] = string(message.Key)
	}

	wantKeys := []string{"1001", "1002", "1001"}
	if !reflect.DeepEqual(gotKeys, wantKeys) {
		t.Fatalf("keys = %v, want %v", gotKeys, wantKeys)
	}
}

func TestPublishReturnsWriterError(t *testing.T) {
	wantErr := errors.New("kafka unavailable")
	writer := &recordingWriter{err: wantErr}
	producer := &Producer{writer: writer}

	err := producer.Publish(context.Background(), models.Event{MatchID: 1001})
	if !errors.Is(err, wantErr) {
		t.Fatalf("error = %v, want %v", err, wantErr)
	}
}
