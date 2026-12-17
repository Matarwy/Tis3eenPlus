package models

import (
	"encoding/json"
	"testing"
)

func TestEventJSON(t *testing.T) {
	t.Run("goal", func(t *testing.T) {
		body := []byte(`{
			"event_id": "a1-1001-52",
			"match_id": 1001,
			"seq": 52,
			"type": "GOAL",
			"minute": 78,
			"team": "home",
			"player": "R. Silva",
			"score": "3-1"
		}`)

		var event Event
		if err := json.Unmarshal(body, &event); err != nil {
			t.Fatal(err)
		}
		if event.Seq == nil || *event.Seq != 52 {
			t.Fatal("expected seq 52")
		}
		if event.Type != EventGoal || event.MatchID != 1001 ||
			event.Score != "3-1" || event.Minute == nil || *event.Minute != 78 ||
			event.Team != "home" || event.Player != "R. Silva" ||
			event.EventID != "a1-1001-52" {
			t.Fatalf("unexpected goal event: %+v", event)
		}
	})

	t.Run("legacy", func(t *testing.T) {
		body := []byte(`{"match_id":1001,"score":"3-1","minute":86}`)

		var event Event
		if err := json.Unmarshal(body, &event); err != nil {
			t.Fatal(err)
		}
		if event.Seq != nil || event.Type != "" ||
			event.MatchID != 1001 || event.Score != "3-1" ||
			event.Minute == nil || *event.Minute != 86 {
			t.Fatalf("unexpected legacy event: %+v", event)
		}
	})

	t.Run("explicit zero sequence", func(t *testing.T) {
		body := []byte(`{"match_id":1001,"score":"3-1","minute":86,"seq":0}`)

		var event Event
		if err := json.Unmarshal(body, &event); err != nil {
			t.Fatal(err)
		}
		if event.Seq == nil || *event.Seq != 0 {
			t.Fatal("expected an explicit seq of zero")
		}
	})

	t.Run("missing minute", func(t *testing.T) {
		body := []byte(`{"match_id":1001,"score":"3-1"}`)

		var event Event
		if err := json.Unmarshal(body, &event); err != nil {
			t.Fatal(err)
		}

		if event.Minute != nil {
			t.Fatalf("expected missing minute to be nil, got %d", *event.Minute)
		}
	})
}
