package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
	"github.com/Matarwy/Tis3eenPlus/backend/internal/postgres"
	rediskeys "github.com/Matarwy/Tis3eenPlus/backend/internal/redis"
	goredis "github.com/redis/go-redis/v9"
)

var rebuildTimelineScript = goredis.NewScript(`
local merged = {}

local function addEvents(items, preferExisting)
	for _, item in ipairs(items) do
		local seq = string.match(item, '"seq":(%d+)')
		if not seq then
			return redis.error_reply("invalid timeline event: missing seq")
		end

		if not merged[seq] or not preferExisting then
			merged[seq] = item
		end
	end
	return true
end

-- Existing Redis events take precedence for duplicate sequences.
local existing = redis.call("LRANGE", KEYS[1], 0, -1)
local result = addEvents(existing, true)
if type(result) == "table" and result.err then
	return result
end

-- Add PostgreSQL events without replacing existing Redis events.
result = addEvents(ARGV, true)
if type(result) == "table" and result.err then
	return result
end

local sequences = {}
for seq, _ in pairs(merged) do
	table.insert(sequences, seq)
end

table.sort(sequences, function(a, b)
	if #a ~= #b then
		return #a < #b
	end
	return a < b
end)

redis.call("DEL", KEYS[1])
for _, seq in ipairs(sequences) do
	redis.call("RPUSH", KEYS[1], merged[seq])
end

-- Synchronize expiration with the match hash.
local ttl = redis.call("PTTL", KEYS[2])
if ttl > 0 then
	redis.call("PEXPIRE", KEYS[1], ttl)
	redis.call("PEXPIRE", KEYS[3], ttl)
elseif ttl == -1 then
	redis.call("PERSIST", KEYS[1])
	redis.call("PERSIST", KEYS[3])
end

return #sequences
`)

func getMatchEvents(
	matchRepo matchReader,
	timelineRepo timelineReader,
	redisClient *goredis.Client,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		matchID, err := strconv.ParseInt(r.PathValue("match_id"), 10, 64)
		if err != nil || matchID <= 0 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid match_id")
			return
		}

		query := r.URL.Query()

		afterSeq, err := queryInt(query.Get("after_seq"), 0)
		if err != nil || afterSeq < 0 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "after_seq must be 0 or more")
			return
		}

		limit, err := queryInt(query.Get("limit"), 100)
		if err != nil || limit < 1 || limit > 500 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "limit must be between 1 and 500")
			return
		}

		ctx := r.Context()
		matchKey := rediskeys.MatchKey(matchID)
		eventsKey := rediskeys.MatchEventsKey(matchID)

		matchExists, err := redisClient.Exists(ctx, matchKey).Result()
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "redis unavailable")
			return
		}

		eventsExists, err := redisClient.Exists(ctx, eventsKey).Result()
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "redis unavailable")
			return
		}

		if matchExists == 1 && eventsExists == 1 {
			events, err := readTimelineFromRedis(ctx, redisClient, eventsKey)
			if err != nil {
				writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "redis unavailable")
				return
			}

			writeTimelineResponse(w, matchID, events, afterSeq, limit)
			return
		}

		// Cache miss: load the match from PostgreSQL.
		match, err := matchRepo.GetMatch(ctx, matchID)
		if errors.Is(err, postgres.ErrMatchNotFound) {
			writeError(w, http.StatusNotFound, "MATCH_NOT_FOUND", "match not found")
			return
		}
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "database unavailable")
			return
		}

		events, err := timelineRepo.ListTimelineEvents(ctx, matchID)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "database unavailable")
			return
		}

		// Restore the match hash if it has expired.
		_, err = rediskeys.InitializeMatchIfMissing(ctx, redisClient, match)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "redis unavailable")
			return
		}

		// Prepare PostgreSQL events for the atomic Redis rebuild.
		args := make([]interface{}, 0, len(events))
		for _, event := range events {
			payload, err := json.Marshal(event)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to encode timeline")
				return
			}
			args = append(args, string(payload))
		}

		_, err = rebuildTimelineScript.Run(
			ctx,
			redisClient,
			[]string{
				eventsKey,
				matchKey,
				rediskeys.MatchSeenKey(matchID),
			},
			args...,
		).Result()
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "redis unavailable")
			return
		}

		// Read the final merged timeline from Redis.
		eventsExists, err = redisClient.Exists(ctx, eventsKey).Result()
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "redis unavailable")
			return
		}

		if eventsExists == 1 {
			events, err = readTimelineFromRedis(ctx, redisClient, eventsKey)
			if err != nil {
				writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "redis unavailable")
				return
			}
		}

		writeTimelineResponse(w, matchID, events, afterSeq, limit)
	}
}

func readTimelineFromRedis(
	ctx context.Context,
	client *goredis.Client,
	key string,
) ([]models.TimelineEvent, error) {
	items, err := client.LRange(ctx, key, 0, -1).Result()
	if err != nil {
		return nil, err
	}

	events := make([]models.TimelineEvent, 0, len(items))

	for _, item := range items {
		var event models.TimelineEvent
		if err := json.Unmarshal([]byte(item), &event); err != nil {
			return nil, err
		}
		events = append(events, event)
	}

	return events, nil
}

func writeTimelineResponse(
	w http.ResponseWriter,
	matchID int64,
	events []models.TimelineEvent,
	afterSeq int,
	limit int,
) {
	filtered := make([]models.TimelineEvent, 0)

	for _, event := range events {
		if event.Seq > int64(afterSeq) {
			filtered = append(filtered, event)
		}
	}

	if len(filtered) > limit {
		filtered = filtered[:limit]
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(models.MatchTimelineResponse{
		MatchID: matchID,
		Events:  filtered,
	})
}
