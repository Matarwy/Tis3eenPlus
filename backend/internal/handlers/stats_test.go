package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fakeStatsMatchReader struct {
	fakeMatchReader
	count int64
}

func (f *fakeStatsMatchReader) CountMatches(_ context.Context) (int64, error) {
	return f.count, nil
}

func TestGetStatsReturnsEventCounters(t *testing.T) {
	_, redisClient := createTestRedis(t)

	want := map[string]int64{
		"events_received":  31,
		"events_applied":   17,
		"events_stale":     5,
		"events_duplicate": 3,
		"events_rejected":  7,
	}

	for field, value := range want {
		if err := redisClient.HSet(context.Background(), "stats:global", field, value).Err(); err != nil {
			t.Fatalf("seed Redis counter %s: %v", field, err)
		}
	}

	const matchCount int64 = 13
	repo := &fakeStatsMatchReader{count: matchCount}

	mux := http.NewServeMux()
	handler := RegisterRoutes(mux, nil, repo, nil, nil, redisClient)
	mux.HandleFunc("GET /test-request", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	firstReq := httptest.NewRequest(http.MethodGet, "/test-request", nil)
	firstRec := httptest.NewRecorder()
	handler.ServeHTTP(firstRec, firstReq)
	if firstRec.Code != http.StatusNoContent {
		t.Fatalf("first request status = %d, want %d", firstRec.Code, http.StatusNoContent)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/stats", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	want["requests"] = 2
	want["matches"] = matchCount

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	var got map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode stats response: %v", err)
	}

	for field, expected := range want {
		var actual int64
		if err := json.Unmarshal(got[field], &actual); err != nil {
			t.Errorf("decode counter %s: %v", field, err)
			continue
		}
		if actual != expected {
			t.Errorf("%s = %d, want %d", field, actual, expected)
		}
	}

	var uptimeSec float64
	if err := json.Unmarshal(got["uptime_sec"], &uptimeSec); err != nil {
		t.Fatalf("decode uptime_sec: %v", err)
	}
	if uptimeSec <= 0 {
		t.Fatalf("uptime_sec = %v, want a positive duration", uptimeSec)
	}

	var eventsPerSec float64
	if err := json.Unmarshal(got["events_per_sec"], &eventsPerSec); err != nil {
		t.Fatalf("decode events_per_sec: %v", err)
	}
	wantRate := float64(want["events_received"]) / uptimeSec
	if eventsPerSec != wantRate {
		t.Errorf("events_per_sec = %v, want %v", eventsPerSec, wantRate)
	}
}
