package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
)

func TestIngestEventBatchRequest(t *testing.T) {
	mux := http.NewServeMux()
	RegisterRoutes(mux, nil, nil, nil, nil, nil)

	batchWithEvents := func(count int) string {
		return `{"events":[{}` + strings.Repeat(`,{}`, count-1) + `]}`
	}

	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantCode   string
	}{
		{"malformed JSON", `{"events":[`, http.StatusBadRequest, "INVALID_JSON"},
		{"missing events", `{}`, http.StatusBadRequest, "INVALID_BODY"},
		{"null events", `{"events":null}`, http.StatusBadRequest, "INVALID_BODY"},
		{"events is an object", `{"events":{}}`, http.StatusBadRequest, "INVALID_JSON"},
		{"unknown field", `{"events":[],"extra":true}`, http.StatusBadRequest, "INVALID_JSON"},
		{"second JSON value", `{"events":[]} {}`, http.StatusBadRequest, "INVALID_BODY"},
		{"exactly 5000 events", batchWithEvents(5000), http.StatusServiceUnavailable, "UNAVAILABLE"},
		{"more than 5000 events", batchWithEvents(5001), http.StatusRequestEntityTooLarge, "BATCH_TOO_LARGE"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(
				http.MethodPost, "/api/v1/events/batch", strings.NewReader(tt.body),
			)
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()

			mux.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s",
					rec.Code, tt.wantStatus, rec.Body.String())
			}

			var response models.ErrorResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
				t.Fatalf("decode error response: %v", err)
			}
			if response.Status != "error" || response.Code != tt.wantCode {
				t.Fatalf("response = %+v, want status error and code %s", response, tt.wantCode)
			}
		})
	}
}

func TestValidateBatchEventsPreservesIndexes(t *testing.T) {
	rawEvents := []json.RawMessage{
		json.RawMessage(`{"match_id":1001,"score":"1-0","minute":0}`),
		json.RawMessage(`{"match_id":1001,"score":"bad-score","minute":10}`),
		json.RawMessage(`null`),
		json.RawMessage(`{"match_id":1002,"score":"2-1","minute":78}`),
	}

	results := validateBatchEvents(rawEvents)
	if len(results) != len(rawEvents) {
		t.Fatalf("got %d results, want %d", len(results), len(rawEvents))
	}

	wantCodes := []string{"", "INVALID_SCORE", "INVALID_JSON", ""}
	for index, want := range wantCodes {
		if got := results[index].code; got != want {
			t.Errorf("index %d: code = %q, want %q", index, got, want)
		}
	}

	first := results[0].event
	if first.Type != models.EventScoreUpdate || first.Minute == nil || *first.Minute != 0 {
		t.Fatalf("unexpected normalized event at index 0: %+v", first)
	}
	if last := results[3].event; last.MatchID != 1002 || last.Score != "2-1" {
		t.Fatalf("unexpected event at original index 3: %+v", last)
	}
}
