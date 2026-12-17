package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/health"
	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
)

func upChecker(name string) health.Checker {
	return health.Checker{Name: name, Check: func(context.Context) error { return nil }}
}

func downChecker(name string) health.Checker {
	return health.Checker{Name: name, Check: func(context.Context) error {
		return errors.New("secret internal reason at 10.0.0.5:6379")
	}}
}

func get(t *testing.T, h http.Handler, method string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, "/api/v1/health", nil))
	return rec
}

func TestHealthAllDependenciesUp(t *testing.T) {
	h := healthHandler([]health.Checker{upChecker("postgres"), upChecker("redis"), upChecker("kafka")}, time.Second)
	rec := get(t, h, http.MethodGet)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q", ct)
	}

	var body models.HealthResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "ok" {
		t.Fatalf("status field = %q, want ok", body.Status)
	}
	if _, err := time.Parse(time.RFC3339, body.Time); err != nil {
		t.Fatalf("time %q is not ISO 8601: %v", body.Time, err)
	}
}

func TestHealthOneDependencyDown(t *testing.T) {
	h := healthHandler([]health.Checker{upChecker("postgres"), downChecker("redis"), upChecker("kafka")}, time.Second)
	rec := get(t, h, http.MethodGet)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}

	var body models.ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "error" || body.Code != "UNAVAILABLE" {
		t.Fatalf("unexpected error body: %+v", body)
	}
	if !strings.Contains(body.Message, "redis") {
		t.Fatalf("message %q should name redis", body.Message)
	}
	if strings.Contains(body.Message, "postgres") || strings.Contains(body.Message, "kafka") {
		t.Fatalf("message %q names a healthy dependency", body.Message)
	}
	if strings.Contains(rec.Body.String(), "10.0.0.5") {
		t.Fatal("internal error details must not be sent to the client")
	}
}

func TestHealthAllDependenciesDown(t *testing.T) {
	h := healthHandler([]health.Checker{downChecker("postgres"), downChecker("redis"), downChecker("kafka")}, time.Second)
	rec := get(t, h, http.MethodGet)

	var body models.ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusServiceUnavailable || body.Message != "unavailable dependencies: postgres, redis, kafka" {
		t.Fatalf("code = %d, body = %+v", rec.Code, body)
	}
}

func TestHealthIsBoundedByTheTimeout(t *testing.T) {
	stuck := make(chan struct{})
	t.Cleanup(func() { close(stuck) })
	hang := health.Checker{Name: "kafka", Check: func(context.Context) error { <-stuck; return nil }}

	h := healthHandler([]health.Checker{upChecker("redis"), hang}, 100*time.Millisecond)

	start := time.Now()
	rec := get(t, h, http.MethodGet)
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("took %v, want about 100ms", elapsed)
	}
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "kafka") {
		t.Fatalf("code = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestRegisterHealth(t *testing.T) {
	mux := http.NewServeMux()
	RegisterRoutes(mux, nil, nil, nil, nil, nil) // would panic if it also registered GET /api/v1/health
	RegisterHealth(mux, []health.Checker{upChecker("redis")})

	if rec := get(t, mux, http.MethodGet); rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want 200", rec.Code)
	}
	if rec := get(t, mux, http.MethodPost); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST status = %d, want 405", rec.Code)
	}

	// The other routes are still the placeholder.
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/stats", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("/stats status = %d, want 503 placeholder", rec.Code)
	}
}
