package steamworks

import "testing"

// 11 §2.4 "Results": a refused vote is worded by its EResult: 2 refused, 3 offline, 8 and 9
// unknown item, 15 and 21 the account may not vote (it must own RimWorld), 25 and 84 rate
// limited.
func TestRule11VoteResultWords(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"failed:2":  "Steam refused the vote",
		"failed:3":  "the Steam client is offline",
		"failed:8":  "Steam does not know this Workshop item",
		"failed:9":  "Steam does not know this Workshop item",
		"failed:15": "this Steam account may not vote on it (it must own RimWorld)",
		"failed:21": "this Steam account may not vote on it (it must own RimWorld)",
		"failed:25": "Steam is limiting votes; try again later",
		"failed:84": "Steam is limiting votes; try again later",
	} {
		if got := VoteResultText(in); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}
