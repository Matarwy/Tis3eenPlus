package redis

import (
	"context"
	"fmt"
	"strconv"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
	goredis "github.com/redis/go-redis/v9"
)

const statsKey = "stats:global"

func RecordIngestion(
	ctx context.Context,
	client *goredis.Client,
	published int64,
	rejected int64,
) error {
	if published < 0 || rejected < 0 {
		return fmt.Errorf("ingestion counts must be non-negative")
	}
	if published == 0 && rejected == 0 {
		return nil
	}

	_, err := client.TxPipelined(ctx, func(pipe goredis.Pipeliner) error {
		pipe.HIncrBy(ctx, statsKey, "events_received", published)
		pipe.HIncrBy(ctx, statsKey, "events_rejected", rejected)
		return nil
	})
	if err != nil {
		return fmt.Errorf("record ingestion counters: %w", err)
	}
	return nil
}

func RecordProcessing(ctx context.Context, client *goredis.Client, counter string) error {
	if err := client.HIncrBy(ctx, statsKey, counter, 1).Err(); err != nil {
		return fmt.Errorf("record processing counter %s: %w", counter, err)
	}
	return nil
}

func ReadEventCounters(ctx context.Context, client *goredis.Client) (models.StatsResponse, error) {
	values, err := client.HGetAll(ctx, statsKey).Result()
	if err != nil {
		return models.StatsResponse{}, fmt.Errorf("read event counters: %w", err)
	}

	var stats models.StatsResponse
	counters := []struct {
		field string
		dest  *int64
	}{
		{"events_received", &stats.EventsReceived},
		{"events_applied", &stats.EventsApplied},
		{"events_stale", &stats.EventsStale},
		{"events_duplicate", &stats.EventsDuplicate},
		{"events_rejected", &stats.EventsRejected},
	}

	for _, counter := range counters {
		raw, ok := values[counter.field]
		if !ok {
			continue
		}

		value, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return models.StatsResponse{}, fmt.Errorf("parse counter %s: %w", counter.field, err)
		}
		*counter.dest = value
	}

	return stats, nil
}
