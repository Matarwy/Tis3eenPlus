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
