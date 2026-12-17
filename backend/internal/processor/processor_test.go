package processor

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
	matchredis "github.com/Matarwy/Tis3eenPlus/backend/internal/redis"
)

func TestProcessEventUpdatesRedisMatch(t *testing.T) {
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
		if err := client.SRem(
			cleanupCtx, matchredis.MatchesLiveKey(), strconv.FormatInt(matchID, 10),
		).Err(); err != nil {
			t.Errorf("remove test match from live set: %v", err)
		}
	})

	if err := client.HSet(ctx, key,
		"score", "0-0", "minute", "0", "last_seq", "0",
		"status", string(models.StatusScheduled), "status_seq", "0",
	).Err(); err != nil {
		t.Fatal(err)
	}

	processor := NewRedisProcessor(client, nil)
	kickoffSeq, kickoffMinute := int64(1), 0
	if err := processor.ProcessEvent(ctx, models.Event{
		MatchID: matchID,
		Type:    models.EventKickoff,
		EventID: "kickoff-1",
		Seq:     &kickoffSeq,
		Minute:  &kickoffMinute,
		Score:   "0-0",
		TS:      "2026-12-15T12:00:00Z",
	}); err != nil {
		t.Fatalf("process kickoff: %v", err)
	}

	scoreSeq, scoreMinute := int64(2), 10
	if err := processor.ProcessEvent(ctx, models.Event{
		MatchID: matchID,
		EventID: "score-2",
		Seq:     &scoreSeq,
		Minute:  &scoreMinute,
		Score:   "1-0",
	}); err != nil {
		t.Fatalf("process score update: %v", err)
	}

	got, err := client.HGetAll(ctx, key).Result()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"score": "1-0", "minute": "10", "last_seq": "2",
		"status": string(models.StatusLive), "status_seq": "1",
	}
	if !maps.Equal(got, want) {
		t.Fatalf("match state = %v, want %v", got, want)
	}

	entries, err := client.LRange(ctx, eventsKey, 0, -1).Result()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected only the kickoff in the timeline, got %v", entries)
	}

	var entry models.TimelineEvent
	if err := json.Unmarshal([]byte(entries[0]), &entry); err != nil {
		t.Fatalf("decode timeline entry: %v", err)
	}
	if entry.EventID != "kickoff-1" || entry.Type != models.EventKickoff ||
		entry.Seq != 1 || entry.Minute != 0 {
		t.Fatalf("unexpected timeline entry: %+v", entry)
	}

	seen, err := client.SMembers(ctx, seenKey).Result()
	if err != nil {
		t.Fatal(err)
	}
	if len(seen) != 1 || seen[0] != "kickoff-1" {
		t.Fatalf("expected only the kickoff ID in the seen set, got %v", seen)
	}
}
