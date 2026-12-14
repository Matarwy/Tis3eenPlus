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

func TestUpdateStatusUsesIndependentSequence(t *testing.T) {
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
	if err := client.HSet(ctx, key,
		"score", "2-1",
		"minute", "45",
		"last_seq", "12",
		"status", string(models.StatusLive),
		"status_seq", "8",
	).Err(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := client.Del(cleanupCtx, key).Err(); err != nil {
			t.Errorf("delete test key: %v", err)
		}
	})

	applied, err := updateStatus(ctx, client, matchID, 11, models.StatusHalfTime)
	if err != nil || !applied {
		t.Fatalf("seq 11: applied = %v, err = %v", applied, err)
	}

	applied, err = updateStatus(ctx, client, matchID, 10, models.StatusLive)
	if err != nil || applied {
		t.Fatalf("seq 10: applied = %v, err = %v", applied, err)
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
		"status_seq": "11",
	}
	if !maps.Equal(got, want) {
		t.Fatalf("match state = %v, want %v", got, want)
	}
}
