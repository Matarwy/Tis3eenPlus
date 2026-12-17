package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
	"github.com/Matarwy/Tis3eenPlus/backend/internal/postgres"
	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"
)

// fakeMatchReader simulates the PostgreSQL repository.
type fakeMatchReader struct {
	match        models.MatchView
	err          error
	callCount    int
	beforeReturn func(context.Context, int64)
}

func (f *fakeMatchReader) GetMatch(
	ctx context.Context,
	matchID int64,
) (models.MatchView, error) {
	f.callCount++

	if f.beforeReturn != nil {
		f.beforeReturn(ctx, matchID)
	}

	return f.match, f.err
}

// createTestRedis creates a temporary Redis server for testing.
func createTestRedis(t *testing.T) (*miniredis.Miniredis, *goredis.Client) {
	t.Helper()

	server := miniredis.RunT(t)
	client := goredis.NewClient(&goredis.Options{
		Addr: server.Addr(),
	})

	t.Cleanup(func() {
		_ = client.Close()
	})

	return server, client
}

// sendScoreRequest sends a test request to the score handler.
func sendScoreRequest(
	handler http.HandlerFunc,
) *httptest.ResponseRecorder {
	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/matches/1001/score",
		nil,
	)
	req.SetPathValue("match_id", "1001")

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)

	return recorder
}

func TestGetMatchScoreCacheHit(t *testing.T) {
	_, redisClient := createTestRedis(t)

	repo := &fakeMatchReader{}
	err := redisClient.HSet(context.Background(), "match:1001", map[string]interface{}{
		"home_team": "Barcelona",
		"away_team": "Real Madrid",
		"score":     "2-1",
		"minute":    "78",
		"status":    "LIVE",
	}).Err()
	if err != nil {
		t.Fatal(err)
	}

	recorder := sendScoreRequest(getMatchScore(repo, redisClient))

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}

	if repo.callCount != 0 {
		t.Fatalf("expected no database call, got %d", repo.callCount)
	}

	var score models.ScoreView
	if err := json.Unmarshal(recorder.Body.Bytes(), &score); err != nil {
		t.Fatal(err)
	}

	if score.Score != "2-1" || score.Minute != 78 {
		t.Fatalf("unexpected score response: %+v", score)
	}
}

func TestGetMatchScoreCacheMiss(t *testing.T) {
	_, redisClient := createTestRedis(t)

	repo := &fakeMatchReader{
		match: models.MatchView{
			ScoreView: models.ScoreView{
				MatchID:  1001,
				HomeTeam: "Barcelona",
				AwayTeam: "Real Madrid",
				Score:    "2-1",
				Minute:   78,
				Status:   models.StatusLive,
			},
			StartTime: "2026-12-14T18:00:00Z",
			UpdatedAt: "2026-12-14T19:18:00Z",
			LastSeq:   17,
			Cards: models.MatchCards{
				Home: models.CardCounts{
					Yellow: 2,
					Red:    1,
				},
				Away: models.CardCounts{
					Yellow: 3,
					Red:    0,
				},
			},
		},
	}

	recorder := sendScoreRequest(getMatchScore(repo, redisClient))

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}

	if repo.callCount != 1 {
		t.Fatalf("expected one database call, got %d", repo.callCount)
	}

	cached, err := redisClient.HGetAll(
		context.Background(),
		"match:1001",
	).Result()
	if err != nil {
		t.Fatal(err)
	}

	expectedFields := map[string]string{
		"home_team":  "Barcelona",
		"away_team":  "Real Madrid",
		"start_time": "2026-12-14T18:00:00Z",
		"score":      "2-1",
		"minute":     "78",
		"status":     "LIVE",
		"last_seq":   "0",
		"status_seq": "0",
		"yh":         "2",
		"rh":         "1",
		"ya":         "3",
		"ra":         "0",
		"updated_at": "2026-12-14T19:18:00Z",
	}

	for field, expected := range expectedFields {
		if cached[field] != expected {
			t.Errorf(
				"field %s: expected %q, got %q",
				field,
				expected,
				cached[field],
			)
		}
	}
}

