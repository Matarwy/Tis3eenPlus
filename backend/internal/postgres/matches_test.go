package postgres

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
)

func TestPostgresPersistenceAndReplay(t *testing.T) {
	dsn := os.Getenv("POSTGRES_TEST_DSN")
	if dsn == "" {
		t.Skip("POSTGRES_TEST_DSN is not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}

	adminPool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer adminPool.Close()

	if err := adminPool.Ping(ctx); err != nil {
		t.Fatal(err)
	}

	schema := fmt.Sprintf("t23_test_%d", time.Now().UnixNano())

	if _, err := adminPool.Exec(ctx, `CREATE SCHEMA `+schema); err != nil {
		t.Fatal(err)
	}

	defer func() {
		_, _ = adminPool.Exec(
			context.Background(),
			`DROP SCHEMA `+schema+` CASCADE`,
		)
	}()

	config.ConnConfig.RuntimeParams["search_path"] = schema

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		t.Fatal(err)
	}

	_, err = pool.Exec(ctx, `
		CREATE TABLE matches (
			match_id BIGINT PRIMARY KEY,
			home_team VARCHAR(80) NOT NULL,
			away_team VARCHAR(80) NOT NULL,
			start_time TIMESTAMPTZ NOT NULL,
			score VARCHAR(9) NOT NULL DEFAULT '0-0',
			minute SMALLINT NOT NULL DEFAULT 0,
			status VARCHAR(16) NOT NULL DEFAULT 'SCHEDULED',
			last_seq BIGINT NOT NULL DEFAULT 0,
			yellow_home SMALLINT NOT NULL DEFAULT 0,
			yellow_away SMALLINT NOT NULL DEFAULT 0,
			red_home SMALLINT NOT NULL DEFAULT 0,
			red_away SMALLINT NOT NULL DEFAULT 0,
			updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
			score_seq BIGINT NOT NULL DEFAULT 0,
			status_seq BIGINT NOT NULL DEFAULT 0
		);

		CREATE TABLE match_events (
			event_id VARCHAR(64) PRIMARY KEY,
			match_id BIGINT NOT NULL REFERENCES matches(match_id) ON DELETE CASCADE,
			seq BIGINT NOT NULL,
			type VARCHAR(16) NOT NULL,
			minute SMALLINT NOT NULL,
			team VARCHAR(4),
			player VARCHAR(80),
			reason VARCHAR(24),
			score VARCHAR(9) NOT NULL,
			ts TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE (match_id, seq)
		);
	`)
	if err != nil {
		t.Fatal(err)
	}

	repo := NewMatchRepository(pool)

	matchID := time.Now().UnixNano()
	startTime := time.Now().UTC()

	err = repo.CreateMatch(ctx, models.CreateMatchRequest{
		MatchID:  matchID,
		HomeTeam: "Home",
		AwayTeam: "Away",
	}, startTime)
	if err != nil {
		t.Fatal(err)
	}

	seq := int64(1)
	minute := 12

	event := models.Event{
		MatchID: matchID,
		Type:    models.EventGoal,
		Score:   "1-0",
		Minute:  &minute,
		Seq:     &seq,
		EventID: fmt.Sprintf("t23-event-%d", matchID),
		Team:    "home",
		Player:  "Test Player",
	}

	if err := repo.SaveEvent(ctx, event); err != nil {
		t.Fatal(err)
	}

	// Replaying the same event must not create a duplicate.
	if err := repo.SaveEvent(ctx, event); err != nil {
		t.Fatal(err)
	}

	events, err := repo.ListTimelineEvents(ctx, matchID)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Fatalf("expected 1 event after replay, got %d", len(events))
	}

	newer := models.MatchView{
		ScoreView: models.ScoreView{
			MatchID: matchID,
			Score:   "1-0",
			Minute:  12,
			Status:  models.StatusLive,
		},
		LastSeq:   1,
		ScoreSeq:  1,
		StatusSeq: 1,
		Cards: models.MatchCards{
			Home: models.CardCounts{Yellow: 1},
		},
	}

	if err := repo.SaveSnapshot(ctx, newer); err != nil {
		t.Fatal(err)
	}

	older := newer
	older.Score = "0-0"
	older.Minute = 5
	older.ScoreSeq = 0
	older.StatusSeq = 0
	older.LastSeq = 0
	older.Cards.Home.Yellow = 0

	if err := repo.SaveSnapshot(ctx, older); err != nil {
		t.Fatal(err)
	}

	saved, err := repo.GetMatch(ctx, matchID)
	if err != nil {
		t.Fatal(err)
	}

	if saved.Score != "1-0" || saved.Minute != 12 {
		t.Fatalf("stale snapshot overwrote newer state: score=%s minute=%d",
			saved.Score, saved.Minute)
	}

	if saved.Cards.Home.Yellow != 1 {
		t.Fatalf("expected yellow cards to remain 1, got %d",
			saved.Cards.Home.Yellow)
	}

	// Close and reopen the connection pool to verify persisted data.
	pool.Close()

	pool, err = pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	repo = NewMatchRepository(pool)

	saved, err = repo.GetMatch(ctx, matchID)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Score != "1-0" {
		t.Fatalf("expected persisted score 1-0, got %s", saved.Score)
	}

	events, err = repo.ListTimelineEvents(ctx, matchID)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Fatalf("expected 1 persisted event, got %d", len(events))
	}

	t.Run("upcoming matches are ordered before pagination", func(t *testing.T) {
		from := time.Date(2099, 1, 1, 12, 0, 0, 0, time.UTC)
		_, err := pool.Exec(ctx, `
			INSERT INTO matches (match_id, home_team, away_team, start_time, status)
			VALUES
				(9101, 'Home', 'Away', $1::timestamptz + interval '2 hours', 'SCHEDULED'),
				(9103, 'Home', 'Away', $1, 'SCHEDULED'),
				(9102, 'Home', 'Away', $1, 'SCHEDULED'),
				(9104, 'Home', 'Away', $1::timestamptz - interval '1 second', 'SCHEDULED'),
				(9105, 'Home', 'Away', $1, 'LIVE')`, from)
		if err != nil {
			t.Fatal(err)
		}

		for offset, want := range []int64{9102, 9103, 9101} {
			matches, total, err := repo.ListUpcomingMatches(ctx, from, 1, offset)
			if err != nil {
				t.Fatal(err)
			}
			if total != 3 || len(matches) != 1 || matches[0].MatchID != want {
				t.Fatalf("offset %d: got matches %v and total %d, want match %d and total 3", offset, matches, total, want)
			}
		}
	})
}
