package processor

import (
	"context"
	"maps"
	"os"
	"testing"
	"time"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
	matchredis "github.com/Matarwy/Tis3eenPlus/backend/internal/redis"
)

func TestLateSecondYellowIsCountedOnce(t *testing.T) {
	addr := os.Getenv("REDIS_TEST_ADDR")
	if addr == "" {
		t.Skip("set REDIS_TEST_ADDR to run against local Redis")
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	client, err := matchredis.NewClient(ctx, addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })

	matchID := time.Now().UnixNano()
	key := matchredis.MatchKey(matchID)
	seenKey := matchredis.MatchSeenKey(matchID)
	eventsKey := matchredis.MatchEventsKey(matchID)
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := client.Del(cleanupCtx, key, seenKey, eventsKey).Err(); err != nil {
			t.Errorf("delete test keys: %v", err)
		}
	})

	if err := client.HSet(ctx, key,
		"score", "2-1", "minute", "78", "last_seq", "12",
		"yh", "0", "rh", "0", "ya", "1", "ra", "0",
	).Err(); err != nil {
		t.Fatal(err)
	}

	goalMinute := 78
	goal := models.Event{
		Type:    models.EventGoal,
		Team:    "home",
		Player:  "Test Player",
		EventID: "goal-12",
		Score:   "2-1",
		Minute:  &goalMinute,
	}
	goalJSON, err := timelinePayload(goal, 12)
	if err != nil {
		t.Fatal(err)
	}

	goalApplied, err := updateMatchState(
		ctx, client, matchID, 12, goal.Score, goalMinute,
		"", "1", goal.EventID, goalJSON,
	)
	if err != nil || !goalApplied {
		t.Fatalf("store goal: applied = %v, err = %v", goalApplied, err)
	}

	cardMinute := 70
	event := models.Event{
		Type:    models.EventRedCard,
		Team:    "away",
		Reason:  "SECOND_YELLOW",
		EventID: "late-second-yellow",
		Score:   "1-1",
		Minute:  &cardMinute,
	}

	cardJSON, err := timelinePayload(event, 11)
	if err != nil {
		t.Fatal(err)
	}

	cardFields, err := cardCounterFields(event)
	if err != nil {
		t.Fatal(err)
	}

	applied, err := updateMatchState(
		ctx, client, matchID, 11, event.Score, cardMinute, "", "1", event.EventID, cardJSON, cardFields...,
	)
	if err != nil || !applied {
		t.Fatalf("first delivery: applied = %v, err = %v", applied, err)
	}

	applied, err = updateMatchState(
		ctx, client, matchID, 11, event.Score, cardMinute, "", "1", event.EventID, cardJSON, cardFields...,
	)
	if err != nil || applied {
		t.Fatalf("duplicate delivery: applied = %v, err = %v", applied, err)
	}

	got, err := client.HGetAll(ctx, key).Result()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"score": "2-1", "minute": "78", "last_seq": "12",
		"yh": "0", "rh": "0", "ya": "2", "ra": "1",
	}
	if !maps.Equal(got, want) {
		t.Fatalf("match state = %v, want %v", got, want)
	}
	entries, err := client.LRange(ctx, eventsKey, 0, -1).Result()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0] != cardJSON || entries[1] != goalJSON {
		t.Fatalf("timeline = %v, want one card at seq 11 followed by the goal at seq 12", entries)
	}
}

func TestProcessEventConcurrentDeliveries(t *testing.T) {
	addr := os.Getenv("REDIS_TEST_ADDR")
	if addr == "" {
		t.Skip("set REDIS_TEST_ADDR to run against local Redis")
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	client, err := matchredis.NewClient(ctx, addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })

	matchID := time.Now().UnixNano()
	key := matchredis.MatchKey(matchID)
	seenKey := matchredis.MatchSeenKey(matchID)
	eventsKey := matchredis.MatchEventsKey(matchID)
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := client.Del(cleanupCtx, key, seenKey, eventsKey).Err(); err != nil {
			t.Errorf("delete test keys: %v", err)
		}
	})

	if err := client.HSet(ctx, key,
		"score", "0-0", "minute", "0", "last_seq", "0",
		"ya", "0", "ra", "0",
	).Err(); err != nil {
		t.Fatal(err)
	}

	scoreUpdate := func(seq int64, minute int, score string) models.Event {
		return models.Event{
			MatchID: matchID,
			Type:    models.EventScoreUpdate,
			Seq:     &seq,
			Minute:  &minute,
			Score:   score,
		}
	}

	card := scoreUpdate(11, 65, "1-1")
	card.Type = models.EventRedCard
	card.EventID = "concurrent-second-yellow"
	card.Team = "away"
	card.Reason = "SECOND_YELLOW"

	events := []models.Event{
		scoreUpdate(14, 80, "3-1"),
		card,
		scoreUpdate(12, 72, "2-1"),
		card,
	}

	processor := NewRedisProcessor(client, nil)
	start := make(chan struct{})
	results := make(chan error, len(events))

	for _, event := range events {
		go func(event models.Event) {
			<-start
			results <- processor.ProcessEvent(ctx, event)
		}(event)
	}
	close(start)

	for range events {
		if err := <-results; err != nil {
			t.Errorf("process concurrent event: %v", err)
		}
	}
	if t.Failed() {
		return
	}

	got, err := client.HGetAll(ctx, key).Result()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"score": "3-1", "minute": "80", "last_seq": "14",
		"ya": "1", "ra": "1",
	}
	if !maps.Equal(got, want) {
		t.Fatalf("match state = %v, want %v", got, want)
	}

	cardJSON, err := timelinePayload(card, 11)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := client.LRange(ctx, eventsKey, 0, -1).Result()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0] != cardJSON {
		t.Fatalf("expected exactly one card in the timeline, got %v", entries)
	}
}
