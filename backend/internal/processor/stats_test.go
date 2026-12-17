package processor

import (
	"maps"
	"testing"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
	matchredis "github.com/Matarwy/Tis3eenPlus/backend/internal/redis"
	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"
)

func TestProcessEventRecordsEachOutcome(t *testing.T) {
	server := miniredis.RunT(t)
	client := goredis.NewClient(&goredis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	ctx := t.Context()
	const matchID int64 = 1001
	if err := client.HSet(ctx, matchredis.MatchKey(matchID),
		"score", "0-0", "minute", "0", "last_seq", "0",
	).Err(); err != nil {
		t.Fatalf("seed match state: %v", err)
	}

	goalSeq, goalMinute := int64(12), 78
	goal := models.Event{
		MatchID: matchID,
		Type:    models.EventGoal,
		EventID: "goal-12",
		Seq:     &goalSeq,
		Minute:  &goalMinute,
		Score:   "2-1",
		Team:    "home",
		Player:  "Test Player",
	}

	oldSeq, oldMinute := int64(11), 75
	oldUpdate := models.Event{
		MatchID: matchID,
		Type:    models.EventScoreUpdate,
		Seq:     &oldSeq,
		Minute:  &oldMinute,
		Score:   "1-1",
	}

	processor := NewRedisProcessor(client, nil)
	steps := []struct {
		name  string
		event models.Event
		want  map[string]string
	}{
		{"applied goal", goal, map[string]string{
			"events_applied": "1",
		}},
		{"stale score update", oldUpdate, map[string]string{
			"events_applied": "1",
			"events_stale":   "1",
		}},
		{"duplicate goal", goal, map[string]string{
			"events_applied":   "1",
			"events_stale":     "1",
			"events_duplicate": "1",
		}},
	}

	for _, step := range steps {
		if err := processor.ProcessEvent(ctx, step.event); err != nil {
			t.Fatalf("%s: process event: %v", step.name, err)
		}

		got, err := client.HGetAll(ctx, "stats:global").Result()
		if err != nil {
			t.Fatalf("%s: read counters: %v", step.name, err)
		}
		if !maps.Equal(got, step.want) {
			t.Fatalf("%s: counters = %v, want %v", step.name, got, step.want)
		}
	}
}
