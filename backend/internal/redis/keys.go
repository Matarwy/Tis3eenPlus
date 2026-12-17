package redis

import "strconv"

func MatchKey(matchID int64) string {
	return "match:" + strconv.FormatInt(matchID, 10)
}

func MatchEventsKey(matchID int64) string {
	return MatchKey(matchID) + ":events"
}

func MatchSeenKey(matchID int64) string {
	return MatchKey(matchID) + ":seen"
}

func MatchesIDsKey() string {
	return "matches:ids"
}

func MatchesLiveKey() string {
	return "matches:live"
}
