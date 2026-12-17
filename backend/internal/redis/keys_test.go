package redis

import "testing"

func TestMatchKey(t *testing.T) {
	got := MatchKey(15)
	want := "match:15"

	if got != want {
		t.Errorf("MatchKey() = %q, want %q", got, want)
	}
}

func TestMatchEventsKey(t *testing.T) {
	got := MatchEventsKey(15)
	want := "match:15:events"

	if got != want {
		t.Errorf("MatchEventsKey() = %q, want %q", got, want)
	}
}

func TestMatchSeenKey(t *testing.T) {
	got := MatchSeenKey(15)
	want := "match:15:seen"

	if got != want {
		t.Errorf("MatchSeenKey() = %q, want %q", got, want)
	}
}

func TestMatchesIDsKey(t *testing.T) {
	got := MatchesIDsKey()
	want := "matches:ids"

	if got != want {
		t.Errorf("MatchesIDsKey() = %q, want %q", got, want)
	}
}

func TestMatchesLiveKey(t *testing.T) {
	got := MatchesLiveKey()
	want := "matches:live"

	if got != want {
		t.Errorf("MatchesLiveKey() = %q, want %q", got, want)
	}
}
