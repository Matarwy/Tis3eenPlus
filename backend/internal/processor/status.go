package processor

import (
	"context"
	"fmt"
	"strconv"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
	matchredis "github.com/Matarwy/Tis3eenPlus/backend/internal/redis"
	goredis "github.com/redis/go-redis/v9"
)

var updateStatusScript = goredis.NewScript(sequenceComparisonLua + `
local key = KEYS[1]
if redis.call("EXISTS", key) == 0 then
    return -1
end

local incoming = ARGV[1]
local last = redis.call("HGET", key, "status_seq") or "0"

if not isNewerSequence(incoming, last) then
    return 0
end

redis.call("HSET", key, "status", ARGV[2], "status_seq", incoming)
return 1
`)

func updateStatus(
	ctx context.Context,
	client *goredis.Client,
	matchID int64,
	seq int64,
	status models.MatchStatus,
) (bool, error) {
	if seq < 1 {
		return false, fmt.Errorf("status update sequence must be positive: %d", seq)
	}

	result, err := updateStatusScript.Run(ctx, client,
		[]string{matchredis.MatchKey(matchID)},
		strconv.FormatInt(seq, 10), string(status),
	).Int()
	if err != nil {
		return false, fmt.Errorf("update status for match %d: %w", matchID, err)
	}
	if result == -1 {
		return false, fmt.Errorf("match %d has no Redis state", matchID)
	}

	return result == 1, nil
}
