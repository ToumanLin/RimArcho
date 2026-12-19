package steamworks

import (
	"fmt"
	"strconv"
	"strings"
)

// Votes on Workshop items with the player's Steam account (11 §2.4): `steam-worker vote
// <ids>` reads the current vote (ISteamUGC::GetUserItemVote), `vote-up` and `vote-down`
// cast one (SetUserItemVote). Steam has no call that withdraws a vote. The worker writes
//
//	VOTE <id> <result> up|down|none   result: ok, failed:<EResult>, timeout
//
// and, when Steam runs without a connected user, the single line `ERROR <NotSignedIn>` or
// `ERROR <Offline>`.

// Community actions. Favorites use ITEM receipts, not VOTE.
const (
	FavoriteAdd    = "favorite-add"
	FavoriteRemove = "favorite-remove"
	VoteGet        = "vote"
	VoteUp         = "vote-up"
	VoteDown       = "vote-down"
)

// Votes.
const (
	Up   = "up"
	Down = "down"
	None = "none"
)

// NotSignedIn is the worker's ERROR when Steam runs but no user is signed in; Offline when a
// user is signed in but Steam is not connected (offline mode, or the connection dropped).
const (
	NotSignedIn = "Steam is not signed in"
	Offline     = "Steam is offline"
)

// IsVote reports whether action is one of the vote actions.
func IsVote(action string) bool {
	return action == VoteGet || action == VoteUp || action == VoteDown
}

// ItemVote is one item's vote answer.
type ItemVote struct {
	ID     uint64
	Result string // ok, failed:<EResult>, timeout
	Vote   string // up, down, none
}

func VoteLine(v ItemVote) string { return fmt.Sprintf("VOTE %d %s %s", v.ID, v.Result, v.Vote) }

// parseVote reads a VOTE line's fields.
func parseVote(f []string) (ItemVote, bool) {
	if len(f) != 4 || f[0] != "VOTE" {
		return ItemVote{}, false
	}
	id, err := strconv.ParseUint(f[1], 10, 64)
	if err != nil || id == 0 {
		return ItemVote{}, false
	}
	switch f[3] {
	case Up, Down, None:
	default:
		return ItemVote{}, false
	}
	return ItemVote{ID: id, Result: f[2], Vote: f[3]}, true
}

// voteOf reads GetUserItemVoteResult_t's flags; skipped (a vote queue's "skip") is no vote.
func voteOf(up, down bool) string {
	switch {
	case up:
		return Up
	case down:
		return Down
	}
	return None
}

// VoteResultText says a failed vote call in words (the EResult numbers Steam gives votes).
func VoteResultText(result string) string {
	switch {
	case result == "ok":
		return "ok"
	case result == "timeout":
		return "Steam did not answer in time"
	case strings.HasPrefix(result, "failed:"):
		switch strings.TrimPrefix(result, "failed:") {
		case "2":
			return "Steam refused the vote"
		case "3":
			return "the Steam client is offline"
		case "8", "9":
			return "Steam does not know this Workshop item"
		case "15", "21":
			return "This Steam account may not vote on it (it must own RimWorld)"
		case "84", "25":
			return "Steam is limiting votes. Try again later"
		case "io":
			return "The Steam call failed"
		}
		return "Steam answered " + strings.TrimPrefix(result, "failed:")
	}
	return result
}

func isFavorite(action string) bool {
	return action == FavoriteAdd || action == FavoriteRemove
}
