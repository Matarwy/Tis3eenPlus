package models

type EventType string

const (
	EventKickoff     EventType = "KICKOFF"
	EventGoal        EventType = "GOAL"
	EventYellowCard  EventType = "YELLOW_CARD"
	EventRedCard     EventType = "RED_CARD"
	EventHalfTime    EventType = "HALF_TIME"
	EventSecondHalf  EventType = "SECOND_HALF"
	EventFullTime    EventType = "FULL_TIME"
	EventScoreUpdate EventType = "SCORE_UPDATE"
)

type Event struct {
	MatchID int64     `json:"match_id"`
	Type    EventType `json:"type,omitempty"`
	Score   string    `json:"score"`
	Minute  *int      `json:"minute"`
	Seq     *int64    `json:"seq,omitempty"`
	EventID string    `json:"event_id,omitempty"`
	Team    string    `json:"team,omitempty"`
	Player  string    `json:"player,omitempty"`
	Reason  string    `json:"reason,omitempty"`
	TS      string    `json:"ts,omitempty"`
}
