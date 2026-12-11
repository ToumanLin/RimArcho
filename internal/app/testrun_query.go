package app

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/ToumanLin/RimArcho/internal/logs"
)

// Game-state queries (20 §2) read a resident session's game for agents, so they need no probe
// of their own for common facts. They only read: state, mods and defs go to the test hook's
// read-only commands; errors attributes the session's log as a test run does.

// ResidentQueries are the queries, in the order help lists them.
var ResidentQueries = []string{"state", "mods", "defs", "errors"}

// residentReadCommands are the hook commands a query may send; none changes the game.
var residentReadCommands = map[string]bool{"state": true, "mods": true, "defs": true}

// ResidentAnswer is a query's answer: the session it read and the game's own JSON, or the
// errors per Mod.
type ResidentAnswer struct {
	Env    string          `json:"env"`
	Plan   string          `json:"plan"`
	What   string          `json:"what"`
	Game   json.RawMessage `json:"game,omitempty"`
	Errors *ResidentErrors `json:"errors,omitempty"`
}

// ResidentErrors: the session log's error clusters grouped by the Mod they are attributed to.
type ResidentErrors struct {
	Total int                `json:"clusters_total"`
	ByMod []ResidentModError `json:"by_mod"`
}

type ResidentModError struct {
	Mod      string `json:"mod"` // "" when no Mod is named
	Clusters int    `json:"clusters"`
	Count    int    `json:"count"`
	First    string `json:"first"`
}

// ResidentQuery answers what about the Game Config's live session.
func (a *App) ResidentQuery(ctx context.Context, envName, what string) (*ResidentAnswer, error) {
	if !slices.Contains(ResidentQueries, what) {
		return nil, fmt.Errorf("test query: unknown query %q (one of %v)", what, ResidentQueries)
	}
	prevEnv := a.EnvName
	if envName != "" {
		a.EnvName = envName
		defer func() { a.EnvName = prevEnv }()
	}
	e, err := a.Env()
	if err != nil {
		return nil, err
	}
	s, err := readResident(a.residentBase(e.ID))
	if err != nil {
		return nil, err
	}
	if s == nil || !s.Alive || s.State != "ready" {
		return nil, fmt.Errorf("test query: Game Config %s has no ready resident session; start one with `archo test session start`", e.Name)
	}
	release, err := residentLock(ctx, s.dir, 10*time.Second)
	if err != nil {
		return nil, err
	}
	defer release()
	touchResident(s.dir)
	out := &ResidentAnswer{Env: s.Env, Plan: s.Plan, What: what}
	if what == "errors" {
		out.Errors, err = a.residentErrors(s)
		return out, err
	}
	if !residentReadCommands[what] {
		return nil, fmt.Errorf("test query: %s is no read-only query", what)
	}
	r, err := residentAsk(ctx, s, what, "")
	if err != nil {
		return nil, err
	}
	out.Game = r.Result
	return out, nil
}

// residentErrors attributes the session's whole log (since its game started) and groups the
// error clusters by Mod.
func (a *App) residentErrors(s *ResidentSession) (*ResidentErrors, error) {
	st, err := a.testRunPlan(s.Plan)
	if err != nil {
		return nil, err
	}
	st.testOffline = s.Mods
	r := &TestRunReport{LogPath: s.LogPath, Counts: map[string]int{}, Clusters: []TestRunCluster{}}
	if err := a.testRunLog(st, r); err != nil {
		return nil, err
	}
	return groupErrors(r.Clusters, r.ClustersTotal), nil
}

// groupErrors counts error clusters per named Mod (a cluster naming two Mods counts for both),
// most clusters first.
func groupErrors(clusters []TestRunCluster, total int) *ResidentErrors {
	by := map[string]*ResidentModError{}
	var order []string
	for _, c := range clusters {
		if logs.Informational(c.Class) {
			continue
		}
		mods := c.Mods
		if len(mods) == 0 {
			mods = []string{""}
		}
		for _, m := range mods {
			e := by[m]
			if e == nil {
				e = &ResidentModError{Mod: m, First: cutRunes(c.Message, digestLimit)}
				by[m] = e
				order = append(order, m)
			}
			e.Clusters++
			e.Count += c.Count
		}
	}
	out := &ResidentErrors{Total: total, ByMod: []ResidentModError{}}
	for _, m := range order {
		out.ByMod = append(out.ByMod, *by[m])
	}
	slices.SortStableFunc(out.ByMod, func(x, y ResidentModError) int { return y.Clusters - x.Clusters })
	return out
}
