//go:build windows || cgo

package gui

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/view"
)

func TestNeedsCacheKeyInputs(t *testing.T) {
	t.Parallel()
	e, s, _ := fixture(t)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.needsLocked()
	key := func() string { _, k, _, _ := s.needsKeyLocked(); return k }
	base := key()
	if base != key() {
		t.Fatal("stable inputs missed cache")
	}
	check := func(name string, change func(), restore func()) {
		t.Helper()
		before := key()
		change()
		if key() == before {
			t.Fatalf("%s did not invalidate", name)
		}
		restore()
	}
	check("Game version", func() { e.App.GameVersion = "1.5" }, func() { e.App.GameVersion = "" })
	check("snapshot", func() {
		st, _ := e.App.Loadout()
		st.Ix.Mods[0].SnapHash = append([]byte{1}, st.Ix.Mods[0].SnapHash...)
	}, func() {})
	plan, err := e.App.NewPlan("Other", "current")
	if err != nil {
		t.Fatal(err)
	}
	check("open list", func() { e.App.OpenPlan = plan.Plan.ID }, func() { e.App.OpenPlan = 0 })
	st, _ := e.App.Loadout()
	path := filepath.Join(st.Ix.Env.UserDataRoot, "Player.log")
	if err = os.WriteFile(path, []byte("test log"), 0600); err != nil {
		t.Fatal(err)
	}
	check("log mtime", func() {
		now := time.Now().Add(time.Second)
		if err := os.Chtimes(path, now, now); err != nil {
			t.Fatal(err)
		}
	}, func() {})
	check("list edit", func() {
		_, err = e.App.Disable([]string{"pkg:tester.a"})
		if err != nil {
			t.Fatal(err)
		}
	}, func() { _, _, _ = e.App.UndoRedo(false) })
	check("analysis/database", func() {
		if err := e.App.Store.SetMeta("test.needs", "changed"); err != nil {
			t.Fatal(err)
		}
	}, func() {})
	// A separate connection must invalidate the same API, including its scan index.
	r, err := e.App.ReadSession()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	check("external writer", func() {
		if err := r.Store.SetMeta("test.needs.external", "changed"); err != nil {
			t.Fatal(err)
		}
	}, func() {})
	check("security reports", func() { e.WriteFile(filepath.Join(e.App.Home, "cache", "security", "stamp"), "read") }, func() {})
	// The player's choices are not only the change counter, which a reader may skip
	// (sameNeedsInputs): hiding, ignoring and muting change the inputs it compares, so the
	// count and the row marks follow at once (16 §2.4).
	choice := func(name string, change func() error) {
		t.Helper()
		before := key()
		if err := change(); err != nil {
			t.Fatal(err)
		}
		if sameNeedsInputs(before, key()) {
			t.Fatalf("%s left the inputs the same", name)
		}
	}
	choice("dismiss", func() error {
		_, err := e.App.SetNeedsDismissed([]string{"need:0011223344556677"}, "x", "en", true)
		return err
	})
	choice("show again", func() error {
		_, err := e.App.SetNeedsDismissed([]string{"need:0011223344556677"}, "", "", false)
		return err
	})
	choice("version mute", func() error { return e.App.SetVersionMute([]string{"pkg:tester.a"}, "1.6", true) })
	choice("Restore all", func() error { _, err := e.App.RestoreIgnored(nil, true); return err })
}

