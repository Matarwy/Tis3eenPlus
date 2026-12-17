package processor

import (
	"context"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
	goredis "github.com/redis/go-redis/v9"
)

func updateStatus(
	ctx context.Context,
	client *goredis.Client,
	matchID int64,
	seq int64,
	status models.MatchStatus,
) (bool, error) {
	return updateMatchState(ctx, client, matchID, seq, "", 0, status, "0", "", "")
}
