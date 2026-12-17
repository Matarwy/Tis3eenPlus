package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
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

	events          []models.TimelineEvent
	eventsErr       error
	eventsCallCount int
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

func (f *fakeMatchReader) ListTimelineEvents(
	ctx context.Context,
	matchID int64,
) ([]models.TimelineEvent, error) {
	f.eventsCallCount++
	return f.events, f.eventsErr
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
func sendTimelineRequest(
	handler http.HandlerFunc,
	path string,
) *httptest.ResponseRecorder {
	req := httptest.NewRequest(
		http.MethodGet,
		path,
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

func TestGetMatchEventsCacheHit(t *testing.T) {
	_, redisClient := createTestRedis(t)

	ctx := context.Background()

	repo := &fakeMatchReader{}

	err := redisClient.HSet(ctx, "match:1001", map[string]interface{}{
		"status": "LIVE",
	}).Err()
	if err != nil {
		t.Fatal(err)
	}

	events := []models.TimelineEvent{
		{
			EventID: "event-1",
			Seq:     1,
			Type:    models.EventKickoff,
			Minute:  0,
			Score:   "0-0",
			TS:      "2026-12-15T18:00:00Z",
		},
		{
			EventID: "event-2",
			Seq:     2,
			Type:    models.EventGoal,
			Minute:  15,
			Score:   "1-0",
			Team:    "home",
			Player:  "Player A",
			TS:      "2026-12-15T18:15:00Z",
		},
	}

	for _, event := range events {
		payload, err := json.Marshal(event)
		if err != nil {
			t.Fatal(err)
		}

		if err := redisClient.RPush(ctx, "match:1001:events", string(payload)).Err(); err != nil {
			t.Fatal(err)
		}
	}

	recorder := sendTimelineRequest(
		getMatchEvents(repo, repo, redisClient),
		"/api/v1/matches/1001/events",
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}

	if repo.callCount != 0 {
		t.Fatalf("expected no match database call, got %d", repo.callCount)
	}

	if repo.eventsCallCount != 0 {
		t.Fatalf("expected no timeline database call, got %d", repo.eventsCallCount)
	}

	var response models.MatchTimelineResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}

	if response.MatchID != 1001 {
		t.Fatalf("expected match_id 1001, got %d", response.MatchID)
	}

	if len(response.Events) != 2 {
		t.Fatalf("expected 2 events, got %d", len(response.Events))
	}

	if response.Events[0].Seq != 1 || response.Events[1].Seq != 2 {
		t.Fatalf("events are not in sequence order: %+v", response.Events)
	}
}

func TestGetMatchEventsAfterSeqAndLimit(t *testing.T) {
	_, redisClient := createTestRedis(t)

	ctx := context.Background()
	repo := &fakeMatchReader{}

	if err := redisClient.HSet(ctx, "match:1001", "status", "LIVE").Err(); err != nil {
		t.Fatal(err)
	}

	for i := int64(1); i <= 3; i++ {
		event := models.TimelineEvent{
			EventID: "event-" + strconv.FormatInt(i, 10),
			Seq:     i,
			Type:    models.EventGoal,
			Minute:  int(i * 10),
			Score:   "1-0",
			TS:      "2026-12-15T18:00:00Z",
		}

		payload, err := json.Marshal(event)
		if err != nil {
			t.Fatal(err)
		}

		if err := redisClient.RPush(ctx, "match:1001:events", string(payload)).Err(); err != nil {
			t.Fatal(err)
		}
	}

	recorder := sendTimelineRequest(
		getMatchEvents(repo, repo, redisClient),
		"/api/v1/matches/1001/events?after_seq=1&limit=1",
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}

	var response models.MatchTimelineResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}

	if len(response.Events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(response.Events))
	}

	if response.Events[0].Seq != 2 {
		t.Fatalf("expected event seq 2, got %d", response.Events[0].Seq)
	}

	if repo.callCount != 0 || repo.eventsCallCount != 0 {
		t.Fatal("expected cache hit without database calls")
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

func TestGetMatchEventsCacheMiss(t *testing.T) {
	server, redisClient := createTestRedis(t)

	repo := &fakeMatchReader{
		match: models.MatchView{
			ScoreView: models.ScoreView{
				MatchID:  1001,
				HomeTeam: "Barcelona",
				AwayTeam: "Real Madrid",
				Score:    "1-0",
				Minute:   15,
				Status:   models.StatusLive,
			},
			StartTime: "2026-12-15T18:00:00Z",
			UpdatedAt: "2026-12-15T18:15:00Z",
			LastSeq:   2,
		},
		events: []models.TimelineEvent{
			{
				EventID: "event-1",
				Seq:     1,
				Type:    models.EventKickoff,
				Minute:  0,
				Score:   "0-0",
				TS:      "2026-12-15T18:00:00Z",
			},
			{
				EventID: "event-2",
				Seq:     2,
				Type:    models.EventGoal,
				Minute:  15,
				Score:   "1-0",
				Team:    "home",
				Player:  "Player A",
				TS:      "2026-12-15T18:15:00Z",
			},
		},
	}

	recorder := sendTimelineRequest(
		getMatchEvents(repo, repo, redisClient),
		"/api/v1/matches/1001/events",
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}

	if repo.callCount != 1 {
		t.Fatalf("expected 1 match database call, got %d", repo.callCount)
	}

	if repo.eventsCallCount != 1 {
		t.Fatalf("expected 1 timeline database call, got %d", repo.eventsCallCount)
	}

	var response models.MatchTimelineResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}

	if len(response.Events) != 2 {
		t.Fatalf("expected 2 events, got %d", len(response.Events))
	}

	if response.Events[0].Seq != 1 || response.Events[1].Seq != 2 {
		t.Fatalf("unexpected event order: %+v", response.Events)
	}

	cachedEvents, err := redisClient.LRange(
		context.Background(),
		"match:1001:events",
		0,
		-1,
	).Result()
	if err != nil {
		t.Fatal(err)
	}

	if len(cachedEvents) != 2 {
		t.Fatalf("expected 2 cached events, got %d", len(cachedEvents))
	}

	if server.Exists("match:1001") == false {
		t.Fatal("expected match hash to be initialized in Redis")
	}
}
func TestGetMatchEventsEmptyTimeline(t *testing.T) {
	_, redisClient := createTestRedis(t)

	repo := &fakeMatchReader{
		match: models.MatchView{
			ScoreView: models.ScoreView{
				MatchID: 1001,
				Status:  models.StatusLive,
			},
		},
		events: []models.TimelineEvent{},
	}

	recorder := sendTimelineRequest(
		getMatchEvents(repo, repo, redisClient),
		"/api/v1/matches/1001/events",
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}

	var response models.MatchTimelineResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}

	if response.MatchID != 1001 {
		t.Fatalf("expected match ID 1001, got %d", response.MatchID)
	}

	if len(response.Events) != 0 {
		t.Fatalf("expected empty events, got %d", len(response.Events))
	}
}
func TestGetMatchEventsNotFound(t *testing.T) {
	_, redisClient := createTestRedis(t)

	repo := &fakeMatchReader{
		err: postgres.ErrMatchNotFound,
	}

	recorder := sendTimelineRequest(
		getMatchEvents(repo, repo, redisClient),
		"/api/v1/matches/1001/events",
	)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d: %s", recorder.Code, recorder.Body.String())
	}

	if repo.callCount != 1 {
		t.Fatalf("expected 1 match database call, got %d", repo.callCount)
	}

	if repo.eventsCallCount != 0 {
		t.Fatalf("expected no timeline database calls, got %d", repo.eventsCallCount)
	}
}
func TestGetMatchEventsDatabaseError(t *testing.T) {
	_, redisClient := createTestRedis(t)

	repo := &fakeMatchReader{
		match: models.MatchView{
			ScoreView: models.ScoreView{
				MatchID: 1001,
				Status:  models.StatusLive,
			},
		},
		eventsErr: errors.New("database error"),
	}

	recorder := sendTimelineRequest(
		getMatchEvents(repo, repo, redisClient),
		"/api/v1/matches/1001/events",
	)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected status 503, got %d: %s", recorder.Code, recorder.Body.String())
	}

	if repo.eventsCallCount != 1 {
		t.Fatalf("expected 1 timeline database call, got %d", repo.eventsCallCount)
	}
}
func TestGetMatchEventsRedisUnavailable(t *testing.T) {
	server, redisClient := createTestRedis(t)
	server.Close()

	repo := &fakeMatchReader{}

	recorder := sendTimelineRequest(
		getMatchEvents(repo, repo, redisClient),
		"/api/v1/matches/1001/events",
	)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected status 503, got %d: %s", recorder.Code, recorder.Body.String())
	}

	if repo.callCount != 0 {
		t.Fatalf("expected no database calls, got %d", repo.callCount)
	}
}
func TestGetMatchEventsFinishedTTL(t *testing.T) {
	server, redisClient := createTestRedis(t)

	repo := &fakeMatchReader{
		match: models.MatchView{
			ScoreView: models.ScoreView{
				MatchID: 1001,
				Status:  models.StatusFinished,
				Score:   "2-1",
			},
		},
		events: []models.TimelineEvent{
			{
				EventID: "event-1",
				Seq:     1,
				Type:    models.EventKickoff,
				Minute:  0,
				Score:   "0-0",
				TS:      "2026-12-15T18:00:00Z",
			},
		},
	}
	if err := redisClient.SAdd(
		context.Background(),
		"match:1001:seen",
		"event-1",
	).Err(); err != nil {
		t.Fatal(err)
	}

	recorder := sendTimelineRequest(
		getMatchEvents(repo, repo, redisClient),
		"/api/v1/matches/1001/events",
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}

	for _, key := range []string{
		"match:1001",
		"match:1001:events",
		"match:1001:seen",
	} {
		ttl := server.TTL(key)

		if ttl <= 0 || ttl > 24*time.Hour {
			t.Errorf("expected a positive TTL up to 24 hours for %s, got %v", key, ttl)
		}
	}
}
func TestGetMatchEventsAfterExpiration(t *testing.T) {
	server, redisClient := createTestRedis(t)

	repo := &fakeMatchReader{
		match: models.MatchView{
			ScoreView: models.ScoreView{
				MatchID: 1001,
				Status:  models.StatusFinished,
				Score:   "2-1",
			},
		},
		events: []models.TimelineEvent{
			{
				EventID: "event-1",
				Seq:     1,
				Type:    models.EventKickoff,
				Minute:  0,
				Score:   "0-0",
				TS:      "2026-12-15T18:00:00Z",
			},
		},
	}

	handler := getMatchEvents(repo, repo, redisClient)

	// First request: load data from PostgreSQL and cache it.
	first := sendTimelineRequest(
		handler,
		"/api/v1/matches/1001/events",
	)

	if first.Code != http.StatusOK {
		t.Fatalf("first request: expected 200, got %d: %s", first.Code, first.Body.String())
	}

	if repo.callCount != 1 || repo.eventsCallCount != 1 {
		t.Fatalf("expected one database read, got match=%d events=%d",
			repo.callCount, repo.eventsCallCount)
	}

	// Simulate the expiration of 24 hours.
	server.FastForward(24 * time.Hour)

	if server.Exists("match:1001") {
		t.Fatal("expected match hash to expire")
	}

	if server.Exists("match:1001:events") {
		t.Fatal("expected events list to expire")
	}

	// Second request: cache expired, so data should be loaded again.
	second := sendTimelineRequest(
		handler,
		"/api/v1/matches/1001/events",
	)

	if second.Code != http.StatusOK {
		t.Fatalf("second request: expected 200, got %d: %s", second.Code, second.Body.String())
	}

	if repo.callCount != 2 || repo.eventsCallCount != 2 {
		t.Fatalf("expected two database reads after expiration, got match=%d events=%d",
			repo.callCount, repo.eventsCallCount)
	}

	var response models.MatchTimelineResponse
	if err := json.Unmarshal(second.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}

	if len(response.Events) != 1 || response.Events[0].Seq != 1 {
		t.Fatalf("expected event seq 1 after rebuild, got %+v", response.Events)
	}

	if !server.Exists("match:1001") || !server.Exists("match:1001:events") {
		t.Fatal("expected Redis keys to be rebuilt after expiration")
	}
}

