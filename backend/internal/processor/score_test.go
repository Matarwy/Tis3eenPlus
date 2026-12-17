package processor

import (
	"context"
	"os"
	"testing"
	"time"

	matchredis "github.com/Matarwy/Tis3eenPlus/backend/internal/redis"
)

func TestUpdateScoreRejectsOlderSequence(t *testing.T) {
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
		"score", "0-0", "minute", "0", "last_seq", "0",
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

	applied, err := updateScore(ctx, client, matchID, 12, "2-1", 78)
	if err != nil || !applied {
		t.Fatalf("seq 12: applied = %v, err = %v", applied, err)
	}

	applied, err = updateScore(ctx, client, matchID, 11, "1-1", 75)
	if err != nil || applied {
		t.Fatalf("seq 11: applied = %v, err = %v", applied, err)
	}

	state, err := client.HGetAll(ctx, key).Result()
	if err != nil {
		t.Fatal(err)
	}
	if state["score"] != "2-1" || state["minute"] != "78" || state["last_seq"] != "12" {
		t.Fatalf("older event changed score state: %v", state)
	}
}
