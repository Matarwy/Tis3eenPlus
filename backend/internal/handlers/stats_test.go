package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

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

	mux := http.NewServeMux()
	RegisterRoutes(mux, nil, nil, nil, nil, redisClient)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/stats", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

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
}
