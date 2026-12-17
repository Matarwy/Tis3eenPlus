package processor

import (
	"encoding/json"
	"fmt"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
)

func timelinePayload(event models.Event, seq int64) (string, error) {
	if event.Type == "" || event.Type == models.EventScoreUpdate {
		return "", nil
	}

	if event.Minute == nil {
		return "", fmt.Errorf("timeline event %q is missing minute", event.EventID)
	}

	payload, err := json.Marshal(struct {
		Seq int64 `json:"seq"`
		models.TimelineEvent
	}{
		Seq: seq,
		TimelineEvent: models.TimelineEvent{
			EventID: event.EventID,
			Type:    event.Type,
			Minute:  *event.Minute,
			Score:   event.Score,
			Team:    event.Team,
			Player:  event.Player,
			Reason:  event.Reason,
			TS:      event.TS,
		},
	})

	if err != nil {
		return "", fmt.Errorf("encode timeline event %q: %w", event.EventID, err)
	}

	return string(payload), nil
}
