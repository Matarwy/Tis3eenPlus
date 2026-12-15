package redis

import (
	"context"
	"fmt"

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
