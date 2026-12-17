package redis

import (
	"context"
	"fmt"
	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
	goredis "github.com/redis/go-redis/v9"
	"time"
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
		"last_seq", match.ScoreSeq,
		"status_seq", match.StatusSeq,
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

// GetMatchSnapshot reads the latest match state from Redis.
func GetMatchSnapshot(
	ctx context.Context,
	client *goredis.Client,
	matchID int64,
) (models.MatchView, error) {
	values, err := client.HGetAll(ctx, MatchKey(matchID)).Result()
	if err != nil {
		return models.MatchView{}, fmt.Errorf("read Redis match %d: %w", matchID, err)
	}

	if len(values) == 0 {
		return models.MatchView{}, fmt.Errorf("match %d has no Redis state", matchID)
	}

	var match models.MatchView
	match.MatchID = matchID
	match.HomeTeam = values["home_team"]
	match.AwayTeam = values["away_team"]
	match.Score = values["score"]
	match.Status = models.MatchStatus(values["status"])
	match.StartTime = values["start_time"]
	match.UpdatedAt = values["updated_at"]

	if _, err := fmt.Sscan(values["minute"], &match.Minute); err != nil {
		return models.MatchView{}, fmt.Errorf("parse match minute: %w", err)
	}

	if _, err := fmt.Sscan(values["last_seq"], &match.ScoreSeq); err != nil {
		return models.MatchView{}, fmt.Errorf("parse score sequence: %w", err)
	}

	if _, err := fmt.Sscan(values["status_seq"], &match.StatusSeq); err != nil {
		return models.MatchView{}, fmt.Errorf("parse status sequence: %w", err)
	}

	match.LastSeq = match.ScoreSeq
	if match.StatusSeq > match.LastSeq {
		match.LastSeq = match.StatusSeq
	}

	if _, err := fmt.Sscan(values["yh"], &match.Cards.Home.Yellow); err != nil {
		return models.MatchView{}, fmt.Errorf("parse home yellow cards: %w", err)
	}
	if _, err := fmt.Sscan(values["ya"], &match.Cards.Away.Yellow); err != nil {
		return models.MatchView{}, fmt.Errorf("parse away yellow cards: %w", err)
	}
	if _, err := fmt.Sscan(values["rh"], &match.Cards.Home.Red); err != nil {
		return models.MatchView{}, fmt.Errorf("parse home red cards: %w", err)
	}
	if _, err := fmt.Sscan(values["ra"], &match.Cards.Away.Red); err != nil {
		return models.MatchView{}, fmt.Errorf("parse away red cards: %w", err)
	}

	return match, nil

}
