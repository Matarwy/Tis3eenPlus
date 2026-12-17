package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
	"github.com/Matarwy/Tis3eenPlus/backend/internal/postgres"
)

type fakeMatchStore struct {
	statuses []string
}

func (f *fakeMatchStore) GetMatch(_ context.Context, id int64) (models.MatchView, error) {
	if id != 1001 {
		return models.MatchView{}, postgres.ErrMatchNotFound
	}
	return models.MatchView{ScoreView: models.ScoreView{MatchID: id}}, nil
}

func (f *fakeMatchStore) ListMatches(_ context.Context, status models.MatchStatus, _, _ int) ([]models.MatchView, int, error) {
	f.statuses = append(f.statuses, string(status))
	return []models.MatchView{}, 0, nil
}

func (f *fakeMatchStore) ListUpcomingMatches(_ context.Context, _ time.Time, limit, offset int) ([]models.MatchView, int, error) {
	if limit != 1 || offset != 1 {
		return nil, 0, postgres.ErrMatchNotFound
	}
	return []models.MatchView{{ScoreView: models.ScoreView{MatchID: 2002}}}, 3, nil
}

func TestMatchRoutes(t *testing.T) {
	tests := []struct {
		url  string
		code int
		body string
	}{
		{"/api/v1/matches", http.StatusOK, `"matches":[]`},
		{"/api/v1/matches?status=upcoming&limit=1&offset=1", http.StatusOK, `"match_id":2002`},
		{"/api/v1/matches?status=wrong", http.StatusBadRequest, "VALIDATION_ERROR"},
		{"/api/v1/matches?limit=501", http.StatusBadRequest, "VALIDATION_ERROR"},
		{"/api/v1/matches?offset=-1", http.StatusBadRequest, "VALIDATION_ERROR"},
		{"/api/v1/matches/1001", http.StatusOK, `"match_id":1001`},
		{"/api/v1/matches/9999", http.StatusNotFound, "MATCH_NOT_FOUND"},
		{"/api/v1/matches/abc", http.StatusBadRequest, "VALIDATION_ERROR"},
	}

	mux := http.NewServeMux()
	RegisterMatchRoutes(mux, &fakeMatchStore{})

	for _, tt := range tests {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.url, nil))
		if rec.Code != tt.code || !strings.Contains(rec.Body.String(), tt.body) {
			t.Errorf("%s: code = %d, body = %s", tt.url, rec.Code, rec.Body.String())
		}
	}
}

func TestLiveFilterIncludesHalfTime(t *testing.T) {
	store := &fakeMatchStore{}
	rec := httptest.NewRecorder()
	listMatches(store)(rec, httptest.NewRequest(http.MethodGet, "/api/v1/matches?status=live", nil))

	if got := strings.Join(store.statuses, ","); got != "LIVE,HALF_TIME" {
		t.Fatalf("statuses = %q", got)
	}
}
