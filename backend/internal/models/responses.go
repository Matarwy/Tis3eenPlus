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
