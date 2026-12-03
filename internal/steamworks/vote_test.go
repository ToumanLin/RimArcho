package steamworks

import (
	"strings"
	"testing"
)

// 11 §2.3: the worker's VOTE lines round-trip; malformed ones and DLL chatter are skipped.
func TestParseVotes(t *testing.T) {
	out := strings.Join([]string{
		"[S_API] SteamAPI_Init(): Loaded local 'steamclient64.dll'",
		VoteLine(ItemVote{ID: 7100, Result: "ok", Vote: Up}),
		VoteLine(ItemVote{ID: 7200, Result: "failed:15", Vote: None}),
		"VOTE 7300 ok sideways",
		"VOTE 0 ok up",
		DoneLine(VoteGet, 2),
	}, "\n")
	r := Parse(out)
	if !r.Done || len(r.Votes) != 2 || r.Votes[0] != (ItemVote{ID: 7100, Result: "ok", Vote: Up}) || r.Votes[1].Result != "failed:15" {
		t.Fatalf("%+v", r)
	}
	if voteOf(true, false) != Up || voteOf(false, true) != Down || voteOf(false, false) != None {
		t.Fatal("voteOf")
	}
	for in, want := range map[string]string{"ok": "ok", "timeout": "Steam did not answer in time", "failed:3": "the Steam client is offline", "failed:15": "this Steam account may not vote on it (it must own RimWorld)", "failed:99": "Steam answered 99"} {
		if got := VoteResultText(in); got != want {
			t.Errorf("%s: %q", in, got)
		}
	}
	if !IsVote(VoteUp) || IsVote(Subscribe) {
		t.Fatal("IsVote")
	}
}
