package app_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// brokenLinksEnv is a game whose Mods/ holds two links whose targets are gone: one under
// RimArcho's prefix and one of the player's own. RimWorld stops on either (1.1.9 VM round).
func brokenLinksEnv(t *testing.T, before ...func(*testkit.Env)) (e *testkit.Env, ours, theirs, gone string) {
	t.Helper()
	e, _, _ = linkHealthEnv(t)
	for _, f := range before {
		f(e)
	}
	gone = filepath.Join(e.Root, "gone")
	ours = filepath.Join(e.Game, "Mods", "_Archo_env_gone")
	theirs = filepath.Join(e.Game, "Mods", "MyOldJunction")
	e.Junction(ours, gone)
	e.Junction(theirs, gone)
	return e, ours, theirs, gone
}

// wantTakenOut checks that neither broken link is in Mods/ any more: RimArcho's is gone
// for good, the player's is beside Mods/ with its target, and both are in the operation log.
func wantTakenOut(t *testing.T, e *testkit.Env, ours, theirs, gone string) {
	t.Helper()
	if _, err := os.Lstat(ours); !os.IsNotExist(err) {
		t.Fatalf("RimArcho's broken link is still in Mods/: %v", err)
	}
	if _, err := os.Lstat(theirs); !os.IsNotExist(err) {
		t.Fatalf("the player's broken link is still in Mods/: %v", err)
	}
	moved := filepath.Join(e.Game, app.MovedLinksDir, filepath.Base(theirs))
	l, err := source.ReadLink(moved)
	if err != nil || l.Kind == "plain" || !strings.EqualFold(filepath.Clean(l.RawTarget), filepath.Clean(gone)) {
		t.Fatalf("the player's link was not kept beside Mods/: %+v %v", l, err)
	}
	rows, err := e.App.Operations(oplog.Query{Op: oplog.LinkRemove})
	if err != nil {
		t.Fatal(err)
	}
	said := map[string]bool{}
	for _, r := range rows {
		if strings.Contains(r.Detail, "the game would not start with it") {
			said[r.Subject] = true
		}
	}
	if !said[filepath.Base(ours)] || !said[filepath.Base(theirs)] {
		t.Fatalf("not in the operation log: %+v", rows)
	}
}

func warningKinds(ws []app.Warning) string {
	var k []string
	for _, w := range ws {
		k = append(k, w.Kind)
	}
	return strings.Join(k, ",")
}

// ignoreLinks ignores Can it run's broken-link findings: that must not keep a link in Mods/.
func ignoreLinks(t *testing.T, e *testkit.Env) {
	t.Helper()
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, p := range ps.List {
		if p.Code == app.CodeLinkDangling {
			e.MustRun("problems", "ignore", p.Ref)
			n++
		}
	}
	if n == 0 {
		t.Fatal("no broken-link finding to ignore")
	}
}

// A launch takes every broken link out of Mods/ before the game starts (09 §3 "Broken
// links before a start"), ignored or not; the dry run says it will.
func TestLaunchTakesBrokenLinksOut(t *testing.T) {
	t.Parallel()
	for _, ignored := range []bool{false, true} {
		t.Run(map[bool]string{false: "seen", true: "ignored"}[ignored], func(t *testing.T) {
			t.Parallel()
			e, ours, theirs, gone := brokenLinksEnv(t)
			if ignored {
				ignoreLinks(t, e)
			}
			dry, err := e.App.LaunchWith(true, false)
			if err != nil || warningKinds(dry.Warnings) != "link-out,link-out" || !source.IsLink(ours) || !source.IsLink(theirs) {
				t.Fatalf("dry run: %v %v", warningKinds(dry.Warnings), err)
			}
			r, err := e.App.LaunchWith(false, false)
			if err != nil || len(e.Launched) != 1 {
				t.Fatalf("launch: %v %v", r, err)
			}
			if k := warningKinds(r.Warnings); k != "link-removed,link-moved" {
				t.Fatalf("warnings: %s %+v", k, r.Warnings)
			}
			wantTakenOut(t, e, ours, theirs, gone)
			out := e.MustRun("launch", "--dry-run")
			if strings.Contains(out, "broken link") {
				t.Fatalf("still warned after the launch:\n%s", out)
			}
		})
	}
}

// A save takes them out too: the player may start the game from Steam after it.
func TestSaveTakesBrokenLinksOut(t *testing.T) {
	t.Parallel()
	e, ours, theirs, gone := brokenLinksEnv(t)
	ignoreLinks(t, e)
	out := e.MustRun("save")
	if !strings.Contains(out, "removed the broken link "+ours) || !strings.Contains(out, "moved the broken link "+theirs) || !strings.Contains(out, "the game would not start with it") {
		t.Fatalf("save:\n%s", out)
	}
	wantTakenOut(t, e, ours, theirs, gone)
}

// A pack launch and a test run take them out before the game starts.
func TestPackLaunchAndTestRunTakeBrokenLinksOut(t *testing.T) {
	t.Parallel()
	t.Run("pack", func(t *testing.T) {
		t.Parallel()
		// a pack is built from a sound Mods/ (a build refuses broken links)
		e, ours, theirs, gone := brokenLinksEnv(t, func(e *testkit.Env) { e.MustRun("pack", "build", "healthpack") })
		ignoreLinks(t, e)
		r, err := e.App.LaunchPackWith("healthpack", false, false)
		if err != nil || !strings.Contains(warningKinds(r.Warnings), "link-removed,link-moved") {
			t.Fatalf("pack launch: %+v %v", r, err)
		}
		wantTakenOut(t, e, ours, theirs, gone)
	})
	t.Run("test run", func(t *testing.T) {
		t.Parallel()
		e, ours, theirs, gone := brokenLinksEnv(t)
		ignoreLinks(t, e)
		e.App.TestGameStart = func(*exec.Cmd) error { return errors.New("no game in a test") }
		r, _ := e.App.TestRun(context.Background(), app.TestRunOptions{Timeout: time.Second, Settle: time.Millisecond})
		if r == nil || r.Status == "links-blocked" || len(r.Links) != 2 || !strings.Contains(r.Verdict(), "taken out before the game started") {
			t.Fatalf("test run: %+v", r)
		}
		wantTakenOut(t, e, ours, theirs, gone)
	})
}

// A link the player's game runs with is left alone: a save while the game runs only says
// what the next start does.
func TestBrokenLinksStayWhileTheGameRuns(t *testing.T) {
	t.Parallel()
	e, ours, theirs, _ := brokenLinksEnv(t)
	e.App.GameProbe = func(string) *app.GameRun { return &app.GameRun{PID: 42} }
	e.Run("save") // refused or not, it must not touch the links
	if !source.IsLink(ours) || !source.IsLink(theirs) {
		t.Fatal("a link was taken out while the game runs")
	}
}