type singleTestPublisher func(context.Context, models.Event) error

func (f singleTestPublisher) Publish(
	ctx context.Context,
	event models.Event,
) error {
	return f(ctx, event)
}

func (f singleTestPublisher) PublishBatch(
	context.Context,
	[]models.Event,
) ([]error, error) {
	return nil, errors.New("unexpected batch publishing")

}

func TestIngestEventAcceptsValidEvent(t *testing.T) {
	repoCalls := 0
	repo := batchTestRepository(func(
		_ context.Context,
		matchID int64,
		seq *int64,
	) (int64, error) {
		repoCalls++
		if matchID != 1001 {
			t.Fatalf("matchID = %d, want 1001", matchID)
		}
		if seq != nil {
			t.Fatalf("expected nil sequence, got %d", *seq)
		}
		return 7, nil
	})

	publishCalls := 0
	producer := singleTestPublisher(func(
		_ context.Context,
		event models.Event,
	) error {
		publishCalls++

		if event.MatchID != 1001 ||
			event.Score != "2-1" ||
			event.Minute == nil ||
			*event.Minute != 75 {
			t.Fatalf("unexpected published event: %+v", event)
		}
		if event.Seq == nil || *event.Seq != 7 {
			t.Fatalf("sequence = %v, want 7", event.Seq)
		}
		if event.EventID != "1001-7" {
			t.Fatalf("event ID = %q, want 1001-7", event.EventID)
		}
		if event.Type != models.EventScoreUpdate {
			t.Fatalf("event type = %q, want SCORE_UPDATE", event.Type)
		}
		return nil
	})

	_, redisClient := createTestRedis(t)
	mux := http.NewServeMux()
	RegisterRoutes(mux, nil, nil, repo, producer, redisClient)

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/events",
		strings.NewReader(`{"match_id":1001,"score":"2-1","minute":75}`),
	)
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202; body = %s", rec.Code, rec.Body.String())
	}
	if repoCalls != 1 || publishCalls != 1 {
		t.Fatalf("repo calls = %d, publish calls = %d; want 1 each",
			repoCalls, publishCalls)
	}

	var response models.AcceptEventResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Status != "accepted" {
		t.Fatalf("response status = %q, want accepted", response.Status)
	}
	assertIngestionCounters(t, redisClient, "1", "0")
}
func TestIngestEventRejectsInvalidScore(t *testing.T) {
	repoCalls := 0
	repo := batchTestRepository(func(
		context.Context,
		int64,
		*int64,
	) (int64, error) {
		repoCalls++
		return 1, nil
	})

	publishCalls := 0
	producer := singleTestPublisher(func(
		context.Context,
		models.Event,
	) error {
		publishCalls++
		return nil
	})

	_, redisClient := createTestRedis(t)
	mux := http.NewServeMux()
	RegisterRoutes(mux, nil, nil, repo, producer, redisClient)

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/events",
		strings.NewReader(`{"match_id":1001,"score":"invalid","minute":75}`),
	)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422; body = %s", rec.Code, rec.Body.String())
	}

	var response models.ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Code != "INVALID_SCORE" {
		t.Fatalf("error code = %q, want INVALID_SCORE", response.Code)
	}
	if repoCalls != 0 || publishCalls != 0 {
		t.Fatalf("repo calls = %d, publish calls = %d; want 0",
			repoCalls, publishCalls)
	}
	assertIngestionCounters(t, redisClient, "0", "1")
}

func assertIngestionCounters(
	t *testing.T,
	client *goredis.Client,
	wantReceived string,
	wantRejected string,
) {
	t.Helper()

	got, err := client.HGetAll(t.Context(), "stats:global").Result()
	if err != nil {
		t.Fatalf("read ingestion counters: %v", err)
	}
	if got["events_received"] != wantReceived || got["events_rejected"] != wantRejected {
		t.Fatalf(
			"events_received = %q, events_rejected = %q; want %q and %q",
			got["events_received"], got["events_rejected"], wantReceived, wantRejected,
		)
	}
}
