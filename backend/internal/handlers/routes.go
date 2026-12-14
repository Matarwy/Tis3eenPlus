package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
	"github.com/Matarwy/Tis3eenPlus/backend/internal/postgres"
)

type matchCreator interface {
	CreateMatch(context.Context, models.CreateMatchRequest, time.Time) error
}

func RegisterRoutes(mux *http.ServeMux, repo matchCreator) {
	mux.HandleFunc("POST /api/v1/matches", createMatch(repo))

	mux.HandleFunc("GET /api/v1/matches", unavailable)
	mux.HandleFunc("GET /api/v1/matches/{match_id}", unavailable)
	mux.HandleFunc("GET /api/v1/matches/{match_id}/score", unavailable)
	mux.HandleFunc("GET /api/v1/matches/{match_id}/events", unavailable)
	mux.HandleFunc("POST /api/v1/events", unavailable)
	mux.HandleFunc("POST /api/v1/events/batch", unavailable)
	mux.HandleFunc("GET /api/v1/health", unavailable)
	mux.HandleFunc("GET /api/v1/stats", unavailable)
}

func createMatch(repo matchCreator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req models.CreateMatchRequest

		decoder := json.NewDecoder(r.Body)
		if err := decoder.Decode(&req); err != nil {
			writeError(w, 400, "INVALID_JSON", "invalid JSON")
			return
		}

		var extra any
		if err := decoder.Decode(&extra); err != io.EOF {
			writeError(w, 400, "INVALID_JSON", "invalid JSON")
			return
		}

		req.HomeTeam = strings.TrimSpace(req.HomeTeam)
		req.AwayTeam = strings.TrimSpace(req.AwayTeam)

		if req.MatchID <= 0 ||
			req.HomeTeam == "" || req.AwayTeam == "" ||
			len(req.HomeTeam) > 80 || len(req.AwayTeam) > 80 ||
			strings.TrimSpace(req.StartTime) == "" {
			writeError(w, 400, "VALIDATION_ERROR", "invalid match data")
			return
		}

		startTime, err := parseStartTime(req.StartTime)
		if err != nil {
			writeError(w, 400, "VALIDATION_ERROR", "invalid start_time")
			return
		}

		err = repo.CreateMatch(r.Context(), req, startTime)
		if errors.Is(err, postgres.ErrMatchAlreadyExists) {
			writeError(w, 409, "MATCH_ALREADY_EXISTS", "match already exists")
			return
		}
		if err != nil {
			writeError(w, 503, "UNAVAILABLE", "database unavailable")
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(models.CreateMatchResponse{
			Status:  "created",
			MatchID: req.MatchID,
		})
	}
}

func parseStartTime(value string) (time.Time, error) {
	value = strings.TrimSpace(value)

	if parsed, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return parsed.UTC(), nil
	}

	layouts := []string{
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04:05",
	}

	for _, layout := range layouts {
		parsed, err := time.ParseInLocation(layout, value, time.UTC)
		if err == nil {
			return parsed.UTC(), nil
		}
	}

	return time.Time{}, errors.New("invalid start_time")
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	_ = json.NewEncoder(w).Encode(models.ErrorResponse{
		Status:  "error",
		Code:    code,
		Message: message,
	})
}

func unavailable(w http.ResponseWriter, _ *http.Request) {
	writeError(w, 503, "UNAVAILABLE", "endpoint is not ready")
}
