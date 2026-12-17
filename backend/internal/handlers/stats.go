package handlers

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"sync/atomic"
	"time"

	rediskeys "github.com/Matarwy/Tis3eenPlus/backend/internal/redis"
	goredis "github.com/redis/go-redis/v9"
)

type matchCounter interface {
	CountMatches(ctx context.Context) (int64, error)
}

func getStats(
	client *goredis.Client,
	startedAt time.Time,
	requests *atomic.Int64,
	matches matchCounter,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if client == nil {
			unavailable(w, r)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 250*time.Millisecond)
		defer cancel()

		stats, err := rediskeys.ReadEventCounters(ctx, client)
		if err != nil {
			log.Printf("read event counters: %v", err)
			unavailable(w, r)
			return
		}

		if matches != nil {
			dbCtx, cancelDB := context.WithTimeout(r.Context(), 250*time.Millisecond)
			defer cancelDB()

			count, err := matches.CountMatches(dbCtx)
			if err != nil {
				log.Printf("count matches for stats: %v", err)
				unavailable(w, r)
				return
			}
			stats.Matches = count
		}

		stats.Requests = requests.Load()

		stats.UptimeSec = time.Since(startedAt).Seconds()
		if stats.UptimeSec > 0 {
			stats.EventsPerSec = float64(stats.EventsReceived) / stats.UptimeSec
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(stats); err != nil {
			log.Printf("encode stats response: %v", err)
		}
	}
}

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
