package processor

import (
	"context"
	"fmt"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
	goredis "github.com/redis/go-redis/v9"
)

type RedisProcessor struct {
	client *goredis.Client
}

func NewRedisProcessor(client *goredis.Client) *RedisProcessor {
	return &RedisProcessor{client: client}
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

	_, err = updateMatchState(
		ctx, p.client, event.MatchID, *event.Seq, event.Score, *event.Minute,
		status, "1", eventID, payload, cardFields...,
	)
	return err
}
