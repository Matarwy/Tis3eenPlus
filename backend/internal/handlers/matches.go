package handlers

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
	"github.com/Matarwy/Tis3eenPlus/backend/internal/postgres"
)

type matchQuerier interface {
	GetMatch(context.Context, int64) (models.MatchView, error)
	ListMatches(context.Context, models.MatchStatus, int, int) ([]models.MatchView, int, error)
	ListUpcomingMatches(context.Context, time.Time, int, int) ([]models.MatchView, int, error)
}

// RegisterMatchRoutes adds the match list and match details endpoints.
func RegisterMatchRoutes(mux *http.ServeMux, repo matchQuerier) {
	mux.HandleFunc("GET /api/v1/matches", listMatches(repo))
	mux.HandleFunc("GET /api/v1/matches/{match_id}", getMatch(repo))
}

func listMatches(repo matchQuerier) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()

		// An empty status means all matches.
		statuses := []models.MatchStatus{""}
		filter := query.Get("status")
		switch filter {
		case "", "all", "upcoming":
		case "live":
			statuses = []models.MatchStatus{models.StatusLive, models.StatusHalfTime}
		case "scheduled":
			statuses = []models.MatchStatus{models.StatusScheduled}
		case "finished":
			statuses = []models.MatchStatus{models.StatusFinished}
		default:
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid status")
			return
		}

		limit, err := queryInt(query.Get("limit"), 50)
		if err != nil || limit < 1 || limit > 500 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "limit must be between 1 and 500")
			return
		}

		offset, err := queryInt(query.Get("offset"), 0)
		if err != nil || offset < 0 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "offset must be 0 or more")
			return
		}

		if filter == "upcoming" {
			matches, total, err := repo.ListUpcomingMatches(r.Context(), time.Now().UTC(), limit, offset)
			if err != nil {
				writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "database unavailable")
				return
			}
			writeMatchList(w, matches, total, limit, offset)
			return
		}

		matches := []models.MatchView{}
		for _, status := range statuses {
			found, _, err := repo.ListMatches(r.Context(), status, math.MaxInt32, 0)
			if err != nil {
				writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "database unavailable")
				return
			}
			matches = append(matches, found...)
		}

		// The API requires sorting by match_id, then we cut the requested page.
		slices.SortFunc(matches, func(a, b models.MatchView) int {
			return cmp.Compare(a.MatchID, b.MatchID)
		})
		total := len(matches)
		start := min(offset, total)
		end := min(start+limit, total)

		writeMatchList(w, matches[start:end], total, limit, offset)
	}
}

func writeMatchList(w http.ResponseWriter, matches []models.MatchView, total, limit, offset int) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(models.ListMatchesResponse{
		Total:   total,
		Limit:   limit,
		Offset:  offset,
		Matches: matches,
	})
}

func getMatch(repo matchQuerier) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		matchID, err := strconv.ParseInt(r.PathValue("match_id"), 10, 64)
		if err != nil || matchID <= 0 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid match_id")
			return
		}

		match, err := repo.GetMatch(r.Context(), matchID)
		if errors.Is(err, postgres.ErrMatchNotFound) {
			writeError(w, http.StatusNotFound, "MATCH_NOT_FOUND", "match not found")
			return
		}
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "database unavailable")
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(match)
	}
}

// queryInt returns fallback when the query parameter is missing.
func queryInt(value string, fallback int) (int, error) {
	if value == "" {
		return fallback, nil
	}
	return strconv.Atoi(value)
}
