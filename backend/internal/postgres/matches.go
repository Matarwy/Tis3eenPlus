package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
)

var (
	ErrMatchAlreadyExists = errors.New("match already exists")
	ErrMatchNotFound      = errors.New("match not found")
	ErrInvalidSequence    = errors.New("event sequence must be greater than last sequence")
)

type MatchRepository struct {
	pool *pgxpool.Pool
}

func NewMatchRepository(pool *pgxpool.Pool) *MatchRepository {
	return &MatchRepository{pool: pool}
}

// CreateMatch inserts a match and lets PostgreSQL apply its defaults.
func (r *MatchRepository) CreateMatch(
	ctx context.Context,
	req models.CreateMatchRequest,
	startTime time.Time,
) error {
	_, err := r.pool.Exec(
		ctx,
		`INSERT INTO matches (match_id, home_team, away_team, start_time)
		 VALUES ($1, $2, $3, $4)`,
		req.MatchID,
		req.HomeTeam,
		req.AwayTeam,
		startTime.UTC(),
	)

	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return ErrMatchAlreadyExists
		}
		return fmt.Errorf("create match: %w", err)
	}

	return nil
}

// GetMatch returns one match by its ID.
func (r *MatchRepository) GetMatch(
	ctx context.Context,
	matchID int64,
) (models.MatchView, error) {
	var match models.MatchView
	var startTime, updatedAt time.Time

	err := r.pool.QueryRow(
		ctx,
		`SELECT match_id, home_team, away_team, score, minute, status,
       start_time, yellow_home, yellow_away,
       red_home, red_away, updated_at, last_seq,
       score_seq, status_seq
 	FROM matches
 	WHERE match_id = $1`,
		matchID,
	).Scan(
		&match.MatchID,
		&match.HomeTeam,
		&match.AwayTeam,
		&match.Score,
		&match.Minute,
		&match.Status,
		&startTime,
		&match.Cards.Home.Yellow,
		&match.Cards.Away.Yellow,
		&match.Cards.Home.Red,
		&match.Cards.Away.Red,
		&updatedAt,
		&match.LastSeq,
		&match.ScoreSeq,
		&match.StatusSeq,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return models.MatchView{}, ErrMatchNotFound
	}
	if err != nil {
		return models.MatchView{}, fmt.Errorf("get match: %w", err)
	}

	match.StartTime = startTime.UTC().Format(time.RFC3339Nano)
	match.UpdatedAt = updatedAt.UTC().Format(time.RFC3339Nano)

	return match, nil
}

func (r *MatchRepository) CountMatches(ctx context.Context) (int64, error) {
	var count int64
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM matches`).Scan(&count); err != nil {
		return 0, fmt.Errorf("count matches: %w", err)
	}
	return count, nil
}

// ListMatches returns matches with pagination and an optional status filter.
func (r *MatchRepository) ListMatches(
	ctx context.Context,
	status models.MatchStatus,
	limit, offset int,
) ([]models.MatchView, int, error) {
	return r.listMatches(ctx, status, limit, offset, nil)
}

// ListUpcomingMatches returns scheduled matches starting at or after from.
func (r *MatchRepository) ListUpcomingMatches(
	ctx context.Context,
	from time.Time,
	limit, offset int,
) ([]models.MatchView, int, error) {
	return r.listMatches(ctx, models.StatusScheduled, limit, offset, &from)
}

func (r *MatchRepository) listMatches(
	ctx context.Context,
	status models.MatchStatus,
	limit, offset int,
	from *time.Time,
) ([]models.MatchView, int, error) {
	var total int

	err := r.pool.QueryRow(
		ctx,
		`SELECT COUNT(*) FROM matches
		 WHERE ($1 = '' OR status = $1)
		   AND ($2::timestamptz IS NULL OR start_time >= $2)`,
		string(status),
		from,
	).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("count matches: %w", err)
	}

	rows, err := r.pool.Query(
		ctx,
		`SELECT match_id, home_team, away_team, score, minute, status,
		        start_time, yellow_home, yellow_away,
		        red_home, red_away, updated_at
		 FROM matches
		 WHERE ($1 = '' OR status = $1)
		   AND ($2::timestamptz IS NULL OR start_time >= $2)
		 ORDER BY start_time ASC, match_id ASC
		 LIMIT $3 OFFSET $4`,
		string(status),
		from,
		limit,
		offset,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("list matches: %w", err)
	}
	defer rows.Close()

	matches := make([]models.MatchView, 0)

	for rows.Next() {
		var match models.MatchView
		var startTime, updatedAt time.Time

		err := rows.Scan(
			&match.MatchID,
			&match.HomeTeam,
			&match.AwayTeam,
			&match.Score,
			&match.Minute,
			&match.Status,
			&startTime,
			&match.Cards.Home.Yellow,
			&match.Cards.Away.Yellow,
			&match.Cards.Home.Red,
			&match.Cards.Away.Red,
			&updatedAt,
		)
		if err != nil {
			return nil, 0, fmt.Errorf("scan match: %w", err)
		}

		match.StartTime = startTime.UTC().Format(time.RFC3339Nano)
		match.UpdatedAt = updatedAt.UTC().Format(time.RFC3339Nano)

		matches = append(matches, match)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate matches: %w", err)
	}

	return matches, total, nil
}

// PrepareEvent verifies that the match exists and assigns an event sequence.
func (r *MatchRepository) PrepareEvent(
	ctx context.Context,
	matchID int64,
	requestedSeq *int64,
) (int64, error) {
	var seq int64

	if requestedSeq == nil {
		err := r.pool.QueryRow(ctx, `
			UPDATE matches
			SET last_seq = last_seq + 1
			WHERE match_id = $1
			RETURNING last_seq
		`, matchID).Scan(&seq)

		if errors.Is(err, pgx.ErrNoRows) {
			return 0, ErrMatchNotFound
		}
		if err != nil {
			return 0, fmt.Errorf("assign event sequence: %w", err)
		}

		return seq, nil
	}

	if *requestedSeq <= 0 {
		return 0, ErrInvalidSequence
	}

	err := r.pool.QueryRow(ctx, `
		UPDATE matches
		SET last_seq = $2
		WHERE match_id = $1 AND last_seq < $2
		RETURNING last_seq
	`, matchID, *requestedSeq).Scan(&seq)

	if errors.Is(err, pgx.ErrNoRows) {
		var exists bool

		checkErr := r.pool.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM matches WHERE match_id = $1
			)
		`, matchID).Scan(&exists)

		if checkErr != nil {
			return 0, fmt.Errorf("check match existence: %w", checkErr)
		}

		if !exists {
			return 0, ErrMatchNotFound
		}

		return 0, ErrInvalidSequence
	}

	if err != nil {
		return 0, fmt.Errorf("update event sequence: %w", err)
	}

	return seq, nil

}

