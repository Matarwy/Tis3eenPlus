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
		if err := client.SRem(
			cleanupCtx, matchredis.MatchesLiveKey(), strconv.FormatInt(matchID, 10),
		).Err(); err != nil {
			t.Errorf("remove test match from live set: %v", err)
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
	// Move the score sequence ahead without changing the status sequence.
	applied, err = updateScore(ctx, client, matchID, 14, "2-1", 45)
	if err != nil || !applied {
		t.Fatalf("score seq 14: applied = %v, err = %v", applied, err)
	}

	// Sequence 13 is stale for the score and fresh for the status.
	applied, err = updateMatchState(
		ctx, client, matchID, 13, "1-1", 44, models.StatusLive, "1", "", "",
	)
	if err != nil || !applied {
		t.Fatalf("combined seq 13: applied = %v, err = %v", applied, err)
	}

	got, err = client.HGetAll(ctx, key).Result()
	if err != nil {
		t.Fatal(err)
	}
	want["last_seq"] = "14"
	want["status"] = string(models.StatusLive)
	want["status_seq"] = "13"

	if !maps.Equal(got, want) {
		t.Fatalf("match state after combined update = %v, want %v", got, want)
	}
}

func TestFullTimeUpdatesLiveMembershipAndExpiry(t *testing.T) {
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
	member := strconv.FormatInt(matchID, 10)
	liveKey := matchredis.MatchesLiveKey()
	key := matchredis.MatchKey(matchID)
	keys := []string{
		key,
		matchredis.MatchEventsKey(matchID),
		matchredis.MatchSeenKey(matchID),
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := client.Del(ctx, keys...).Err(); err != nil {
			t.Errorf("delete test keys: %v", err)
		}
		if err := client.SRem(ctx, liveKey, member).Err(); err != nil {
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
	deliver := func(eventType models.EventType, eventID string, seq int64, minute int) {
		t.Helper()
		err := processor.ProcessEvent(ctx, models.Event{
			MatchID: matchID, Type: eventType, EventID: eventID,
			Seq: &seq, Minute: &minute, Score: "0-0",
		})
		if err != nil {
			t.Fatalf("process %s at seq %d: %v", eventType, seq, err)
		}
	}
	assertStatus := func(wantStatus models.MatchStatus, wantSeq string, wantLive bool) {
		t.Helper()
		state, err := client.HGetAll(ctx, key).Result()
		if err != nil {
			t.Fatal(err)
		}
		live, err := client.SIsMember(ctx, liveKey, member).Result()
		if err != nil {
			t.Fatal(err)
		}
		if state["status"] != string(wantStatus) ||
			state["status_seq"] != wantSeq || live != wantLive {
			t.Fatalf("status=%q status_seq=%q live=%v, want %q %s %v",
				state["status"], state["status_seq"], live, wantStatus, wantSeq, wantLive)
		}
	}

	deliver(models.EventKickoff, "kickoff-2", 2, 0)
	assertStatus(models.StatusLive, "2", true)

	deliver(models.EventFullTime, "old-full-time-1", 1, 90)
	assertStatus(models.StatusLive, "2", true)
	for _, redisKey := range keys {
		ttl, err := client.PTTL(ctx, redisKey).Result()
		if err != nil || ttl != -1 {
			t.Fatalf("after stale FULL_TIME, %s TTL = %v, err = %v; want no expiry",
				redisKey, ttl, err)
		}
	}

	deliver(models.EventFullTime, "full-time-3", 3, 90)
	assertStatus(models.StatusFinished, "3", false)
	for _, redisKey := range keys {
		ttl, err := client.PTTL(ctx, redisKey).Result()
		if err != nil || ttl < 24*time.Hour-time.Minute || ttl > 24*time.Hour {
			t.Fatalf("after accepted FULL_TIME, %s TTL = %v, err = %v; want about 24h",
				redisKey, ttl, err)
		}
	}
}
