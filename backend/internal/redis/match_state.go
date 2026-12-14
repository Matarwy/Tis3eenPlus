package redis

import (
	"context"
	"fmt"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
	goredis "github.com/redis/go-redis/v9"
)

var initializeMatchScript = goredis.NewScript(`
local key = KEYS[1]
if redis.call("EXISTS", key) == 1 then
    return 0
end

redis.call("HSET", key, unpack(ARGV))
return 1
`)

func InitializeMatchIfMissing(
	ctx context.Context,
	client *goredis.Client,
	match models.MatchView,
) (bool, error) {
	created, err := initializeMatchScript.Run(ctx, client,
		[]string{MatchKey(match.MatchID)},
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
