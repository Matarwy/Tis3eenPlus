package processor

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
)

type snapshotWriter interface {
	SaveSnapshot(ctx context.Context, match models.MatchView) error
}

type SnapshotCoalescer struct {
	writer   snapshotWriter
	interval time.Duration

	mu        sync.Mutex
	snapshots map[int64]models.MatchView
}

func NewSnapshotCoalescer(
	writer snapshotWriter,
	interval time.Duration,
) *SnapshotCoalescer {
	if interval <= 0 {
		interval = time.Second
	}

	return &SnapshotCoalescer{
		writer:    writer,
		interval:  interval,
		snapshots: make(map[int64]models.MatchView),
	}
}

// Put keeps only the latest snapshot for each match.
func (c *SnapshotCoalescer) Put(match models.MatchView) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if existing, ok := c.snapshots[match.MatchID]; ok {
		c.snapshots[match.MatchID] = mergeSnapshots(existing, match)
		return
	}

	c.snapshots[match.MatchID] = match
}
func mergeSnapshots(existing, incoming models.MatchView) models.MatchView {
	merged := incoming

	if existing.ScoreSeq > incoming.ScoreSeq {
		merged.Score = existing.Score
		merged.Minute = existing.Minute
		merged.ScoreSeq = existing.ScoreSeq
	}

	if existing.StatusSeq > incoming.StatusSeq {
		merged.Status = existing.Status
		merged.StatusSeq = existing.StatusSeq
	}

	merged.Cards.Home.Yellow = max(existing.Cards.Home.Yellow, incoming.Cards.Home.Yellow)
	merged.Cards.Away.Yellow = max(existing.Cards.Away.Yellow, incoming.Cards.Away.Yellow)
	merged.Cards.Home.Red = max(existing.Cards.Home.Red, incoming.Cards.Home.Red)
	merged.Cards.Away.Red = max(existing.Cards.Away.Red, incoming.Cards.Away.Red)

	merged.LastSeq = max(existing.LastSeq, incoming.LastSeq)

	return merged
}

// Run periodically persists pending snapshots.
func (c *SnapshotCoalescer) Run(ctx context.Context) {
	ticker := time.NewTicker(c.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := c.Flush(ctx); err != nil {
				log.Printf("snapshot coalescer flush failed: %v", err)
			}
		}
	}
}

// Flush persists pending snapshots and keeps failed ones for retry.
func (c *SnapshotCoalescer) Flush(ctx context.Context) error {
	c.mu.Lock()
	pending := c.snapshots
	c.snapshots = make(map[int64]models.MatchView)
	c.mu.Unlock()

	var firstErr error

	for id, snapshot := range pending {
		if err := c.writer.SaveSnapshot(ctx, snapshot); err != nil {
			c.mu.Lock()
			if newer, exists := c.snapshots[id]; exists {
				c.snapshots[id] = mergeSnapshots(snapshot, newer)
			} else {
				c.snapshots[id] = snapshot
			}
			c.mu.Unlock()

			if firstErr == nil {
				firstErr = err
			}
		}
	}

	return firstErr
}
