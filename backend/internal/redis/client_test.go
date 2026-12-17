package redis

import (
	"context"
	"testing"
	"time"
)

func TestNewClient(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client, err := NewClient(ctx, "localhost:6379")
	if err != nil {
		t.Fatalf("NewClient() failed: %v", err)
	}

	defer client.Close()

	// Verify that Redis responds to PING.
	err = client.Ping(ctx).Err()
	if err != nil {
		t.Fatalf("Redis PING failed: %v", err)
	}
}