func TestNeedsEditSharesIncrementalSnapshotAndUndo(t *testing.T) {
	t.Parallel()
	e, s, _ := fixture(t)
	// This test inspects the synchronous result; no background publication may race it.
	s.needsClosed = true
	b := s.Board()
	before := app.ListFingerprint(b.St.List)
	initial := s.needsLocked()
	if s.needsLocked() != initial {
		t.Fatal("identical read rebuilt needs")
	}
	var dep view.Action
	for _, it := range initial.Items {
		if it.Target != "" && len(it.Actions) > 0 && it.Actions[0].Kind == view.ActEnable {
			dep = it.Actions[0]
		}
	}
	if dep.Kind == "" {
		t.Fatal("fixture missing dependency action")
	}
	if _, err := s.DoAction(dep, 0); err != nil {
		t.Fatal(err)
	}
	c, _ := s.cachedNeedsLocked()
	if c.eager {
		t.Fatal("an edit's incremental snapshot counted as checked")
	}
	if c.n.Updating {
		t.Fatal("updating without background work (it is closed here)")
	}
	for _, it := range c.n.Items {
		if it.Target != "" && it.Target == "brrainz.harmony" {
			t.Fatal("enable did not remove dependency")
		}
	}
	st, _ := e.App.Loadout()
	h, _ := st.Ix.ResolveOne(dep.Refs[0])
	a, _ := st.Ix.ResolveOne("pkg:tester.a")
	if st.Position(h.ID) >= st.Position(a.ID) {
		t.Fatal("dependency not placed before consumer")
	}
	if _, err := s.Undo(); err != nil {
		t.Fatal(err)
	}
	st, _ = e.App.Loadout()
	if app.ListFingerprint(st.List) != before {
		t.Fatal("undo did not restore list")
	}
	id := a.ID
	result, err := s.Toggle(int(view.Active), []string{id}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.Problems == nil || result.Problems.Updating {
		t.Fatal("edit omitted problem summary, or said updating with no background work")
	}
	c, _ = s.cachedNeedsLocked()
	if result.Problems.Revision != c.n.Revision || result.Problems.Count != c.n.Count {
		t.Fatal("editor and needs snapshots differ")
	}
}

func TestNeedsIncrementalKeepsContentThroughEnableUndo(t *testing.T) {
	t.Parallel()
	e, s, _ := fixture(t)
	s.needsClosed = true
	_ = s.needsLocked()
	c, _ := s.cachedNeedsLocked()
	st := c.ps.State
	a, _ := st.Ix.ResolveOne("pkg:tester.a")
	h, _ := st.Ix.ResolveOne("pkg:brrainz.harmony")
	content := &app.Problem{Finding: &finding.Finding{Layer: "patch", Code: "patch.no-match", Severity: finding.Warning, Key: "test", Subjects: []string{finding.Inst(a.ID), finding.Inst(h.ID)}, Claim: "target inactive"}}
	c.ps.List = append(c.ps.List, content)
	c.base = c.ps
	if _, err := s.DoAction(view.Action{Kind: view.ActEnable, Refs: []string{st.Ix.Ref(h.ID)}}, 0); err != nil {
		t.Fatal(err)
	}
	c, _ = s.cachedNeedsLocked()
	for _, it := range c.n.Items {
		if it.Target == h.PackageID {
			t.Fatal("stale patch dependency survived enable")
		}
	}
	if _, err := s.Undo(); err != nil {
		t.Fatal(err)
	}
	c, _ = s.cachedNeedsLocked()
	found := false
	for _, p := range c.base.List {
		found = found || p == content
	}
	if !found {
		t.Fatal("incremental pass discarded reusable content")
	}
	// The next view again includes the unresolved patch without re-reading any facts.
	ps, err := e.App.IncrementalProblems(c.base)
	if err != nil {
		t.Fatal(err)
	}
	found = false
	for _, p := range ps.List {
		found = found || p.Finding == content.Finding
	}
	if !found {
		t.Fatal("undo lost cached content finding")
	}
}

func TestNeedsBackgroundCannotPublishAnOlderEdit(t *testing.T) {
	t.Parallel()
	e, s, _ := fixture(t)
	e.App.AnalyzeRunner = func(*app.App, func(string)) error { return errors.New("fixture: analysis intentionally unavailable") }
	s.setEmit(func(string, any) {})
	b := s.Board()
	a, _ := b.St.Ix.ResolveOne("pkg:tester.a")
	if _, err := s.Toggle(int(view.Active), []string{a.ID}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Toggle(int(view.Inactive), []string{a.ID}, nil); err != nil {
		t.Fatal(err)
	}
	s.needsJobs.Wait()
	s.mu.Lock()
	defer s.mu.Unlock()
	st, _ := e.App.Loadout()
	c, _ := s.cachedNeedsLocked()
	if c.list != app.ListFingerprint(st.List) || c.n.ListVersion != c.list {
		t.Fatal("background worker published an older list")
	}
	if c.n.Plan != st.Plan.ID || c.n.Environment != st.Ix.Env.ID {
		t.Fatal("snapshot lacks navigation identity")
	}
}

func TestNeedsDetachedLinkActionsUseReceivingSession(t *testing.T) {
	t.Parallel()
	e, s, _ := fixture(t)
	s.needsClosed = true
	// Consume a different token in the main session before the reader starts at 1.
	e.App.RememberLinkRepair(&app.LinkRepairPlan{})
	target := filepath.Join(e.Root, "missing-target")
	link := filepath.Join(e.Game, "Mods", "_Archo_env_old-id")
	e.Junction(link, target)
	n := s.Needs()
	var action view.Action
	for _, it := range n.Items {
		for _, a := range it.Actions {
			if a.Kind == view.ActRepairLinks {
				action = a
				break
			}
		}
	}
	if action.Kind == "" {
		t.Fatal("missing repair action")
	}
	if _, err := s.DoAction(action, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Fatal("detached token did not execute its own confirmed preview")
	}
}

func TestWorkspaceAdoptsOneNeedsSnapshotAndRefreshesAfterEdit(t *testing.T) {
	t.Parallel()
	_, s, events := fixture(t)
	s.needsClosed = true
	read := func(request uint64) *EnvironmentResult {
		t.Helper()
		if !s.Workspace(request) {
			t.Fatal("workspace rejected")
		}
		r := environmentResult(t, events, request)
		if r.Error != "" || r.Stale || r.Board == nil || r.Board.Problems == nil {
			t.Fatalf("workspace: %+v", r)
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		c, _ := s.cachedNeedsLocked()
		if c == nil || c.n != s.needs || c.n.Sequence != r.Board.Problems.Sequence || c.n.Count != r.Board.Problems.Count {
			t.Fatal("workspace and API did not adopt the same needs snapshot")
		}
		return r
	}
	first := read(1)
	s.mu.Lock()
	cached := s.workspace
	s.mu.Unlock()
	warm := read(2)
	s.mu.Lock()
	reused := s.workspace == cached
	s.mu.Unlock()
	if !reused || warm.Board.Problems.Sequence != first.Board.Problems.Sequence || warm.Shell.Env != first.Shell.Env {
		t.Fatal("unchanged needs key rebuilt workspace")
	}
	a, err := s.a.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	m, err := a.Ix.ResolveOne("pkg:tester.a")
	if err != nil {
		t.Fatal(err)
	}
	edit, err := s.Toggle(int(view.Active), []string{m.ID}, nil)
	if err != nil {
		t.Fatal(err)
	}
	next := read(3)
	if next.Board.Problems.Count == first.Board.Problems.Count {
		t.Fatal("edit kept obsolete problems count")
	}
	if next.Board.Problems.Count != edit.Problems.Count || next.Board.Problems.Sequence <= first.Board.Problems.Sequence {
		t.Fatal("workspace lost edit problems or sequence")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := 0; i < 12; i++ {
		s.a.GameVersion = fmt.Sprintf("1.%d", i)
		s.needsLocked()
	}
	if len(s.needsCache) > 8 {
		t.Fatal("unbounded needs cache")
	}
}

// `updating` means background work will replace the findings (16 §8.7). The first paint's
// cache-only read of a never-analysed list starts none, so it is not updating; once the
// editor asks, the refresh and the analysis say updating and the last answer does not.
func TestProblemsUpdatingOnlyWhileWorkRuns(t *testing.T) {
	t.Parallel()
	_, s, events := fixture(t)
	s.analyzeSettle = 0 // the window's own settle: this test follows the automatic check
	if !s.Workspace(1) {
		t.Fatal("workspace rejected")
	}
	r := environmentResult(t, events, 1)
	s.mu.Lock()
	c, _ := s.cachedNeedsLocked()
	never, work := c.n.Never, s.needsWorkLocked()
	s.mu.Unlock()
	if !never || work {
		t.Fatalf("fixture: never=%v work=%v", never, work)
	}
	if r.Board.Problems.Updating {
		t.Fatal("first paint says updating with no background work")
	}
	s.ListProblems()
	var sawUpdating bool
	timeout := time.After(30 * time.Second)
	for {
		select {
		case ev := <-events:
			name, body, _ := strings.Cut(ev, " ")
			if name != "list-problems" {
				continue
			}
			var p view.ListProblems
			if err := json.Unmarshal([]byte(body), &p); err != nil {
				t.Fatal(err)
			}
			if p.Updating {
				sawUpdating = true
				continue
			}
			s.mu.Lock()
			c, _ := s.cachedNeedsLocked()
			done := !c.n.Never && !s.needsWorkLocked()
			s.mu.Unlock()
			if done {
				if !sawUpdating {
					t.Fatal("the refresh and analysis never said updating")
				}
				return
			}
		case <-timeout:
			t.Fatal("updating never ended")
		}
	}
}

// Another process changes the current list, or what is in it, between a read's last check
// and its save (16 §8.7): what was read is not kept as the new list's, and Can it run
// answers for the list as it is now.
func TestNeedsSavedForTheListTheyWereReadFor(t *testing.T) {
	t.Parallel()
	for _, background := range []bool{false, true} {
		for _, change := range []string{"plan use r11", "disable tester.a"} {
			t.Run(fmt.Sprintf("background=%v/%s", background, change), func(t *testing.T) {
				t.Parallel()
				e, s, _ := fixture(t)
				e.App.AnalyzeRunner = func(*app.App, func(string)) error { return errors.New("fixture: no analysis") }
				s.setEmit(func(string, any) {})
				if _, err := e.App.NewPlan("r11", ""); err != nil {
					t.Fatal(err)
				}
				e.MustRun("plan", "use", "default")
				if background {
					s.Needs()
					s.needsJobs.Wait()
				}
				var once sync.Once
				ran := false
				s.mu.Lock()
				s.needsSaving = func() {
					once.Do(func() {
						ran = true
						child, err := e.ChildApp()
						if err != nil {
							t.Error(err)
							return
						}
						defer child.Store.Close()
						if out, code := cmds.Execute(child, strings.Fields(change)); code != 0 {
							t.Errorf("%s: %s", change, out)
						}
					})
				}
				if background {
					c, _ := s.cachedNeedsLocked()
					c.eager = false
					s.refreshNeedsLocked(c)
				}
				s.mu.Unlock()
				if !background {
					s.Needs()
				}
				s.needsJobs.Wait()
				s.Needs()
				s.needsJobs.Wait()
				n := s.Needs()
				if !ran {
					t.Fatal("nothing was saved")
				}
				// under the API's lock: its settled analysis reads the same App on a timer
				s.mu.Lock()
				defer s.mu.Unlock()
				st, err := e.App.Loadout()
				if err != nil {
					t.Fatal(err)
				}
				if change == "plan use r11" && st.Plan.Name != "r11" {
					t.Fatalf("current list %s", st.Plan.Name)
				}
				c, key := s.cachedNeedsLocked()
				if n.Plan != st.Plan.ID {
					t.Errorf("Can it run answers for list %d, the window shows %d", n.Plan, st.Plan.ID)
				}
				if c == nil || c.key != key || !sameNeedsList(c.ps.State, st) {
					t.Errorf("what is kept for %s was read for another list", st.Plan.Name)
				}
			})
		}
	}
}

// u and ctrl+r answer without the edit's problem summary, as a history jump does (16 §2.5,
// 18 §2 "Editor undo"); the read after the step brings the list's problems and starts the
// background refresh an edit starts, which publishes the list's problems again.
func TestUndoLeavesProblemsToTheRead(t *testing.T) {
	t.Parallel()
	e, s, events := fixture(t)
	b := s.Board()
	a, _ := b.St.Ix.ResolveOne("pkg:tester.a")
	if _, err := s.Toggle(int(view.Active), []string{a.ID}, nil); err != nil {
		t.Fatal(err)
	}
	s.needsJobs.Wait()
	drain := func() (problems int) {
		for {
			select {
			case ev := <-events:
				if strings.HasPrefix(ev, "list-problems ") {
					problems++
				}
			default:
				return problems
			}
		}
	}
	drain()
	s.mu.Lock()
	edited, _ := s.cachedNeedsLocked()
	s.mu.Unlock()
	if _, err := s.Undo(); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	c, _ := s.cachedNeedsLocked()
	stepped := s.stepped
	s.mu.Unlock()
	if c != edited || !stepped {
		t.Fatal("undo computed the problem summary itself")
	}
	time.Sleep(50 * time.Millisecond) // a summary would be sent on its own goroutine
	if drain() != 0 {
		t.Fatal("undo sent problems before the read")
	}

	w := &s.environment
	w.mu.Lock()
	request := w.readSeq + 1
	w.mu.Unlock()
	if !s.Workspace(request) {
		t.Fatal("no read")
	}
	w.wg.Wait()
	var read *EnvironmentResult
	for read == nil {
		select {
		case ev := <-events:
			if strings.HasPrefix(ev, "environment ") {
				read = &EnvironmentResult{}
				if err := json.Unmarshal([]byte(strings.TrimPrefix(ev, "environment ")), read); err != nil {
					t.Fatal(err)
				}
				restoreCols(read.Board)
			}
		default:
			t.Fatal("the read sent nothing")
		}
	}
	if read.Stale || read.Error != "" || read.Board == nil || read.Board.Problems == nil {
		t.Fatalf("read after undo: stale %v, error %q", read.Stale, read.Error)
	}
	st, _ := e.App.Loadout()
	s.mu.Lock()
	c, _ = s.cachedNeedsLocked()
	stepped = s.stepped
	s.mu.Unlock()
	if c == nil || c.list != app.ListFingerprint(st.List) || stepped {
		t.Fatal("the read did not bring the undone list's problems")
	}
	s.needsJobs.Wait()
	if drain() == 0 {
		t.Fatal("no background refresh after the read")
	}
}
