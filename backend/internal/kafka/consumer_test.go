package kafka

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
	kafkago "github.com/segmentio/kafka-go"
)

type recordingReader struct {
	message   kafkago.Message
	calls     []string
	committed []kafkago.Message
}

func (r *recordingReader) FetchMessage(_ context.Context) (kafkago.Message, error) {
	r.calls = append(r.calls, "fetch")
	return r.message, nil
}

func (r *recordingReader) CommitMessages(_ context.Context, messages ...kafkago.Message) error {
	r.calls = append(r.calls, "commit")
	r.committed = append(r.committed, messages...)
	return nil
}

func TestConsumeOne(t *testing.T) {
	message := kafkago.Message{
		Topic:     "match_updates",
		Partition: 3,
		Offset:    42,
		Value:     []byte(`{"match_id":1001,"type":"SCORE_UPDATE","score":"3-1","minute":78,"seq":52}`),
	}

	t.Run("commits fetched message after processing", func(t *testing.T) {
		reader := &recordingReader{message: message}
		processor := eventProcessorFunc(func(_ context.Context, event models.Event) error {
			reader.calls = append(reader.calls, "process")
			if event.MatchID != 1001 {
				t.Fatalf("expected match ID 1001, got %d", event.MatchID)
			}
			return nil
		})

		if err := consumeOne(context.Background(), reader, processor); err != nil {
			t.Fatal(err)
		}

		wantCalls := []string{"fetch", "process", "commit"}
		if !slices.Equal(reader.calls, wantCalls) {
			t.Fatalf("calls = %v, want %v", reader.calls, wantCalls)
		}
		if len(reader.committed) != 1 {
			t.Fatalf("expected one committed message, got %d", len(reader.committed))
		}
		got := reader.committed[0]
		if got.Topic != message.Topic || got.Partition != message.Partition ||
			got.Offset != message.Offset {
			t.Fatalf("committed unexpected topic, partition, or offset: %+v", got)
		}
	})

	t.Run("leaves offset uncommitted when processing fails", func(t *testing.T) {
		reader := &recordingReader{message: message}
		wantErr := errors.New("processing failed")
		processor := eventProcessorFunc(func(_ context.Context, _ models.Event) error {
			reader.calls = append(reader.calls, "process")
			return wantErr
		})

		err := consumeOne(context.Background(), reader, processor)
		if !errors.Is(err, wantErr) {
			t.Fatalf("expected the processing error, got %v", err)
		}

		wantCalls := []string{"fetch", "process"}
		if !slices.Equal(reader.calls, wantCalls) {
			t.Fatalf("calls = %v, want %v", reader.calls, wantCalls)
		}
	})
}

func TestRun(t *testing.T) {
	t.Run("stops on processing failure", func(t *testing.T) {
		reader := &recordingReader{
			message: kafkago.Message{
				Value: []byte(`{"match_id":1001,"type":"SCORE_UPDATE","score":"3-1","minute":78,"seq":52}`),
			},
		}
		wantErr := errors.New("processing failed")
		processor := eventProcessorFunc(func(_ context.Context, _ models.Event) error {
			reader.calls = append(reader.calls, "process")
			if !slices.Equal(reader.calls, []string{"fetch", "process"}) {
				t.Fatalf("unexpected calls before processing: %v", reader.calls)
			}
			return wantErr
		})

		err := Run(context.Background(), reader, processor)
		if !errors.Is(err, wantErr) {
			t.Fatalf("expected the processing error, got %v", err)
		}

		wantCalls := []string{"fetch", "process"}
		if !slices.Equal(reader.calls, wantCalls) {
			t.Fatalf("calls = %v, want %v", reader.calls, wantCalls)
		}
	})

	t.Run("canceled context prevents first fetch", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		reader := &recordingReader{}
		processor := eventProcessorFunc(func(context.Context, models.Event) error {
			t.Fatal("processor called with an already canceled context")
			return nil
		})

		err := Run(ctx, reader, processor)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
		if len(reader.calls) != 0 {
			t.Fatalf("expected no reader calls, got %v", reader.calls)
		}
	})
}
func TestConsumeOneRetriesAfterProcessingRecovery(t *testing.T) {
	message := kafkago.Message{
		Topic:     "match_updates",
		Partition: 3,
		Offset:    42,
		Value:     []byte(`{"match_id":1001,"type":"SCORE_UPDATE","score":"3-1","minute":78,"seq":52}`),
	}

	reader := &recordingReader{message: message}
	saveAttempts := 0

	processor := eventProcessorFunc(func(_ context.Context, _ models.Event) error {
		saveAttempts++
		if saveAttempts == 1 {
			return errors.New("database unavailable")
		}
		return nil
	})

	// First attempt: database unavailable, so the offset must remain uncommitted.
	err := consumeOne(context.Background(), reader, processor)
	if err == nil {
		t.Fatal("expected the first processing attempt to fail")
	}
	if len(reader.committed) != 0 {
		t.Fatalf("committed %d messages after failed processing, want 0",
			len(reader.committed))
	}

	// Second attempt: persistence recovers and the same message is processed.
	if err := consumeOne(context.Background(), reader, processor); err != nil {
		t.Fatalf("retry after recovery failed: %v", err)
	}

	if saveAttempts != 2 {
		t.Fatalf("processing attempts = %d, want 2", saveAttempts)
	}
	if len(reader.committed) != 1 {
		t.Fatalf("committed messages = %d, want 1", len(reader.committed))
	}
	if reader.committed[0].Offset != message.Offset {
		t.Fatalf("committed offset = %d, want %d",
			reader.committed[0].Offset, message.Offset)
	}
}
