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

func TestInitializeMatchPreservesAppliedRedisState(t *testing.T) {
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
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := client.Del(cleanupCtx, key).Err(); err != nil {
			t.Errorf("delete test key: %v", err)
		}
	})

	snapshot := models.MatchView{
		ScoreView: models.ScoreView{
			MatchID:  matchID,
			HomeTeam: "Home",
			AwayTeam: "Away",
			Score:    "1-1",
			Minute:   70,
			Status:   models.StatusLive,
		},
		StartTime: "2026-12-15T12:00:00Z",
		UpdatedAt: "2026-12-15T13:10:00Z",
		LastSeq:   12,
	}

	created, err := matchredis.InitializeMatchIfMissing(ctx, client, snapshot)
	if err != nil || !created {
		t.Fatalf("first initialization: created = %v, err = %v", created, err)
	}

	seq, minute := int64(12), 78
	processor := NewRedisProcessor(client, nil)
	if err := processor.ProcessEvent(ctx, models.Event{
		MatchID: matchID,
		Type:    models.EventScoreUpdate,
		Seq:     &seq,
		Minute:  &minute,
		Score:   "2-1",
	}); err != nil {
		t.Fatalf("process score update: %v", err)
	}

	applied, err := client.HGetAll(ctx, key).Result()
	if err != nil {
		t.Fatal(err)
	}
	if applied["score"] != "2-1" || applied["minute"] != "78" ||
		applied["last_seq"] != "12" || applied["status_seq"] != "0" {
		t.Fatalf("unexpected state after applying seq 12: %v", applied)
	}

	created, err = matchredis.InitializeMatchIfMissing(ctx, client, snapshot)
	if err != nil || created {
		t.Fatalf("second initialization: created = %v, err = %v", created, err)
	}

	got, err := client.HGetAll(ctx, key).Result()
	if err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(got, applied) {
		t.Fatalf("old snapshot changed the Redis hash: got %v, want %v", got, applied)
	}
}

type matchReaderFunc func(context.Context, int64) (models.MatchView, error)

func (f matchReaderFunc) GetMatch(ctx context.Context, matchID int64) (models.MatchView, error) {
	return f(ctx, matchID)
}

func TestProcessEventInitializesMissingMatch(t *testing.T) {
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
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := client.Del(cleanupCtx, key).Err(); err != nil {
			t.Errorf("delete test key: %v", err)
		}
	})

	loads := 0
	reader := matchReaderFunc(func(_ context.Context, id int64) (models.MatchView, error) {
		loads++
		if id != matchID {
			t.Fatalf("requested match %d, want %d", id, matchID)
		}
		return models.MatchView{
			ScoreView: models.ScoreView{
				MatchID: matchID, HomeTeam: "Home", AwayTeam: "Away",
				Score: "1-1", Minute: 70, Status: models.StatusLive,
			},
			LastSeq: 12,
		}, nil
	})

	seq, minute := int64(12), 78
	event := models.Event{
		MatchID: matchID,
		Type:    models.EventScoreUpdate,
		Seq:     &seq,
		Minute:  &minute,
		Score:   "2-1",
	}
	processor := NewRedisProcessor(client, reader)
	if err := processor.ProcessEvent(ctx, event); err != nil {
		t.Fatalf("process event with missing cache: %v", err)
	}

	got, err := client.HGetAll(ctx, key).Result()
	if err != nil {
		t.Fatal(err)
	}
	if got["home_team"] != "Home" || got["away_team"] != "Away" ||
		got["score"] != "2-1" || got["minute"] != "78" ||
		got["last_seq"] != "12" || got["status_seq"] != "0" {
		t.Fatalf("unexpected state after initialization and processing: %v", got)
	}

	if err := processor.ProcessEvent(ctx, event); err != nil {
		t.Fatalf("process event with populated cache: %v", err)
	}
	if loads != 1 {
		t.Fatalf("match loaded %d times, want 1", loads)
	}
}
