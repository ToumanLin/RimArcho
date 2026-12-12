//go:build windows || cgo

package gui

import (
	"errors"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/perftrace"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// The details' Workshop vote (16 §4.1, 11 §2.4): the thumbs on the Workshop row read the
// player's vote and cast one through the Steam worker.

// WorkshopVoteState is what the vote buttons show.
type WorkshopVoteState struct {
	Vote string `json:"vote"` // up, down, none; "" when Steam could not say
	// State: ok; steam (the Steam API did not start: Steam closed, or an account that does not
	// own RimWorld), no-dll, not-valve (a Steam emulator's library, never loaded), signed-out,
	// offline (these five quiet reads for voteQuiet); unsure
	// (the call did not finish: the vote may have gone through); failed (Steam answered with
	// an error).
	State string `json:"state"`
	Text  string `json:"text,omitempty"` // the reason, in the interface language
}

// voteQuiet is how long reads stay away from Steam after it was out of reach in a way that
// lasts: moving through the details would otherwise start a worker for every Mod.
const voteQuiet = 30 * time.Second

// WorkshopVote reads the player's vote on Workshop item ws (digits). After Steam was out of
// reach, reads answer the same for voteQuiet without starting the worker; a cast always tries.
func (s *API) WorkshopVote(ws string) (*WorkshopVoteState, error) {
	defer perftrace.Span("WorkshopVote")()
	s.voteMu.Lock()
	if s.voteDown != nil && time.Since(s.voteDownAt) < voteQuiet {
		st := *s.voteDown
		s.voteMu.Unlock()
		return &st, nil
	}
	s.voteMu.Unlock()
	return s.vote(ws, "")
}

// CastWorkshopVote votes ws up (dir "up") or down ("down") and returns the vote Steam took.
func (s *API) CastWorkshopVote(ws, dir string) (*WorkshopVoteState, error) {
	if dir != steamworks.Up && dir != steamworks.Down {
		return nil, errors.New("the vote is up or down")
	}
	return s.vote(ws, dir)
}

func (s *API) vote(ws, dir string) (*WorkshopVoteState, error) {
	if !view.IsNumber(ws) {
		return nil, errors.New(view.T("no Workshop ID: not a Workshop mod"))
	}
	s.mu.Lock()
	a, err := s.a.ReadSession()
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	defer a.Close()
	v, err := a.WorkshopVote("ws:"+ws, dir)
	st := voteState(v, err)
	if st == nil {
		return nil, err
	}
	s.voteMu.Lock()
	if quiets[st.State] {
		s.voteDown, s.voteDownAt = st, time.Now()
	} else {
		s.voteDown = nil
	}
	s.voteMu.Unlock()
	return st, nil
}

// quiets are the states that keep reads away for voteQuiet.
var quiets = map[string]bool{"steam": true, "no-dll": true, "not-valve": true, "signed-out": true, "offline": true}

// voteState turns the App's answer into the buttons' state; nil for an error that is not
// Steam's (the caller returns it).
func voteState(v *app.WorkshopVote, err error) *WorkshopVoteState {
	var u *app.SteamUnavailable
	var r *app.VoteRefused
	switch {
	case err == nil:
		return &WorkshopVoteState{Vote: v.Vote, State: "ok"}
	case errors.As(err, &u):
		switch u.Kind() {
		case "signed-out":
			return &WorkshopVoteState{State: "signed-out", Text: view.T("sign in to Steam to vote")}
		case "offline":
			return &WorkshopVoteState{State: "offline", Text: view.T("Steam is offline: go online to vote")}
		case "no-dll":
			return &WorkshopVoteState{State: "no-dll", Text: view.Tf("the game folder has no %s: check the game's files in Steam", steamworks.LibName)}
		case "not-valve":
			return &WorkshopVoteState{State: "not-valve", Text: view.Tf("the game's %s is not Valve's: votes need Steam's own", steamworks.LibName)}
		case "unfinished":
			return &WorkshopVoteState{State: "unsure", Text: view.T("Steam did not answer in time; the vote may have gone through: look again in a moment")}
		}
		return &WorkshopVoteState{State: "steam", Text: view.T("start Steam to vote (with an account that owns RimWorld)")}
	case errors.As(err, &r):
		return &WorkshopVoteState{State: "failed", Text: voteFailText(r.Result)}
	}
	return nil
}

// voteFailText is steamworks.VoteResultText in the interface language.
func voteFailText(result string) string {
	text := steamworks.VoteResultText(result)
	if n, ok := strings.CutPrefix(text, "Steam answered "); ok {
		return view.Tf("Steam answered %s", n)
	}
	return view.T(text)
}
