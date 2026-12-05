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
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// brokenLinks is a game whose Mods/ holds three links whose targets are gone: RimArcho's own
// (made by a save; its Mod's folder moved away since), one under RimArcho's prefix whose
// owner is not proven, and one of the player's. RimWorld stops on any of them (1.1.9 VM round).
type brokenLinks struct {
	e                      *testkit.Env
	owned, unowned, theirs string
	gone, ownedTarget      string
}

func brokenLinksEnv(t *testing.T, before ...func(*testkit.Env)) *brokenLinks {
	t.Helper()
	e, target, _ := linkHealthEnv(t)
	e.MustRun("enable", "pkg:health.known")
	e.MustRun("save")
	for _, f := range before {
		f(e)
	}
	b := &brokenLinks{e: e, gone: filepath.Join(e.Root, "gone"), ownedTarget: target}
	for name := range archoLinks(t, e) {
		b.owned = filepath.Join(e.Game, "Mods", name)
	}
	if b.owned == "" {
		t.Fatal("the save made no link")
	}
	if err := os.Rename(target, target+"-away"); err != nil {
		t.Fatal(err)
	}
	b.unowned = filepath.Join(e.Game, "Mods", "_Archo_notmine")
	b.theirs = filepath.Join(e.Game, "Mods", "MyOldJunction")
	e.Junction(b.unowned, b.gone)
	e.Junction(b.theirs, b.gone)
	// a link of that name was moved aside before: this one goes to -2 (09 §3)
	e.Junction(filepath.Join(e.Game, app.MovedLinksDir, "MyOldJunction"), b.gone)
	links := healthByName(t, e)
	if l := links[filepath.Base(b.owned)]; l == nil || !l.Owned {
		t.Fatalf("the save's link is not proven RimArcho's: %+v", l)
	}
	if l := links["_Archo_notmine"]; l == nil || l.Owned {
		t.Fatalf("_Archo_notmine: %+v", l)
	}
	return b
}

