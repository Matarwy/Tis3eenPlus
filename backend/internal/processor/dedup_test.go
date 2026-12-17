package processor

import (
	"context"
	"maps"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
	matchredis "github.com/Matarwy/Tis3eenPlus/backend/internal/redis"
)

func TestUpdateMatchStateRejectsDuplicateEventID(t *testing.T) {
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
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := client.Del(cleanupCtx, key, seenKey).Err(); err != nil {
			t.Errorf("delete test keys: %v", err)
		}
		if err := client.SRem(
			cleanupCtx, matchredis.MatchesLiveKey(), strconv.FormatInt(matchID, 10),
		).Err(); err != nil {
			t.Errorf("remove test match from live set: %v", err)
		}
	})

	if err := client.HSet(ctx, key,
		"score", "0-0",
		"minute", "0",
		"last_seq", "0",
		"status", string(models.StatusScheduled),
		"status_seq", "0",
	).Err(); err != nil {
		t.Fatal(err)
	}

	const eventID = "test-event-1"

	applied, err := updateMatchState(
		ctx, client, matchID, 12, "2-1", 45, models.StatusHalfTime, "1", eventID, "",
	)
	if err != nil || !applied {
		t.Fatalf("first delivery: applied = %v, err = %v", applied, err)
	}

	seen, err := client.SIsMember(ctx, seenKey, eventID).Result()
	if err != nil || !seen {
		t.Fatalf("event ID recorded = %v, err = %v", seen, err)
	}

	applied, err = updateMatchState(
		ctx, client, matchID, 13, "3-1", 46, models.StatusLive, "1", eventID, "",
	)
	if err != nil || applied {
		t.Fatalf("duplicate delivery: applied = %v, err = %v", applied, err)
	}

	got, err := client.HGetAll(ctx, key).Result()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"score":      "2-1",
		"minute":     "45",
		"last_seq":   "12",
		"status":     string(models.StatusHalfTime),
		"status_seq": "12",
	}
	if !maps.Equal(got, want) {
		t.Fatalf("duplicate changed match state: got %v, want %v", got, want)
	}
}
