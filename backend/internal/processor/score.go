package processor

import (
	"context"
	"fmt"
	"strconv"

	matchredis "github.com/Matarwy/Tis3eenPlus/backend/internal/redis"
	goredis "github.com/redis/go-redis/v9"
)

const sequenceComparisonLua = `
local function isNewerSequence(incoming, last)
    -- Compare canonical decimal strings without losing int64 precision.
    return #incoming > #last or (#incoming == #last and incoming > last)
end
`

var updateScoreScript = goredis.NewScript(sequenceComparisonLua + `
local key = KEYS[1]
if redis.call("EXISTS", key) == 0 then
    return -1
end

local last = redis.call("HGET", key, "last_seq") or "0"
local incoming = ARGV[1]

-- Compare canonical non-negative decimal strings without losing int64 precision.
if not isNewerSequence(incoming, last) then
    return 0
end

redis.call("HSET", key,
    "score", ARGV[2],
    "minute", ARGV[3],
    "last_seq", incoming)
return 1
`)

func updateScore(
	ctx context.Context,
	client *goredis.Client,
	matchID int64,
	seq int64,
	score string,
	minute int,
) (bool, error) {
	if seq < 1 {
		return false, fmt.Errorf("score update sequence must be positive: %d", seq)
	}

	result, err := updateScoreScript.Run(ctx, client,
		[]string{matchredis.MatchKey(matchID)},
		strconv.FormatInt(seq, 10), score, minute,
	).Int()
	if err != nil {
		return false, fmt.Errorf("update score for match %d: %w", matchID, err)
	}
	if result == -1 {
		return false, fmt.Errorf("match %d has no Redis state", matchID)
	}

	return result == 1, nil
}