// wantTakenOut checks that no broken link is in Mods/ any more: RimArcho's own is removed,
// the unproven prefixed one and the player's are beside Mods/ with their targets, and each
// is a link.remove row with its path, target and kind.
func (b *brokenLinks) wantTakenOut(t *testing.T) []oplog.Row {
	t.Helper()
	for _, p := range []string{b.owned, b.unowned, b.theirs} {
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			t.Fatalf("%s is still in Mods/: %v", p, err)
		}
	}
	moved := filepath.Join(b.e.Game, app.MovedLinksDir)
	for _, name := range []string{"_Archo_notmine", "MyOldJunction-2"} {
		l, err := source.ReadLink(filepath.Join(moved, name))
		if err != nil || l.Kind == "plain" || !strings.EqualFold(filepath.Clean(l.RawTarget), filepath.Clean(b.gone)) {
			t.Fatalf("%s was not kept beside Mods/: %+v %v", name, l, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(moved, filepath.Base(b.owned))); err == nil {
		t.Fatal("RimArcho's own link was moved, not removed")
	}
	rows, err := b.e.App.Operations(oplog.Query{Op: oplog.LinkRemove})
	if err != nil {
		t.Fatal(err)
	}
	var out []oplog.Row
	said := map[string]oplog.Row{}
	for _, r := range rows {
		if strings.Contains(r.Detail, "the game would not start with it") {
			said[r.Subject] = r
			out = append(out, r)
		}
	}
	for _, p := range []string{b.owned, b.unowned, b.theirs} {
		r, ok := said[p]
		if !ok || r.Target == "" || !strings.HasPrefix(r.Detail, "junction") && !strings.HasPrefix(r.Detail, "symlink") {
			t.Fatalf("%s: not in the operation log with its target and kind: %+v", p, rows)
		}
	}
	if got := filepath.Clean(said[b.owned].Target); !strings.EqualFold(filepath.Base(got), "Known") || !strings.EqualFold(filepath.Base(filepath.Dir(got)), "health") {
		t.Fatalf("the row of RimArcho's link names target %q, want %q", said[b.owned].Target, b.ownedTarget)
	}
	return out
}

func warningKinds(ws []app.Warning) string {
	var k []string
	for _, w := range ws {
		if strings.HasPrefix(w.Kind, "link") {
			k = append(k, w.Kind)
		}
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
// links before a start"), ignored or not; the dry run says it will. The rows hang under the
// launch's row.
func TestLaunchTakesBrokenLinksOut(t *testing.T) {
	t.Parallel()
	for _, ignored := range []bool{false, true} {
		t.Run(map[bool]string{false: "seen", true: "ignored"}[ignored], func(t *testing.T) {
			t.Parallel()
			b := brokenLinksEnv(t)
			e := b.e
			if ignored {
				ignoreLinks(t, e)
			}
			dry, err := e.App.LaunchWith(true, false)
			if err != nil || warningKinds(dry.Warnings) != "link-out,link-out,link-out" || !source.IsLink(b.owned) || !source.IsLink(b.unowned) || !source.IsLink(b.theirs) {
				t.Fatalf("dry run: %v %v", warningKinds(dry.Warnings), err)
			}
			r, err := e.App.LaunchWith(false, false)
			if err != nil || len(e.Launched) != 1 {
				t.Fatalf("launch: %v %v", r, err)
			}
			if k := warningKinds(r.Warnings); strings.Count(k, "link-removed") != 1 || strings.Count(k, "link-moved") != 2 {
				t.Fatalf("warnings: %s %+v", k, r.Warnings)
			}
			for _, row := range b.wantTakenOut(t) {
				if row.Batch == 0 {
					t.Fatalf("a row outside the launch's: %+v", row)
				}
			}
			out := e.MustRun("launch", "--dry-run")
			if strings.Contains(out, "broken link") {
				t.Fatalf("still warned after the launch:\n%s", out)
			}
		})
	}
}

// A save takes them out too: the player may start the game from Steam after it. RimArcho's
// own change is not an outside one: no rescan for it (04 §1.6).
func TestSaveTakesBrokenLinksOut(t *testing.T) {
	t.Parallel()
	b := brokenLinksEnv(t)
	e := b.e
	ignoreLinks(t, e)
	scanNow(t, e)
	scanNow(t, e)
	if changed, _ := e.App.ModFoldersChanged(); changed {
		t.Fatal("changed before the save")
	}
	out := e.MustRun("save")
	if !strings.Contains(out, "removed the broken link "+b.owned) || !strings.Contains(out, "moved the broken link "+b.unowned) || !strings.Contains(out, "moved the broken link "+b.theirs) || !strings.Contains(out, "the game would not start with it") {
		t.Fatalf("save:\n%s", out)
	}
	b.wantTakenOut(t)
	if changed, err := e.App.ModFoldersChanged(); err != nil || changed {
		t.Fatalf("RimArcho's own clean-up counted as an outside change (%v)", err)
	}
}

// A pack launch and a test run take them out before the game starts.
func TestPackLaunchAndTestRunTakeBrokenLinksOut(t *testing.T) {
	t.Parallel()
	t.Run("pack", func(t *testing.T) {
		t.Parallel()
		// a pack is built from a sound Mods/ (a build refuses broken links)
		b := brokenLinksEnv(t, func(e *testkit.Env) { e.MustRun("pack", "build", "healthpack") })
		ignoreLinks(t, b.e)
		r, err := b.e.App.LaunchPackWith("healthpack", false, false)
		if k := warningKinds(r.Warnings); err != nil || strings.Count(k, "link-removed") != 1 || strings.Count(k, "link-moved") != 2 {
			t.Fatalf("pack launch: %+v %v", r, err)
		}
		b.wantTakenOut(t)
	})
	t.Run("test run", func(t *testing.T) {
		t.Parallel()
		b := brokenLinksEnv(t)
		scanNow(t, b.e) // a test run links the list's Mods as scanned: Known's folder is gone
		ignoreLinks(t, b.e)
		b.e.App.TestGameStart = func(*exec.Cmd) error { return errors.New("no game in a test") }
		r, err := b.e.App.TestRun(context.Background(), app.TestRunOptions{Timeout: time.Second, Settle: time.Millisecond})
		if r == nil && err != nil {
			t.Fatalf("test run: %v", err)
		}
		if r == nil || r.Status == "links-blocked" || len(r.Links) != 3 || !strings.Contains(r.Verdict(), "taken out before the game started") {
			t.Fatalf("test run: %+v", r)
		}
		b.wantTakenOut(t)
	})
}

// A link the player's game runs with is left alone: a save while the game runs only says
// what the next start does. So does a save with an unfinished link operation in the ledger,
// which its repair settles: the save warns about each broken link, the launch refuses.
func TestBrokenLinksStayWhileTheGameRunsOrALinkWaitsForRecovery(t *testing.T) {
	t.Parallel()
	t.Run("running", func(t *testing.T) {
		t.Parallel()
		b := brokenLinksEnv(t)
		b.e.App.GameProbe = func(string) *app.GameRun { return &app.GameRun{PID: 42} }
		b.e.Run("save") // refused or not, it must not touch the links
		if !source.IsLink(b.owned) || !source.IsLink(b.unowned) || !source.IsLink(b.theirs) {
			t.Fatal("a link was taken out while the game runs")
		}
	})
	t.Run("recovery", func(t *testing.T) {
		t.Parallel()
		b := brokenLinksEnv(t)
		e := b.e
		mods := mustReal(t, filepath.Join(e.Game, "Mods"))
		if err := e.App.Store.RecordLinkIntent([]store.ManagedLink{{Operation: "unfinished", Mods: mods, Name: "_Archo_pending", Kind: "junction", Target: b.ownedTarget + "-away"}}); err != nil {
			t.Fatal(err)
		}
		out, code := e.Run("save")
		if code != 0 || strings.Count(out, "takes it out of Mods/ first") != 3 {
			t.Fatalf("save with a link waiting for recovery (%d):\n%s", code, out)
		}
		// (an _Archo_ link the list does not use is the save's own to remove, as ever: planLinks)
		if !source.IsLink(b.owned) || !source.IsLink(b.theirs) {
			t.Fatalf("a link was taken out while the ledger waits for recovery:\n%s", out)
		}
		if _, err := e.App.LaunchWith(true, false); !errors.Is(err, app.ErrLaunchBlocked) {
			t.Fatalf("launch: %v", err)
		}
	})
}
