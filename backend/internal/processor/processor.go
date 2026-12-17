package processor

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
	matchredis "github.com/Matarwy/Tis3eenPlus/backend/internal/redis"
	goredis "github.com/redis/go-redis/v9"
)

type matchReader interface {
	GetMatch(ctx context.Context, matchID int64) (models.MatchView, error)
}
type eventSaver interface {
	SaveEvent(ctx context.Context, event models.Event) error
}

type RedisProcessor struct {
	client    *goredis.Client
	matches   matchReader
	coalescer *SnapshotCoalescer
	events    eventSaver
}

func NewRedisProcessor(client *goredis.Client, matches matchReader) *RedisProcessor {
	p := &RedisProcessor{
		client:  client,
		matches: matches,
	}

	if saver, ok := matches.(eventSaver); ok {
		p.events = saver
	}

	return p
}
func (p *RedisProcessor) SetSnapshotCoalescer(
	coalescer *SnapshotCoalescer,
) {
	p.coalescer = coalescer
}

func (p *RedisProcessor) ProcessEvent(ctx context.Context, event models.Event) error {
	if event.Seq == nil {
		return fmt.Errorf("event for match %d is missing seq", event.MatchID)
	}
	if event.Minute == nil {
		return fmt.Errorf("event for match %d is missing minute", event.MatchID)
	}

	if event.Type == "" {
		event.Type = models.EventScoreUpdate
	}

	var status models.MatchStatus
	switch event.Type {
	case models.EventKickoff, models.EventSecondHalf:
		status = models.StatusLive
	case models.EventHalfTime:
		status = models.StatusHalfTime
	case models.EventFullTime:
		status = models.StatusFinished
	case models.EventScoreUpdate, models.EventGoal,
		models.EventYellowCard, models.EventRedCard:
		// These events leave the match status unchanged.
	default:
		return fmt.Errorf("unsupported event type %q for match %d", event.Type, event.MatchID)
	}

	cardFields, err := cardCounterFields(event)
	if err != nil {
		return err
	}

	payload, err := timelinePayload(event, *event.Seq)
	if err != nil {
		return err
	}

	eventID := event.EventID
	if payload == "" {
		eventID = ""
	}

	apply := func() (processingOutcome, error) {
		return applyMatchState(
			ctx, p.client, event.MatchID, *event.Seq, event.Score, *event.Minute,
			status, "1", eventID, payload, cardFields...,
		)
	}

	outcome, err := apply()

	if errors.Is(err, errMatchStateMissing) && p.matches != nil {
		match, loadErr := p.matches.GetMatch(ctx, event.MatchID)
		if loadErr != nil {
			return fmt.Errorf("load match %d for Redis initialization: %w", event.MatchID, loadErr)
		}

		if _, initErr := matchredis.InitializeMatchIfMissing(ctx, p.client, match); initErr != nil {
			return initErr
		}

		outcome, err = apply()
	}

	if err != nil {
		return err
	}

	var counter string
	switch outcome {
	case outcomeApplied:
		counter = "events_applied"
	case outcomeStale:
		counter = "events_stale"
	case outcomeDuplicate:
		counter = "events_duplicate"
	}

	if counter != "" {
		if err := matchredis.RecordProcessing(ctx, p.client, counter); err != nil {
			log.Printf("record processing stats for match %d: %v", event.MatchID, err)
		}
	}

	if p.events != nil {
		if err := p.events.SaveEvent(ctx, event); err != nil {
			return err
		}
	}

	if p.coalescer != nil {
		snapshot, err := matchredis.GetMatchSnapshot(ctx, p.client, event.MatchID)
		if err != nil {
			return err
		}

		p.coalescer.Put(snapshot)
	}

	return nil
}
