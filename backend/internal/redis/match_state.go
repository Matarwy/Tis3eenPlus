package redis

import (
	"context"
	"fmt"
	"time"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
	goredis "github.com/redis/go-redis/v9"
)

var initializeMatchScript = goredis.NewScript(`
local key = KEYS[1]
if redis.call("EXISTS", key) == 1 then
    return 0
end

redis.call("HSET", key, unpack(ARGV, 2))
if tonumber(ARGV[1]) > 0 then
    redis.call("EXPIRE", key, ARGV[1])
end

return 1
`)

func InitializeMatchIfMissing(
	ctx context.Context,
	client *goredis.Client,
	match models.MatchView,
) (bool, error) {
	var ttlSeconds int64
	if match.Status == models.StatusFinished {
		ttlSeconds = int64(24 * time.Hour / time.Second)
	}

	created, err := initializeMatchScript.Run(ctx, client,
		[]string{MatchKey(match.MatchID)},
		ttlSeconds,
		"home_team", match.HomeTeam,
		"away_team", match.AwayTeam,
		"start_time", match.StartTime,
		"score", match.Score,
		"minute", match.Minute,
		"status", string(match.Status),
		"last_seq", 0,
		"status_seq", 0,
		"yh", match.Cards.Home.Yellow,
		"rh", match.Cards.Home.Red,
		"ya", match.Cards.Away.Yellow,
		"ra", match.Cards.Away.Red,
		"updated_at", match.UpdatedAt,
	).Int()
	if err != nil {
		return false, fmt.Errorf("initialize Redis match %d: %w", match.MatchID, err)
	}

	return created == 1, nil
}
