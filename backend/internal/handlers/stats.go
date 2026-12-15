package handlers

import (
	"context"
	"log"
	"time"

	rediskeys "github.com/Matarwy/Tis3eenPlus/backend/internal/redis"
	goredis "github.com/redis/go-redis/v9"
)

func recordIngestion(ctx context.Context, client *goredis.Client, published, rejected int64) {
	if client == nil || (published == 0 && rejected == 0) {
		return
	}

	statsCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 250*time.Millisecond)
	defer cancel()

	if err := rediskeys.RecordIngestion(statsCtx, client, published, rejected); err != nil {
		log.Printf("record ingestion stats: %v", err)
	}
}
