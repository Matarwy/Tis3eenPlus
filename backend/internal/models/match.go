package models

type MatchStatus string

const (
	StatusScheduled MatchStatus = "SCHEDULED"
	StatusLive      MatchStatus = "LIVE"
	StatusHalfTime  MatchStatus = "HALF_TIME"
	StatusFinished  MatchStatus = "FINISHED"
)

type CreateMatchRequest struct {
	MatchID   int64  `json:"match_id"`
	HomeTeam  string `json:"home_team"`
	AwayTeam  string `json:"away_team"`
	StartTime string `json:"start_time"`
}

type ScoreView struct {
	MatchID  int64       `json:"match_id"`
	HomeTeam string      `json:"home_team"`
	AwayTeam string      `json:"away_team"`
	Score    string      `json:"score"`
	Minute   int         `json:"minute"`
	Status   MatchStatus `json:"status"`
}

type CardCounts struct {
	Yellow int `json:"yellow"`
	Red    int `json:"red"`
}

type MatchCards struct {
	Home CardCounts `json:"home"`
	Away CardCounts `json:"away"`
}

type MatchView struct {
	ScoreView
	StartTime string     `json:"start_time"`
	Cards     MatchCards `json:"cards"`
	UpdatedAt string     `json:"updated_at"`
	LastSeq   int64      `json:"-"`
	ScoreSeq  int64      `json:"-"`
	StatusSeq int64      `json:"-"`
}