func TestGetMatchScorePreservesUpdateDuringCacheMiss(t *testing.T) {
	_, redisClient := createTestRedis(t)
	const key = "match:1001"

	repo := &fakeMatchReader{
		match: models.MatchView{
			ScoreView: models.ScoreView{
				MatchID:  1001,
				HomeTeam: "Barcelona",
				AwayTeam: "Real Madrid",
				Score:    "1-1",
				Minute:   70,
				Status:   models.StatusLive,
			},
			LastSeq: 12,
		},
		beforeReturn: func(ctx context.Context, _ int64) {
			if err := redisClient.HSet(ctx, key,
				"home_team", "Barcelona",
				"away_team", "Real Madrid",
				"score", "2-1",
				"minute", "78",
				"status", "LIVE",
				"last_seq", "12",
			).Err(); err != nil {
				t.Fatal(err)
			}
		},
	}

	recorder := sendScoreRequest(getMatchScore(repo, redisClient))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}

	var score models.ScoreView
	if err := json.Unmarshal(recorder.Body.Bytes(), &score); err != nil {
		t.Fatal(err)
	}
	if score.Score != "2-1" || score.Minute != 78 {
		t.Fatalf("expected the newer Redis score, got %+v", score)
	}

	cached, err := redisClient.HGetAll(t.Context(), key).Result()
	if err != nil {
		t.Fatal(err)
	}
	if cached["score"] != "2-1" || cached["minute"] != "78" ||
		cached["last_seq"] != "12" {
		t.Fatalf("old snapshot changed Redis state: %v", cached)
	}
}

func TestGetMatchScoreNotFound(t *testing.T) {
	_, redisClient := createTestRedis(t)

	repo := &fakeMatchReader{
		err: postgres.ErrMatchNotFound,
	}

	recorder := sendScoreRequest(getMatchScore(repo, redisClient))

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d", recorder.Code)
	}
}

func TestGetMatchScoreRedisUnavailable(t *testing.T) {
	server, redisClient := createTestRedis(t)
	server.Close()

	repo := &fakeMatchReader{}

	recorder := sendScoreRequest(getMatchScore(repo, redisClient))

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected status 503, got %d", recorder.Code)
	}

	if repo.callCount != 0 {
		t.Fatalf("expected no database call, got %d", repo.callCount)
	}
}

func TestGetMatchScoreDatabaseUnavailable(t *testing.T) {
	_, redisClient := createTestRedis(t)

	repo := &fakeMatchReader{
		err: errors.New("database connection failed"),
	}

	recorder := sendScoreRequest(getMatchScore(repo, redisClient))

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected status 503, got %d", recorder.Code)
	}
}
func TestGetMatchScoreFinishedTTL(t *testing.T) {
	server, redisClient := createTestRedis(t)

	repo := &fakeMatchReader{
		match: models.MatchView{
			ScoreView: models.ScoreView{
				MatchID:  1001,
				HomeTeam: "Barcelona",
				AwayTeam: "Real Madrid",
				Score:    "2-1",
				Minute:   90,
				Status:   models.StatusFinished,
			},
		},
	}

	recorder := sendScoreRequest(getMatchScore(repo, redisClient))

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}

	ttl := server.TTL("match:1001")

	if ttl != 24*time.Hour {
		t.Fatalf("expected TTL of 24 hours, got %v", ttl)
	}
}

func TestGetMatchScoreLiveNoTTL(t *testing.T) {
	server, redisClient := createTestRedis(t)

	repo := &fakeMatchReader{
		match: models.MatchView{
			ScoreView: models.ScoreView{
				MatchID:  1001,
				HomeTeam: "Barcelona",
				AwayTeam: "Real Madrid",
				Score:    "2-1",
				Minute:   78,
				Status:   models.StatusLive,
			},
		},
	}

	recorder := sendScoreRequest(getMatchScore(repo, redisClient))

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}

	if server.TTL("match:1001") != 0 {
		t.Fatalf("expected no expiration, got TTL %v", server.TTL("match:1001"))
	}
}
