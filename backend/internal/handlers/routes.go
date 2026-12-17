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
	"sync/atomic"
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
type timelineReader interface {
	ListTimelineEvents(context.Context, int64) ([]models.TimelineEvent, error)
}

type eventRepository interface {
	PrepareEvent(context.Context, int64, *int64) (int64, error)
}

type eventPublisher interface {
	Publish(context.Context, models.Event) error
	PublishBatch(context.Context, []models.Event) ([]error, error)
}

func RegisterRoutes(
	mux *http.ServeMux,
	repo matchCreator,
	reader matchReader,
	eventRepo eventRepository,
	producer eventPublisher,
	redisClient *goredis.Client,
) http.Handler {
	var requests atomic.Int64

	mux.HandleFunc("POST /api/v1/matches", createMatch(repo))

	mux.HandleFunc(
		"GET /api/v1/matches/{match_id}/score",
		getMatchScore(reader, redisClient),
	)
	timelineRepo, ok := reader.(timelineReader)
	if ok && redisClient != nil {
		mux.HandleFunc(
			"GET /api/v1/matches/{match_id}/events",
			getMatchEvents(reader, timelineRepo, redisClient),
		)
	} else {
		mux.HandleFunc("GET /api/v1/matches/{match_id}/events", unavailable)
	}
	mux.HandleFunc("POST /api/v1/events", ingestEvent(eventRepo, producer, redisClient))
	mux.HandleFunc("POST /api/v1/events/batch", ingestEventBatch(eventRepo, producer, redisClient))
	matches, _ := reader.(matchCounter)
	mux.HandleFunc("GET /api/v1/stats", getStats(redisClient, time.Now(), &requests, matches))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		mux.ServeHTTP(w, r)
	})
}

func getMatchScore(repo matchReader, redisClient *goredis.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		matchID, err := strconv.ParseInt(r.PathValue("match_id"), 10, 64)
		if err != nil || matchID <= 0 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid match_id")
			return
		}

		ctx := r.Context()
		key := rediskeys.MatchKey(matchID)

		cached, err := redisClient.HGetAll(ctx, key).Result()
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "redis unavailable")
			return
		}
		if score, ok := cachedScoreView(matchID, cached); ok {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(score)
			return
		}

		match, err := repo.GetMatch(ctx, matchID)
		if errors.Is(err, postgres.ErrMatchNotFound) {
			writeError(w, http.StatusNotFound, "MATCH_NOT_FOUND", "match not found")
			return
		}
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "database unavailable")
			return
		}

		created, err := rediskeys.InitializeMatchIfMissing(ctx, redisClient, match)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "redis unavailable")
			return
		}

		score := match.ScoreView
		if !created {
			current, err := redisClient.HGetAll(ctx, key).Result()
			if err != nil {
				writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "redis unavailable")
				return
			}
			if currentScore, ok := cachedScoreView(matchID, current); ok {
				score = currentScore
			}
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(score)
	}
}

func cachedScoreView(matchID int64, cached map[string]string) (models.ScoreView, bool) {
	minute, err := strconv.Atoi(cached["minute"])
	status := models.MatchStatus(cached["status"])

	switch status {
	case models.StatusScheduled, models.StatusLive, models.StatusHalfTime, models.StatusFinished:
	default:
		return models.ScoreView{}, false
	}

	if err != nil || minute < 0 || minute > 150 ||
		cached["home_team"] == "" || cached["away_team"] == "" ||
		!scorePattern.MatchString(cached["score"]) {
		return models.ScoreView{}, false
	}

	return models.ScoreView{
		MatchID:  matchID,
		HomeTeam: cached["home_team"],
		AwayTeam: cached["away_team"],
		Score:    cached["score"],
		Minute:   minute,
		Status:   status,
	}, true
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

func ingestEvent(repo eventRepository, producer eventPublisher, redisClient *goredis.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {

		var published, rejected int64

		defer func() {
			recordIngestion(r.Context(), redisClient, published, rejected)
		}()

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

		if validationErr := validateEvent(&event); validationErr != nil {
			rejected = 1
			writeError(w, validationErr.status, validationErr.code, validationErr.message)
			return
		}

		seq, err := repo.PrepareEvent(r.Context(), event.MatchID, event.Seq)

		if errors.Is(err, postgres.ErrMatchNotFound) {
			rejected = 1
			writeError(w, http.StatusNotFound, "MATCH_NOT_FOUND", "match not found")
			return
		}

		if errors.Is(err, postgres.ErrInvalidSequence) {
			rejected = 1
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

		published = 1

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(models.AcceptEventResponse{
			Status: "accepted",
		})
	}
}

type eventValidationError struct {
	status  int
	code    string
	message string
}

func validateEvent(event *models.Event) *eventValidationError {
	if event.Type == "" {
		event.Type = models.EventScoreUpdate
	}

	event.Score = strings.TrimSpace(event.Score)
	event.Team = strings.ToLower(strings.TrimSpace(event.Team))
	event.Player = strings.TrimSpace(event.Player)
	event.Reason = strings.TrimSpace(event.Reason)

	if len(event.EventID) > 64 {
		return &eventValidationError{
			http.StatusUnprocessableEntity, "INVALID_EVENT", "event_id must not exceed 64 characters",
		}
	}
	if event.MatchID <= 0 || event.Score == "" {
		return &eventValidationError{
			http.StatusBadRequest, "VALIDATION_ERROR", "match_id and score are required",
		}
	}
	if !scorePattern.MatchString(event.Score) {
		return &eventValidationError{
			http.StatusUnprocessableEntity, "INVALID_SCORE", "invalid score format",
		}
	}
	if event.Minute == nil || *event.Minute < 0 || *event.Minute > 150 {
		return &eventValidationError{
			http.StatusUnprocessableEntity, "INVALID_MINUTE", "minute must be between 0 and 150",
		}
	}

	switch event.Type {
	case models.EventKickoff, models.EventGoal, models.EventYellowCard, models.EventRedCard,
		models.EventHalfTime, models.EventSecondHalf, models.EventFullTime, models.EventScoreUpdate:
	default:
		return &eventValidationError{
			http.StatusUnprocessableEntity, "INVALID_EVENT", "unknown event type",
		}
	}

	needsPlayer := event.Type == models.EventGoal ||
		event.Type == models.EventYellowCard ||
		event.Type == models.EventRedCard

	if needsPlayer {
		if event.Team != "home" && event.Team != "away" {
			return &eventValidationError{
				http.StatusUnprocessableEntity, "INVALID_TEAM", "team must be home or away",
			}
		}
		if event.Player == "" {
			return &eventValidationError{
				http.StatusUnprocessableEntity, "INVALID_EVENT", "player is required",
			}
		}
	}

	if event.Type == models.EventRedCard && event.Reason != "" &&
		event.Reason != "STRAIGHT_RED" && event.Reason != "SECOND_YELLOW" {
		return &eventValidationError{
			http.StatusUnprocessableEntity, "INVALID_EVENT", "invalid red card reason",
		}
	}

	if event.TS == "" {
		event.TS = time.Now().UTC().Format(time.RFC3339Nano)
	} else {
		parsed, err := time.Parse(time.RFC3339Nano, event.TS)
		if err != nil {
			return &eventValidationError{
				http.StatusUnprocessableEntity, "INVALID_EVENT", "invalid event timestamp",
			}
		}
		event.TS = parsed.UTC().Format(time.RFC3339Nano)
	}

	return nil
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
