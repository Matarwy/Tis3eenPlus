package processor

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	matchredis "github.com/Matarwy/Tis3eenPlus/backend/internal/redis"
	goredis "github.com/redis/go-redis/v9"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
)

var errMatchStateMissing = errors.New("match has no Redis state")

const sequenceComparisonLua = `
local function isNewerSequence(incoming, last)
    -- Compare canonical decimal strings without losing int64 precision.
    return #incoming > #last or (#incoming == #last and incoming > last)
end
`

var updateMatchStateScript = goredis.NewScript(sequenceComparisonLua + `
local key = KEYS[1]
if redis.call("EXISTS", key) == 0 then
    return -1
end

local eventID = ARGV[6]

if eventID ~= "" and redis.call("SISMEMBER", KEYS[2], eventID) == 1 then
    return 2
end

local incoming = ARGV[1]
local applied = 0

local timeline = ARGV[7]
local before = nil

if timeline ~= "" then
    local tail = redis.call("LINDEX", KEYS[3], -1)
    if tail then
        local tailSeq = string.match(tail, '^{"seq":(%d+),')
        if not tailSeq then
            return redis.error_reply("invalid timeline entry")
        end
        if isNewerSequence(tailSeq, incoming) then
            for _, item in ipairs(redis.call("LRANGE", KEYS[3], 0, -1)) do
                local itemSeq = string.match(item, '^{"seq":(%d+),')
                if not itemSeq then
                    return redis.error_reply("invalid timeline entry")
                end
                if isNewerSequence(itemSeq, incoming) then
                    before = item
                    break
                end
            end
        end
    end
end

if ARGV[5] == "1" then
    local last = redis.call("HGET", key, "last_seq") or "0"
    if isNewerSequence(incoming, last) then
        redis.call("HSET", key,
            "score", ARGV[2],
            "minute", ARGV[3],
            "last_seq", incoming)
        applied = 1
    end
end

local statusApplied = false
local nextStatus = ARGV[4]

if nextStatus ~= "" then
    local last = redis.call("HGET", key, "status_seq") or "0"
    if isNewerSequence(incoming, last) then
        redis.call("HSET", key, "status", nextStatus, "status_seq", incoming)
        statusApplied = true
        applied = 1
    end
end

for i = 9, #ARGV do
    redis.call("HINCRBY", key, ARGV[i], 1)
    applied = 1
end

if timeline ~= "" then
    if before then
        redis.call("LINSERT", KEYS[3], "BEFORE", before, timeline)
    else
        redis.call("RPUSH", KEYS[3], timeline)
    end
    applied = 1
end

if eventID ~= "" then
    redis.call("SADD", KEYS[2], eventID)
end

if statusApplied then
    local matchID = ARGV[8]
    if nextStatus == "LIVE" or nextStatus == "HALF_TIME" then
        redis.call("SADD", KEYS[4], matchID)
    else
        redis.call("SREM", KEYS[4], matchID)
    end

    for i = 1, 3 do
        if nextStatus == "FINISHED" then
            redis.call("EXPIRE", KEYS[i], 86400)
        else
            redis.call("PERSIST", KEYS[i])
        end
    end
elseif eventID ~= "" then
    local ttl = redis.call("PTTL", key)
    if ttl > 0 then
        redis.call("PEXPIRE", KEYS[2], ttl)
        redis.call("PEXPIRE", KEYS[3], ttl)
    end
end

return applied
`)

func updateScore(
	ctx context.Context,
	client *goredis.Client,
	matchID int64,
	seq int64,
	score string,
	minute int,
) (bool, error) {
	return updateMatchState(ctx, client, matchID, seq, score, minute, "", "1", "", "")
}

type processingOutcome int

const (
	outcomeStale     processingOutcome = 0
	outcomeApplied   processingOutcome = 1
	outcomeDuplicate processingOutcome = 2
)

func updateMatchState(
	ctx context.Context,
	client *goredis.Client,
	matchID int64,
	seq int64,
	score string,
	minute int,
	status models.MatchStatus,
	writeScore string,
	eventID string,
	timelineJSON string,
	cardFields ...string,
) (bool, error) {
	outcome, err := applyMatchState(
		ctx, client, matchID, seq, score, minute,
		status, writeScore, eventID, timelineJSON, cardFields...,
	)
	return outcome == outcomeApplied, err
}

func applyMatchState(
	ctx context.Context,
	client *goredis.Client,
	matchID int64,
	seq int64,
	score string,
	minute int,
	status models.MatchStatus,
	writeScore string,
	eventID string,
	timelineJSON string,
	cardFields ...string,
) (processingOutcome, error) {
	if seq < 1 {
		return outcomeStale, fmt.Errorf("match update sequence must be positive: %d", seq)
	}

	if timelineJSON != "" && eventID == "" {
		return outcomeStale, fmt.Errorf("timeline update for match %d requires an event ID", matchID)
	}

	if len(cardFields) > 0 && eventID == "" {
		return outcomeStale, fmt.Errorf("card update for match %d requires an event ID", matchID)
	}

	args := []any{
		strconv.FormatInt(seq, 10), score, minute, string(status), writeScore,
		eventID, timelineJSON, strconv.FormatInt(matchID, 10),
	}

	for _, field := range cardFields {
		args = append(args, field)
	}

	result, err := updateMatchStateScript.Run(ctx, client,
		[]string{
			matchredis.MatchKey(matchID),
			matchredis.MatchSeenKey(matchID),
			matchredis.MatchEventsKey(matchID),
			matchredis.MatchesLiveKey(),
		},
		args...,
	).Int()
	if err != nil {
		return outcomeStale, fmt.Errorf("update Redis state for match %d: %w", matchID, err)
	}
	if result == -1 {
		return outcomeStale, fmt.Errorf("match %d: %w", matchID, errMatchStateMissing)
	}

	return processingOutcome(result), nil
}
