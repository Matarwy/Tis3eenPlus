package redis

import (
	"testing"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"
)

func TestRecordIngestionIncrementsCounters(t *testing.T) {
	server := miniredis.RunT(t)
	client := goredis.NewClient(&goredis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	ctx := t.Context()
	if err := client.HSet(ctx, statsKey,
		"events_received", 10,
		"events_rejected", 4,
	).Err(); err != nil {
		t.Fatalf("seed ingestion counters: %v", err)
	}

	if err := RecordIngestion(ctx, client, 2, 3); err != nil {
		t.Fatalf("record ingestion: %v", err)
	}

	got, err := client.HGetAll(ctx, statsKey).Result()
	if err != nil {
		t.Fatalf("read ingestion counters: %v", err)
	}
	if got["events_received"] != "12" || got["events_rejected"] != "7" {
		t.Fatalf("events_received = %q, events_rejected = %q; want 12 and 7",
			got["events_received"], got["events_rejected"])
	}
}
