package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
	"github.com/Matarwy/Tis3eenPlus/backend/internal/postgres"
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
		{"exactly 5000 events", batchWithEvents(5000), http.StatusAccepted, ""},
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

			if tt.wantStatus == http.StatusAccepted {
				var response models.AcceptBatchResponse
				if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
					t.Fatal(err)
				}
				if response.Status != "accepted" || response.Accepted != 0 ||
					response.Rejected != 5000 || len(response.Errors) != 10 {
					t.Fatalf("unexpected batch response: %+v", response)
				}
				return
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

type batchTestRepository func(context.Context, int64, *int64) (int64, error)

func (f batchTestRepository) PrepareEvent(
	ctx context.Context, matchID int64, seq *int64,
) (int64, error) {
	return f(ctx, matchID, seq)
}

type batchTestPublisher func(context.Context, []models.Event) ([]error, error)

func (f batchTestPublisher) Publish(_ context.Context, _ models.Event) error {
	return errors.New("expected batch publishing")
}

func (f batchTestPublisher) PublishBatch(
	ctx context.Context, events []models.Event,
) ([]error, error) {
	return f(ctx, events)
}

func TestIngestEventBatchMixedResults(t *testing.T) {
	var prepared []int64
	repo := batchTestRepository(func(_ context.Context, id int64, _ *int64) (int64, error) {
		prepared = append(prepared, id)
		switch id {
		case 1001:
			return 11, nil
		case 1002:
			return 0, postgres.ErrMatchNotFound
		case 1003:
			return 13, nil
		default:
			t.Fatalf("unexpected match sent for preparation: %d", id)
			return 0, nil
		}
	})

	publishCalls := 0
	producer := batchTestPublisher(func(_ context.Context, events []models.Event) ([]error, error) {
		publishCalls++
		if len(events) != 2 {
			t.Fatalf("expected 2 publishable events, got %d", len(events))
		}

		wantIDs := []int64{1001, 1003}
		wantSeqs := []int64{11, 13}
		wantEventIDs := []string{"1001-11", "1003-13"}
		for i, event := range events {
			if event.MatchID != wantIDs[i] || event.Seq == nil ||
				*event.Seq != wantSeqs[i] || event.EventID != wantEventIDs[i] {
				t.Fatalf("unexpected event at publisher index %d: %+v", i, event)
			}
		}

		return []error{errors.New("Kafka write failed"), nil}, nil
	})

	_, redisClient := createTestRedis(t)
	mux := http.NewServeMux()
	RegisterRoutes(mux, nil, nil, repo, producer, redisClient)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/events/batch", strings.NewReader(`{
		"events": [
			{"match_id":9999,"score":"bad-score","minute":10},
			{"match_id":1001,"score":"1-0","minute":20},
			{"match_id":1002,"score":"1-1","minute":30},
			{"match_id":1003,"score":"2-1","minute":40}
		]
	}`))
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202; body = %s", rec.Code, rec.Body.String())
	}
	if !slices.Equal(prepared, []int64{1001, 1002, 1003}) || publishCalls != 1 {
		t.Fatalf("prepared matches = %v, publish calls = %d", prepared, publishCalls)
	}

	var got models.AcceptBatchResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}

	wantErrors := []models.BatchEventError{
		{Index: 0, Code: "INVALID_SCORE"},
		{Index: 1, Code: "UNAVAILABLE"},
		{Index: 2, Code: "MATCH_NOT_FOUND"},
	}
	if got.Status != "accepted" || got.Accepted != 1 || got.Rejected != 3 ||
		!slices.Equal(got.Errors, wantErrors) {
		t.Fatalf("unexpected batch response: %+v, want 1 accepted, 3 rejected, errors %v",
			got, wantErrors)
	}
	assertIngestionCounters(t, redisClient, "1", "3")
}

func TestIngestEventBatchAcceptsAllValidEvents(t *testing.T) {
	var prepared []int64
	repo := batchTestRepository(func(_ context.Context, id int64, seq *int64) (int64, error) {
		prepared = append(prepared, id)

		switch id {
		case 1001:
			if seq != nil {
				t.Fatalf("expected no requested sequence for match 1001, got %v", seq)
			}
			return 1, nil
		case 1003:
			if seq == nil || *seq != 12 {
				t.Fatalf("expected requested sequence 12 for match 1003, got %v", seq)
			}
			return 12, nil
		default:
			t.Fatalf("unexpected match sent for preparation: %d", id)
			return 0, nil
		}
	})

	publishCalls := 0
	producer := batchTestPublisher(func(_ context.Context, events []models.Event) ([]error, error) {
		publishCalls++
		if len(events) != 2 {
			t.Fatalf("publisher received %d events, want 2", len(events))
		}

		first, second := events[0], events[1]
		if first.MatchID != 1001 || first.Seq == nil || *first.Seq != 1 ||
			first.EventID != "1001-1" || first.Type != models.EventScoreUpdate {
			t.Fatalf("unexpected first published event: %+v", first)
		}
		if second.MatchID != 1003 || second.Seq == nil || *second.Seq != 12 ||
			second.EventID != "goal-1003-12" || second.Type != models.EventGoal {
			t.Fatalf("unexpected second published event: %+v", second)
		}

		return nil, nil
	})

	mux := http.NewServeMux()
	RegisterRoutes(mux, nil, nil, repo, producer, nil)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/events/batch", strings.NewReader(`{
		"events": [
			{"match_id":1001,"score":"1-0","minute":20},
			{"match_id":1003,"type":"GOAL","event_id":"goal-1003-12",
			 "seq":12,"score":"2-1","minute":40,"team":"home","player":"Test Player"}
		]
	}`))
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202; body = %s", rec.Code, rec.Body.String())
	}
	if !slices.Equal(prepared, []int64{1001, 1003}) || publishCalls != 1 {
		t.Fatalf("prepared matches = %v, publish calls = %d", prepared, publishCalls)
	}

	var got models.AcceptBatchResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Status != "accepted" || got.Accepted != 2 || got.Rejected != 0 ||
		got.Errors == nil || len(got.Errors) != 0 {
		t.Fatalf("response = %s, want 2 accepted, 0 rejected, and errors: []", rec.Body.String())
	}
}
