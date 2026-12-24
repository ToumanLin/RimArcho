//go:build windows || cgo

package gui

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// VM V2 2026-12-14: `archo env use`, `env remove` and `plan use` in a terminal switch the open
// window at its next live poll, as they switch the TUI (16 §9.1, TestTUIFollowsOutsideEnvUse):
// Live says where to (Follow), a Game Config the window chose itself stops holding it, and the
// page's next read is the new current one's. Before, the window kept the Game Config it had
// chosen, and once that was removed its pages said "no Game Config named".
func TestWindowFollowsOutsideEnvSwitch(t *testing.T) {
	t.Parallel()
	e, s, events := fixture(t)
	e.MustRun("env", "add", "copy", "--like", "main")
	e.MustRun("env", "add", "third", "--like", "main")
	e.MustRun("env", "use", "main")
	request := uint64(0)
	read := func(want string) {
		t.Helper()
		request++
		if !s.Workspace(request) {
			t.Fatal("workspace rejected")
		}
		r := environmentResult(t, events, request)
		if r.Error != "" || r.Stale {
			t.Fatalf("workspace: %+v", r)
		}
		s.mu.Lock()
		got := s.board.St.Ix.Env.Name
		s.mu.Unlock()
		if got != want {
			t.Fatalf("the window shows %q, want %q", got, want)
		}
	}
	quiet := func() {
		t.Helper()
		if l, err := s.Live(); err != nil || l.Follow != "" {
			t.Fatalf("nothing moved, Live says %+v %v", l, err)
		}
	}
	follows := func(env string) {
		t.Helper()
		l, err := s.Live()
		if err != nil || l.Follow == "" || l.FollowEnv != env {
			t.Fatalf("after an outside switch Live says %+v %v, want the Game Config %q", l, err, env)
		}
	}
	// the window chose "copy" itself (as UseEnv does: current, and held by name)
	s.mu.Lock()
	if err := s.a.Store.SetCurrentEnv(envIDOf(t, s, "copy")); err != nil {
		t.Fatal(err)
	}
	s.a.EnvName = "copy"
	s.mu.Unlock()
	read("copy")
	quiet()

	// `archo env use third` in a terminal
	if err := s.a.Store.SetCurrentEnv(envIDOf(t, s, "third")); err != nil {
		t.Fatal(err)
	}
	follows("third")
	if s.a.EnvName != "" {
		t.Fatalf("the window still holds %q", s.a.EnvName)
	}
	quiet() // followed once
	read("third")
	quiet()

	// the window holds "third" again; `archo env remove third --yes` in a terminal
	s.mu.Lock()
	if _, err := s.a.EnvRemove("third"); err != nil { // as another process: nothing held
		s.mu.Unlock()
		t.Fatal(err)
	}
	s.a.EnvName = "third"
	s.mu.Unlock()
	cur, _ := s.a.Store.CurrentEnv()
	if cur == nil || cur.Name == "third" {
		t.Fatalf("setup: current after the removal %+v", cur)
	}
	follows(cur.Name)
	read(cur.Name) // not "no Game Config named third"

	// `archo plan use` of another list of the shown Game Config: the page reads again
	e.MustRun("plan", "new", "other")
	quiet() // a new list is not current
	s.mu.Lock()
	plan := s.board.St.Plan.ID
	s.mu.Unlock()
	e.MustRun("plan", "use", "other")
	l, err := s.Live()
	if err != nil || !strings.HasPrefix(l.Follow, "plan:") || l.FollowEnv != "" {
		t.Fatalf("after an outside plan use Live says %+v %v", l, err)
	}
	read(cur.Name)
	s.mu.Lock()
	moved := s.board.St.Plan.ID != plan
	s.mu.Unlock()
	if !moved {
		t.Fatal("the read kept the list from before")
	}
	quiet()

	// `archo move` in a terminal right after the window's Save (pre-release VM round
	// 2026-12-15): the shown list's next live poll reads it again, once.
	e.MustRun("enable", "pkg:tester.b", "pkg:brrainz.harmony")
	if l, err := s.Live(); err != nil || !strings.HasPrefix(l.Follow, "list:") {
		t.Fatalf("after an outside enable Live says %+v %v", l, err)
	}
	read(cur.Name)
	quiet()
	s.mu.Lock()
	rows := s.board.Cols[view.Active]
	s.mu.Unlock()
	if len(rows) < 2 {
		t.Fatalf("setup: %d enabled rows", len(rows))
	}
	last := rows[len(rows)-1].ID
	e.MustRun("move", rows[len(rows)-1].Ref, "--to", "1")
	l, err = s.Live()
	if err != nil || !strings.HasPrefix(l.Follow, "list:") || l.FollowEnv != "" {
		t.Fatalf("after an outside move Live says %+v %v", l, err)
	}
	read(cur.Name)
	s.mu.Lock()
	first := s.board.Cols[view.Active][0].ID
	s.mu.Unlock()
	if first != last {
		t.Fatalf("the read kept the order from before: first %q, want %q", first, last)
	}
	quiet()

	// a list the player opened over the current one: a terminal makes it the current one, and
	// the window reads again which list launches; it follows the next `plan use` (07 §1.3)
	e.MustRun("plan", "new", "opened")
	opened, err := s.a.Store.PlanByName("opened")
	if err != nil || opened == nil {
		t.Fatalf("plan opened: %v", err)
	}
	s.mu.Lock()
	s.a.OpenPlan, s.board = opened.ID, nil
	s.mu.Unlock()
	read(cur.Name)
	quiet()
	e.MustRun("plan", "use", "opened")
	if l, err := s.Live(); err != nil || !strings.HasPrefix(l.Follow, "current:") {
		t.Fatalf("plan use of the open list: Live says %+v %v", l, err)
	}
	read(cur.Name)
	s.mu.Lock()
	open, current := s.board.St.Plan.Name, s.board.Lists.Current
	s.mu.Unlock()
	if open != "opened" || current != "opened" {
		t.Fatalf("open %q, current %q", open, current)
	}
	quiet()
	e.MustRun("plan", "use", "other")
	if l, err := s.Live(); err != nil || !strings.HasPrefix(l.Follow, "plan:") {
		t.Fatalf("plan use other after the open list became the current one: Live says %+v %v", l, err)
	}
}

func envIDOf(t *testing.T, s *API, name string) string {
	t.Helper()
	x, err := s.a.Store.EnvByName(name)
	if err != nil || x == nil {
		t.Fatalf("env %s: %v", name, err)
	}
	return x.ID
}
