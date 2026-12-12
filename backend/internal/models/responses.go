package models

type CreateMatchResponse struct {
	Status  string `json:"status"`
	MatchID int64  `json:"match_id"`
}

type ListMatchesResponse struct {
	Total   int         `json:"total"`
	Limit   int         `json:"limit"`
	Offset  int         `json:"offset"`
	Matches []MatchView `json:"matches"`
}

type AcceptEventResponse struct {
	Status string `json:"status"`
}

type AcceptBatchResponse struct {
	Status   string            `json:"status"`
	Accepted int               `json:"accepted"`
	Rejected int               `json:"rejected"`
	Errors   []BatchEventError `json:"errors"`
}

type BatchEventError struct {
	Index int    `json:"index"`
	Code  string `json:"code"`
}

type ErrorResponse struct {
	Status  string `json:"status"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type MatchTimelineResponse struct {
	MatchID int64           `json:"match_id"`
	Events  []TimelineEvent `json:"events"`
}

type TimelineEvent struct {
	EventID string    `json:"event_id"`
	Seq     int64     `json:"seq"`
	Type    EventType `json:"type"`
	Minute  int       `json:"minute"`
	Score   string    `json:"score"`
	Team    string    `json:"team,omitempty"`
	Player  string    `json:"player,omitempty"`
	Reason  string    `json:"reason,omitempty"`
	TS      string    `json:"ts"`
}

type HealthResponse struct {
	Status string `json:"status"`
	Time   string `json:"time"`
}

type StatsResponse struct {
	EventsReceived  int64   `json:"events_received"`
	EventsApplied   int64   `json:"events_applied"`
	EventsDuplicate int64   `json:"events_duplicate"`
	EventsStale     int64   `json:"events_stale"`
	EventsRejected  int64   `json:"events_rejected"`
	EventsPerSec    float64 `json:"events_per_sec"`
	Requests        int64   `json:"requests"`
	Matches         int64   `json:"matches"`
	UptimeSec       float64 `json:"uptime_sec"`
}
