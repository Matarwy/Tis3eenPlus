package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
	"github.com/Matarwy/Tis3eenPlus/backend/internal/postgres"
	rediskeys "github.com/Matarwy/Tis3eenPlus/backend/internal/redis"
	goredis "github.com/redis/go-redis/v9"
)

type matchCreator interface {
	CreateMatch(context.Context, models.CreateMatchRequest, time.Time) error
}
type matchReader interface {
	GetMatch(context.Context, int64) (models.MatchView, error)
}
type eventRepository interface {
	PrepareEvent(context.Context, int64, *int64) (int64, error)
}

type eventPublisher interface {
	Publish(context.Context, models.Event) error
}

func RegisterRoutes(
	mux *http.ServeMux,
	repo matchCreator,
	reader matchReader,
	eventRepo eventRepository,
	producer eventPublisher,
	redisClient *goredis.Client,
) {
	mux.HandleFunc("POST /api/v1/matches", createMatch(repo))

	mux.HandleFunc("GET /api/v1/matches", unavailable)
	mux.HandleFunc("GET /api/v1/matches/{match_id}", unavailable)
	mux.HandleFunc(
		"GET /api/v1/matches/{match_id}/score",
		getMatchScore(reader, redisClient),
	)
	mux.HandleFunc("GET /api/v1/matches/{match_id}/events", unavailable)
	mux.HandleFunc("POST /api/v1/events", ingestEvent(eventRepo, producer))
	mux.HandleFunc("POST /api/v1/events/batch", unavailable)
	mux.HandleFunc("GET /api/v1/health", unavailable)
	mux.HandleFunc("GET /api/v1/stats", unavailable)
}

func getMatchScore(repo matchReader, redisClient *goredis.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Read the match ID from the URL.
		matchID, err := strconv.ParseInt(r.PathValue("match_id"), 10, 64)
		if err != nil || matchID <= 0 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid match_id")
			return
		}

		ctx := r.Context()
		key := rediskeys.MatchKey(matchID)

		// Try to get the match from Redis first.
		cached, err := redisClient.HGetAll(ctx, key).Result()
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "redis unavailable")
			return
		}

		// Check whether Redis contains all required score fields.
		if len(cached) > 0 {
			minute, minuteErr := strconv.Atoi(cached["minute"])

			status := models.MatchStatus(cached["status"])

			validStatus := status == models.StatusScheduled ||
				status == models.StatusLive ||
				status == models.StatusHalfTime ||
				status == models.StatusFinished

			if minuteErr == nil &&
				minute >= 0 && minute <= 150 &&
				cached["home_team"] != "" &&
				cached["away_team"] != "" &&
				scorePattern.MatchString(cached["score"]) &&
				validStatus {
				score := models.ScoreView{
					MatchID:  matchID,
					HomeTeam: cached["home_team"],
					AwayTeam: cached["away_team"],
					Score:    cached["score"],
					Minute:   minute,
					Status:   models.MatchStatus(cached["status"]),
				}

				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(score)
				return
			}
		}

		// Cache miss: get the match from PostgreSQL.
		match, err := repo.GetMatch(ctx, matchID)

		if errors.Is(err, postgres.ErrMatchNotFound) {
			writeError(w, http.StatusNotFound, "MATCH_NOT_FOUND", "match not found")
			return
		}

		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "database unavailable")
			return
		}

		// Store the score fields in the Redis hash.
		err = redisClient.HSet(ctx, key, map[string]interface{}{
			"home_team":  match.HomeTeam,
			"away_team":  match.AwayTeam,
			"start_time": match.StartTime,
			"score":      match.Score,
			"minute":     strconv.Itoa(match.Minute),
			"status":     string(match.Status),
			"last_seq":   strconv.FormatInt(match.LastSeq, 10),
			"yh":         strconv.Itoa(match.Cards.Home.Yellow),
			"rh":         strconv.Itoa(match.Cards.Home.Red),
			"ya":         strconv.Itoa(match.Cards.Away.Yellow),
			"ra":         strconv.Itoa(match.Cards.Away.Red),
			"updated_at": match.UpdatedAt,
		}).Err()

		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "redis unavailable")
			return
		}

		// Finished matches expire after 24 hours.
		if match.Status == models.StatusFinished {
			err = redisClient.Expire(ctx, key, 24*time.Hour).Err()
		} else {
			err = redisClient.Persist(ctx, key).Err()
		}

		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "redis unavailable")
			return
		}

		// Return the score after the cache has been updated.
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(match.ScoreView)
	}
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

