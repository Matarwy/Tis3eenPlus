package kafka

import (
	"context"
	"errors"
	"testing"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
)

type eventProcessorFunc func(context.Context, models.Event) error

func (f eventProcessorFunc) ProcessEvent(ctx context.Context, event models.Event) error {
	return f(ctx, event)
}

func TestProcessPayload(t *testing.T) {
	payload := []byte(`{"match_id":1001,"type":"GOAL","seq":52,"score":"3-1","minute":78,"team":"home","player":"R. Silva"}`)

	t.Run("delivers decoded event", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		calls := 0
		processor := eventProcessorFunc(func(gotCtx context.Context, event models.Event) error {
			calls++
			if gotCtx != ctx {
				t.Fatal("expected the caller's context")
			}
			if event.MatchID != 1001 || event.Type != models.EventGoal ||
				event.Seq == nil || *event.Seq != 52 {
				t.Fatalf("unexpected event: %+v", event)
			}
			return nil
		})

		if err := processPayload(ctx, payload, processor); err != nil {
			t.Fatal(err)
		}
		if calls != 1 {
			t.Fatalf("expected one processor call, got %d", calls)
		}
	})

	t.Run("rejects malformed payload before processing", func(t *testing.T) {
		processor := eventProcessorFunc(func(context.Context, models.Event) error {
			t.Fatal("processor called for malformed payload")
			return nil
		})

		if err := processPayload(context.Background(), []byte(`{"match_id":`), processor); err == nil {
			t.Fatal("expected a decode error")
		}
	})

	t.Run("returns processor error", func(t *testing.T) {
		want := errors.New("processing failed")
		processor := eventProcessorFunc(func(context.Context, models.Event) error {
			return want
		})

		err := processPayload(context.Background(), payload, processor)
		if !errors.Is(err, want) {
			t.Fatalf("expected the processor error, got %v", err)
		}
	})
}
