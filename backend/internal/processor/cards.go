package processor

import (
	"fmt"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
)

func cardCounterFields(event models.Event) ([]string, error) {
	if event.Type != models.EventYellowCard && event.Type != models.EventRedCard {
		return nil, nil
	}

	var yellow, red string
	switch event.Team {
	case "home":
		yellow, red = "yh", "rh"
	case "away":
		yellow, red = "ya", "ra"
	default:
		return nil, fmt.Errorf("invalid team %q for card event", event.Team)
	}

	if event.Type == models.EventYellowCard {
		return []string{yellow}, nil
	}
	if event.Reason == "SECOND_YELLOW" {
		return []string{yellow, red}, nil
	}
	return []string{red}, nil
}