var scorePattern = regexp.MustCompile(`^[0-9]+-[0-9]+$`)

func ingestEvent(repo eventRepository, producer eventPublisher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var event models.Event

		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()

		if err := decoder.Decode(&event); err != nil {
			writeError(w, http.StatusBadRequest, "INVALID_JSON", "invalid JSON")
			return
		}

		var extra any
		if err := decoder.Decode(&extra); err != io.EOF {
			writeError(w, http.StatusBadRequest, "INVALID_BODY", "request must contain one JSON object")
			return
		}

		if event.Type == "" {
			event.Type = models.EventScoreUpdate
		}

		event.Score = strings.TrimSpace(event.Score)
		event.Team = strings.ToLower(strings.TrimSpace(event.Team))
		event.Player = strings.TrimSpace(event.Player)
		event.Reason = strings.TrimSpace(event.Reason)
		if len(event.EventID) > 64 {
			writeError(w, http.StatusUnprocessableEntity, "INVALID_EVENT", "event_id must not exceed 64 characters")
			return
		}

		if event.MatchID <= 0 || event.Score == "" {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "match_id and score are required")
			return
		}

		if !scorePattern.MatchString(event.Score) {
			writeError(w, http.StatusUnprocessableEntity, "INVALID_SCORE", "invalid score format")
			return
		}

		if event.Minute == nil || *event.Minute < 0 || *event.Minute > 150 {
			writeError(w, http.StatusUnprocessableEntity, "INVALID_MINUTE", "minute must be between 0 and 150")
			return
		}

		validTypes := map[models.EventType]bool{
			models.EventKickoff:     true,
			models.EventGoal:        true,
			models.EventYellowCard:  true,
			models.EventRedCard:     true,
			models.EventHalfTime:    true,
			models.EventSecondHalf:  true,
			models.EventFullTime:    true,
			models.EventScoreUpdate: true,
		}

		if !validTypes[event.Type] {
			writeError(w, http.StatusUnprocessableEntity, "INVALID_EVENT", "unknown event type")
			return
		}

		needsPlayer := event.Type == models.EventGoal ||
			event.Type == models.EventYellowCard ||
			event.Type == models.EventRedCard

		if needsPlayer {
			if event.Team != "home" && event.Team != "away" {
				writeError(w, http.StatusUnprocessableEntity, "INVALID_TEAM", "team must be home or away")
				return
			}

			if event.Player == "" {
				writeError(w, http.StatusUnprocessableEntity, "INVALID_EVENT", "player is required")
				return
			}
		}

		if event.Type == models.EventRedCard &&
			event.Reason != "" &&
			event.Reason != "STRAIGHT_RED" &&
			event.Reason != "SECOND_YELLOW" {
			writeError(w, http.StatusUnprocessableEntity, "INVALID_EVENT", "invalid red card reason")
			return
		}

		if event.TS == "" {
			event.TS = time.Now().UTC().Format(time.RFC3339Nano)
		} else {
			parsed, err := time.Parse(time.RFC3339Nano, event.TS)
			if err != nil {
				writeError(w, http.StatusUnprocessableEntity, "INVALID_EVENT", "invalid event timestamp")
				return
			}
			event.TS = parsed.UTC().Format(time.RFC3339Nano)
		}

		seq, err := repo.PrepareEvent(r.Context(), event.MatchID, event.Seq)

		if errors.Is(err, postgres.ErrMatchNotFound) {
			writeError(w, http.StatusNotFound, "MATCH_NOT_FOUND", "match not found")
			return
		}

		if errors.Is(err, postgres.ErrInvalidSequence) {
			writeError(w, http.StatusUnprocessableEntity, "INVALID_SEQ", "sequence must be greater than last sequence")
			return
		}

		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "database unavailable")
			return
		}

		event.Seq = &seq

		if event.EventID == "" {
			event.EventID = fmt.Sprintf("%d-%d", event.MatchID, seq)
		}

		if err := producer.Publish(r.Context(), event); err != nil {
			writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "failed to publish event")
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(models.AcceptEventResponse{
			Status: "accepted",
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
