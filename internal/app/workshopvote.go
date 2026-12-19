package app

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
)

// Voting on a Workshop item with the player's Steam account (11 §2.4). The call runs in the
// same bounded `archo steam-worker` as subscribing (workshopsub.go); it is a public action
// in the player's name, so only the player casts it: the window and `archo workshop vote`,
// never MCP or Archo (13 §1.2).

// WorkshopVote is one Workshop item's vote as Steam answered it.
type WorkshopVote struct {
	ID         string `json:"id,omitempty"` // the instance, when one is installed
	Name       string `json:"name,omitempty"`
	WorkshopID string `json:"workshopId"`
	Vote       string `json:"vote"` // up, down, none
}

// ErrVoteRefused: Steam answered the vote call with a failure (WorkshopVoteError).
var ErrVoteRefused = errors.New("Steam did not take the vote")

// VoteRefused is ErrVoteRefused with Steam's result (ok, failed:<EResult>, timeout).
type VoteRefused struct {
	Result string
}

func (e *VoteRefused) Error() string {
	return "Steam did not take the vote: " + steamworks.VoteResultText(e.Result)
}
func (e *VoteRefused) Unwrap() error { return ErrVoteRefused }

// Kind says why Steam was out of reach, for the vote buttons (11 §2.4): no-dll (the game
// folder has no steamworks.LibName), not-valve (its steam_api64.dll is not Valve's: a Steam
// emulator, never loaded), not-running (the Steam API did not start: Steam closed, or
// an account that does not own RimWorld; Steam does not say which), signed-out, offline,
// unfinished (the worker gave no answer: the call may have gone through).
func (e *SteamUnavailable) Kind() string {
	switch {
	case e.Why == steamworks.NotSignedIn:
		return "signed-out"
	case e.Why == steamworks.Offline:
		return "offline"
	case strings.HasPrefix(e.Why, "the Steam call did not finish"):
		return "unfinished"
	case strings.Contains(e.Why, "no "+steamworks.LibName):
		return "no-dll"
	case strings.Contains(e.Why, steamworks.NotValve):
		return "not-valve"
	}
	return "not-running"
}

// WorkshopVote reads (dir "") or casts (dir "up" or "down") the player's vote on the Workshop
// item of ref: a Mod reference whose copies share one Workshop ID, or ws:<id> for an item
// that is not installed. Steam out of reach is *SteamUnavailable (SteamUnavailable.Kind says
// why); a refused call is *VoteRefused. A cast writes an operation-log row (13 §1.3).
func (a *App) WorkshopVote(ref, dir string) (vote *WorkshopVote, err error) {
	action := map[string]string{"": steamworks.VoteGet, steamworks.Up: steamworks.VoteUp, steamworks.Down: steamworks.VoteDown}[dir]
	if action == "" {
		return nil, fmt.Errorf("unknown vote %q: want up or down", dir)
	}
	v, err := a.communityItem(ref)
	if err != nil {
		return nil, err
	}
	if dir != "" {
		defer func() { a.logCommunity(v, oplog.Vote, dir, err) }()
	}
	rep, err := a.communityCall(v, action)
	if err != nil {
		return nil, err
	}
	for _, x := range rep.Votes {
		if strconv.FormatUint(x.ID, 10) != v.WorkshopID {
			continue
		}
		if x.Result != "ok" {
			return nil, &VoteRefused{Result: x.Result}
		}
		v.Vote = x.Vote
		return v, nil
	}
	return nil, &VoteRefused{Result: "timeout"}
}

// communityItem finds the Workshop item a reference names.
func (a *App) communityItem(ref string) (*WorkshopVote, error) {
	ref = strings.TrimSpace(ref)
	bare := strings.TrimPrefix(strings.ToLower(ref), "ws:")
	ix, err := a.Index()
	if err != nil {
		return nil, err
	}
	ms, rerr := ix.Resolve(ref)
	if rerr != nil {
		if strings.HasPrefix(strings.ToLower(ref), "ws:") && isDigits(bare) {
			return &WorkshopVote{WorkshopID: bare}, nil
		}
		return nil, rerr
	}
	v := &WorkshopVote{}
	for _, m := range ms {
		ws := m.WorkshopID()
		if !isDigits(ws) {
			continue
		}
		if v.WorkshopID != "" && v.WorkshopID != ws {
			return nil, &Ambiguous{Ref: ref, Mods: ms}
		}
		if v.WorkshopID == "" {
			v.ID, v.Name, v.WorkshopID = m.ID, m.DisplayName(), ws
		}
	}
	if v.WorkshopID == "" {
		return nil, fmt.Errorf("%s is not a Workshop item", ix.Ref(ms[0].ID))
	}
	return v, nil
}

func (a *App) communityCall(v *WorkshopVote, action string) (*steamworks.Report, error) {
	id, err := strconv.ParseUint(v.WorkshopID, 10, 64)
	if err != nil || id == 0 || strconv.FormatUint(id, 10) != v.WorkshopID {
		return nil, fmt.Errorf("invalid Workshop ID %q", v.WorkshopID)
	}
	rep, err := a.runSteam(action, []string{v.WorkshopID})
	if err != nil {
		return nil, a.unavailable(err, []WorkshopItem{{WorkshopID: v.WorkshopID}})
	}
	return rep, nil
}

// WorkshopFavorite changes only the signed-in player's Steam favorites, never subscriptions.
func (a *App) WorkshopFavorite(ref string, add bool) (ws string, err error) {
	v, err := a.communityItem(ref)
	if err != nil {
		return "", err
	}
	action := steamworks.FavoriteRemove
	if add {
		action = steamworks.FavoriteAdd
	}
	defer func() { a.logCommunity(v, oplog.Favorite, action, err) }()
	rep, err := a.communityCall(v, action)
	if err != nil {
		return "", err
	}
	if len(rep.Items) != 1 || strconv.FormatUint(rep.Items[0].ID, 10) != v.WorkshopID || rep.Items[0].Result == "" || rep.Items[0].Result == "timeout" {
		return "", errors.New("Steam did not confirm the change: check your Workshop favorites")
	}
	if r := rep.Items[0].Result; r != "ok" {
		return "", fmt.Errorf("Steam did not confirm the favorites change (%s)", r)
	}
	return v.WorkshopID, nil
}

// WorkshopFavorites reads live Steam data without saving an account-specific cache.
func (a *App) WorkshopFavorites() ([]steamworks.Favorite, error) {
	dir, err := a.SteamRuntime()
	if err != nil {
		return nil, &SteamUnavailable{Why: err.Error()}
	}
	args := []string{steamworks.Favorites}
	var out string
	if a.SteamWorker != nil {
		out, err = a.SteamWorker(dir, args)
	} else {
		out, err = steamWorkerProcessContext(context.Background(), dir, args)
	}
	items, parseErr := steamworks.ParseFavorites(out)
	if parseErr != nil {
		return nil, parseErr
	}
	if err != nil {
		return nil, err
	}
	return items, nil
}
