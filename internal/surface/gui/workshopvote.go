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
		// in the language of now: the window may have switched since (VM V3 2026-12-14)
		st.Text = voteText(st.State)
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
		return nil, errors.New(view.T("No Workshop ID: not a Workshop mod"))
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
		state := "steam"
		switch k := u.Kind(); k {
		case "signed-out", "offline", "no-dll", "not-valve":
			state = k
		case "unfinished":
			state = "unsure"
		}
		return &WorkshopVoteState{State: state, Text: voteText(state)}
	case errors.As(err, &r):
		return &WorkshopVoteState{State: "failed", Text: voteFailText(r.Result)}
	}
	return nil
}

// voteText is why Steam is out of reach for a vote (a WorkshopVoteState.State other than ok
// and failed), in the interface language.
func voteText(state string) string {
	switch state {
	case "signed-out":
		return view.T("Sign in to Steam to vote")
	case "offline":
		return view.T("Steam is offline. Go online to vote")
	case "no-dll":
		return view.Tf("The game folder has no %s. Verify the game's files in Steam", steamworks.LibName)
	case "not-valve":
		return view.Tf("The game's %s is not Valve's. Votes need Steam's own", steamworks.LibName)
	case "unsure":
		return view.T("Steam did not answer in time. The vote may have gone through: check again shortly")
	}
	return view.T("Start Steam to vote (with an account that owns RimWorld)")
}

// voteFailText is steamworks.VoteResultText in the interface language.
func voteFailText(result string) string {
	text := steamworks.VoteResultText(result)
	if n, ok := strings.CutPrefix(text, "Steam answered "); ok {
		return view.Tf("Steam answered %s", n)
	}
	return view.T(text)
}

// WorkshopFavorites reads a complete snapshot only when the player opens it.
func (s *API) WorkshopFavorites() ([]steamworks.Favorite, error) {
	s.mu.Lock()
	a, err := s.a.ReadSession()
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	defer a.Close()
	return a.WorkshopFavorites()
}

// SetWorkshopFavorite is an explicit Steam account action, not a download.
func (s *API) SetWorkshopFavorite(ws string, add bool) (string, error) {
	if !view.IsNumber(ws) {
		return "", errors.New(view.T("No Workshop ID: not a Workshop mod"))
	}
	s.mu.Lock()
	a, err := s.a.ReadSession()
	s.mu.Unlock()
	if err != nil {
		return "", err
	}
	defer a.Close()
	return a.WorkshopFavorite("ws:"+ws, add)
}
