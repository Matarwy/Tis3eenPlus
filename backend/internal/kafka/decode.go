package kafka

import (
	"encoding/json"
	"fmt"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
)

func decodeEvent(payload []byte) (models.Event, error) {
	var event *models.Event
	if err := json.Unmarshal(payload, &event); err != nil {
		return models.Event{}, fmt.Errorf("decode Kafka event: %w", err)
	}
	if event == nil {
		return models.Event{}, fmt.Errorf("decode Kafka event: expected a JSON object")
	}

	return *event, nil
}
