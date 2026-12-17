package processor

import (
	"context"
	"errors"
	"testing"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
)

type coalescerTestWriter struct {
	failCount int
	saved     []models.MatchView
}

func (w *coalescerTestWriter) SaveSnapshot(
	_ context.Context,
	snapshot models.MatchView,
) error {
	if w.failCount > 0 {
		w.failCount--
		return errors.New("database unavailable")
	}

	w.saved = append(w.saved, snapshot)
	return nil
}

func TestSnapshotCoalescerRetriesFailedSnapshot(t *testing.T) {
	writer := &coalescerTestWriter{failCount: 1}
	coalescer := NewSnapshotCoalescer(writer, 0)

	snapshot := models.MatchView{
		MatchID:   1001,
		Score:     "1-0",
		Minute:    12,
		Status:    models.StatusLive,
		LastSeq:   1,
		ScoreSeq:  1,
		StatusSeq: 1,
	}

	coalescer.Put(snapshot)

	if err := coalescer.Flush(context.Background()); err == nil {
		t.Fatal("expected first flush to fail")
	}

	if len(writer.saved) != 0 {
		t.Fatalf("saved snapshots after failed flush = %d, want 0", len(writer.saved))
	}

	if err := coalescer.Flush(context.Background()); err != nil {
		t.Fatalf("second flush failed: %v", err)
	}

	if len(writer.saved) != 1 {
		t.Fatalf("saved snapshots = %d, want 1", len(writer.saved))
	}

	if writer.saved[0].Score != "1-0" || writer.saved[0].LastSeq != 1 {
		t.Fatalf("saved snapshot = %+v, want original snapshot", writer.saved[0])
	}
}

func TestSnapshotCoalescerMergesSnapshots(t *testing.T) {
	writer := &coalescerTestWriter{}
	coalescer := NewSnapshotCoalescer(writer, 0)

	coalescer.Put(models.MatchView{
		MatchID:   1002,
		Score:     "2-0",
		Minute:    30,
		Status:    models.StatusLive,
		LastSeq:   5,
		ScoreSeq:  5,
		StatusSeq: 3,
		Cards: models.MatchCards{
			Home: models.CardCounts{Yellow: 2},
		},
	})

	coalescer.Put(models.MatchView{
		MatchID:   1002,
		Score:     "1-0",
		Minute:    20,
		Status:    models.StatusHalfTime,
		LastSeq:   4,
		ScoreSeq:  4,
		StatusSeq: 6,
		Cards: models.MatchCards{
			Home: models.CardCounts{Yellow: 1, Red: 1},
			Away: models.CardCounts{Yellow: 1},
		},
	})

	if err := coalescer.Flush(context.Background()); err != nil {
		t.Fatalf("flush failed: %v", err)
	}

	if len(writer.saved) != 1 {
		t.Fatalf("saved snapshots = %d, want 1", len(writer.saved))
	}

	got := writer.saved[0]

	if got.Score != "2-0" || got.Minute != 30 || got.ScoreSeq != 5 {
		t.Errorf("score state = %s at minute %d, seq %d; want 2-0 at 30, seq 5",
			got.Score, got.Minute, got.ScoreSeq)
	}

	if got.Status != models.StatusHalfTime || got.StatusSeq != 6 {
		t.Errorf("status = %s, seq %d; want HALF_TIME, seq 6",
			got.Status, got.StatusSeq)
	}

	if got.LastSeq != 5 {
		t.Errorf("LastSeq = %d, want 5", got.LastSeq)
	}

	if got.Cards.Home.Yellow != 2 ||
		got.Cards.Home.Red != 1 ||
		got.Cards.Away.Yellow != 1 {
		t.Errorf("cards were not merged correctly: %+v", got.Cards)
	}
}
