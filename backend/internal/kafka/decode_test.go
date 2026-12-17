package kafka

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
)

func TestDecodeEvent(t *testing.T) {
	t.Run("GOAL", func(t *testing.T) {
		payload := []byte(`{
			"event_id": "a1-1001-52",
			"match_id": 1001,
			"seq": 52,
			"type": "GOAL",
			"minute": 78,
			"team": "home",
			"player": "R. Silva",
			"score": "3-1"
		}`)

		event, err := decodeEvent(payload)
		if err != nil {
			t.Fatal(err)
		}
		if event.Seq == nil || *event.Seq != 52 {
			t.Fatalf("expected seq 52, got %v", event.Seq)
		}
		if event.Type != models.EventGoal || event.MatchID != 1001 ||
			event.Minute == nil || *event.Minute != 78 || event.Score != "3-1" ||
			event.EventID != "a1-1001-52" ||
			event.Team != "home" || event.Player != "R. Silva" {
			t.Fatalf("unexpected GOAL event: %+v", event)
		}
	})

	t.Run("legacy", func(t *testing.T) {
		payload := []byte(`{"match_id":1001,"score":"3-1","minute":86}`)

		event, err := decodeEvent(payload)
		if err != nil {
			t.Fatal(err)
		}
		if event.Seq != nil || event.Type != "" ||
			event.MatchID != 1001 || event.Score != "3-1" || event.Minute == nil || *event.Minute != 86 {
			t.Fatalf("unexpected legacy event: %+v", event)
		}
	})

	t.Run("invalid JSON", func(t *testing.T) {
		_, err := decodeEvent([]byte(`{"match_id":`))

		var syntaxErr *json.SyntaxError
		if !errors.As(err, &syntaxErr) {
			t.Fatalf("expected a JSON syntax error, got %v", err)
		}
	})

	t.Run("null", func(t *testing.T) {
		_, err := decodeEvent([]byte(`null`))
		if err == nil {
			t.Fatal("expected null to be rejected")
		}
	})
}