// SaveEvent persists a timeline event.
// Duplicate event IDs are ignored.
func (r *MatchRepository) SaveEvent(
	ctx context.Context,
	event models.Event,
) error {
	if event.Type == models.EventScoreUpdate {
		return nil
	}

	if event.EventID == "" {
		return errors.New("event ID is required")
	}

	if event.Seq == nil || *event.Seq <= 0 {
		return errors.New("valid event sequence is required")
	}

	if event.Minute == nil {
		return errors.New("event minute is required")
	}

	_, err := r.pool.Exec(ctx, `
        INSERT INTO match_events (
            event_id, match_id, seq, type, minute,
            team, player, reason, score, ts
        )
        VALUES (
            $1, $2, $3, $4, $5,
            NULLIF($6, ''), NULLIF($7, ''),
            NULLIF($8, ''), $9,
            COALESCE(NULLIF($10, '')::timestamptz, CURRENT_TIMESTAMP)
        )
        ON CONFLICT (event_id) DO NOTHING
    `,
		event.EventID,
		event.MatchID,
		*event.Seq,
		string(event.Type),
		*event.Minute,
		event.Team,
		event.Player,
		event.Reason,
		event.Score,
		event.TS,
	)

	if err != nil {
		return fmt.Errorf("save timeline event: %w", err)
	}

	return nil
}

// ListTimelineEvents returns all timeline events for a match in sequence order.
func (r *MatchRepository) ListTimelineEvents(
	ctx context.Context,
	matchID int64,
) ([]models.TimelineEvent, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT event_id, seq, type, minute,
		       score, team, player, reason, ts
		FROM match_events
		WHERE match_id = $1
		ORDER BY seq ASC
	`, matchID)
	if err != nil {
		return nil, fmt.Errorf("list timeline events: %w", err)
	}
	defer rows.Close()

	events := make([]models.TimelineEvent, 0)

	for rows.Next() {
		var event models.TimelineEvent
		var eventType string
		var team, player, reason *string
		var timestamp time.Time

		err := rows.Scan(
			&event.EventID,
			&event.Seq,
			&eventType,
			&event.Minute,
			&event.Score,
			&team,
			&player,
			&reason,
			&timestamp,
		)
		if err != nil {
			return nil, fmt.Errorf("scan timeline event: %w", err)
		}

		event.Type = models.EventType(eventType)

		if team != nil {
			event.Team = *team
		}
		if player != nil {
			event.Player = *player
		}
		if reason != nil {
			event.Reason = *reason
		}

		event.TS = timestamp.UTC().Format(time.RFC3339Nano)

		events = append(events, event)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate timeline events: %w", err)
	}

	return events, nil
}

// SaveSnapshot persists the latest Redis state without applying stale updates.
func (r *MatchRepository) SaveSnapshot(
	ctx context.Context,
	match models.MatchView,
) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE matches
		SET
			score = CASE
				WHEN $2 > score_seq THEN $3
				ELSE score
			END,
			minute = CASE
				WHEN $2 > score_seq THEN $4
				ELSE minute
			END,
			score_seq = GREATEST(score_seq, $2),

			status = CASE
				WHEN $5 > status_seq THEN $6
				ELSE status
			END,
			status_seq = GREATEST(status_seq, $5),

			yellow_home = GREATEST(yellow_home, $7),
			yellow_away = GREATEST(yellow_away, $8),
			red_home = GREATEST(red_home, $9),
			red_away = GREATEST(red_away, $10),

			last_seq = GREATEST(last_seq, $11)
		WHERE match_id = $1
	`,
		match.MatchID,
		match.ScoreSeq,
		match.Score,
		match.Minute,
		match.StatusSeq,
		string(match.Status),
		match.Cards.Home.Yellow,
		match.Cards.Away.Yellow,
		match.Cards.Home.Red,
		match.Cards.Away.Red,
		match.LastSeq,
	)

	if err != nil {
		return fmt.Errorf("save match snapshot %d: %w", match.MatchID, err)
	}

	return nil
}
