package app_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/accounts"
	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// pinFixture: one enabled workshop mod and one installed but not enabled.
func pinFixture(t *testing.T) (*testkit.Env, string) {
	e := testkit.New(t)
	m := testkit.Sample("tester.lock", "Lockable")
	m.Files = map[string]string{"Defs/a.xml": "<Defs><ThingDef><defName>A</defName></ThingDef></Defs>"}
	ws := e.AddWorkshop("5100", m)
	e.AddWorkshop("5200", testkit.Sample("tester.idle", "Idle"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.lock")
	e.AddEnv(false)
	scanNow(t, e)
	return e, ws
}

func library(e *testkit.Env) string {
	return filepath.Join(e.Root, "LocalAppData", "RimArcho", "locked")
}

func inPlan(t *testing.T, e *testkit.Env, id string) bool {
	t.Helper()
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	return st.List.Index(id) >= 0
}

// lockedAt is the instance in the library folder named folder.
func lockedAt(t *testing.T, e *testkit.Env, folder string) string {
	t.Helper()
	ix, _ := e.App.Index()
	if m := ix.ModAt(filepath.Join(library(e), folder)); m != nil {
		return m.ID
	}
	t.Fatalf("no instance at %s", folder)
	return ""
}

// archoLinks lists the _Archo_ links in Mods/ with their targets.
func archoLinks(t *testing.T, e *testkit.Env) map[string]string {
	t.Helper()
	out := map[string]string{}
	ents, _ := os.ReadDir(filepath.Join(e.Game, "Mods"))
	for _, d := range ents {
		if strings.HasPrefix(d.Name(), app.DeployPrefix) {
			out[d.Name()] = mustReal(t, filepath.Join(e.Game, "Mods", d.Name()))
		}
	}
	return out
}

// 07 §5.2: pin copies into the lock library (registered as src:locked), swaps the copy in
// for the enabled original as one undoable edit, and the game gets it only through an
// _Archo_ link on save. A dry run writes nothing; a mod that is not enabled leaves the plan.
func TestPinLibrary(t *testing.T) {
	t.Parallel()
	e, _ := pinFixture(t)
	before := e.ReadModsConfig()
	up := refID(t, e, "Lockable", source.Workshop)

	out := e.MustRun("pin", refOf(t, e, "Lockable", ""), "--dry-run")
	if !strings.Contains(out, "dry run, nothing changed") || !strings.Contains(out, "would replace") {
		t.Fatalf("dry run:\n%s", out)
	}
	if _, err := os.Stat(library(e)); err == nil {
		t.Fatal("dry run created the library")
	}

	e.MustRun("pin", refOf(t, e, "Lockable", ""))
	ix, _ := e.App.Index()
	var lib *source.Source
	for _, s := range ix.Sources {
		if s.Label == app.LockLabel {
			lib = s
		}
	}
	if lib == nil || lib.Kind != source.Extra || !strings.EqualFold(lib.Root, library(e)) {
		t.Fatalf("lock library source: %+v", lib)
	}
	if _, err := os.Stat(filepath.Join(e.Game, "Mods", "5100_local")); err == nil {
		t.Fatal("the copy must not be made in Mods/")
	}
	cp := lockedAt(t, e, "5100_local")
	if inPlan(t, e, up) || !inPlan(t, e, cp) {
		t.Fatal("the current plan must use the copy instead of the original")
	}
	if e.ReadModsConfig() != before {
		t.Fatal("pin wrote ModsConfig.xml")
	}
	got := problemCodes(t, e)
	if got["mod.pinned"] != "info" || got["mod.unloadable"] != "" {
		t.Fatalf("a RimArcho-made copy is a locked version: %v", got)
	}
	ps, _ := e.App.Problems(false, nil)
	for _, p := range ps.List {
		if p.Code == "pkg.duplicate-installed" {
			t.Fatalf("a locked copy is not a duplicate: %s", p.Claim)
		}
	}

	e.MustRun("save")
	links := archoLinks(t, e)
	if len(links) != 1 || !strings.EqualFold(links["_Archo_locked_5100_local"], mustReal(t, filepath.Join(library(e), "5100_local"))) {
		t.Fatalf("save must link exactly the plan's copy: %v", links)
	}

	e.MustRun("undo")
	if !inPlan(t, e, up) || inPlan(t, e, cp) {
		t.Fatal("undo must bring the original back in one step")
	}

	out = e.MustRun("pin", refOf(t, e, "Idle", ""))
	if !strings.Contains(out, "plan: unchanged") || inPlan(t, e, lockedAt(t, e, "5200_local")) {
		t.Fatalf("a mod that is not enabled leaves the plan alone:\n%s", out)
	}
	// A taken folder name gets a suffix instead of failing.
	if out := e.MustRun("pin", refOf(t, e, "Idle", source.Workshop)); !strings.Contains(out, "5200_local2") {
		t.Fatalf("name collision:\n%s", out)
	}
}

// 07 §5.3, §5.4: the upstream's snapshot differing from origin_snapshot raises mod.pinned to
// a warning; pin --update makes a new library folder and swaps it in; both copies coexist
// and save links only the one the plan uses.
func TestPinUpdate(t *testing.T) {
	t.Parallel()
	e, ws := pinFixture(t)
	e.MustRun("pin", refOf(t, e, "Lockable", ""))
	oldID := lockedAt(t, e, "5100_local")
	ix, _ := e.App.Index()
	old := ix.Ref(oldID)
	if out, code := e.Run("pin", old, "--update"); code == 0 || !strings.Contains(out, "nothing to update") {
		t.Fatalf("update with no upstream change: exit %d\n%s", code, out)
	}

	// No ACF time needed: the origin marker records what was copied.
	e.WriteFile(filepath.Join(ws, "Defs", "b.xml"), "<Defs><ThingDef><defName>B</defName></ThingDef></Defs>")
	scanNow(t, e)
	if got := problemCodes(t, e); got["mod.pinned"] != "warning" {
		t.Fatalf("upstream update: %v", got)
	}

	out := e.MustRun("pin", refOf(t, e, "Lockable", source.Workshop), "--update")
	for _, want := range []string{"new locked version copied to", "5100_local2", "+ defs/b.xml", "old copy: " + old + " stays", "replaces " + old} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}
	fresh := lockedAt(t, e, "5100_local2")
	if !inPlan(t, e, fresh) || inPlan(t, e, oldID) {
		t.Fatal("the new copy must replace the old one in the current plan")
	}
	if _, err := os.Stat(filepath.Join(library(e), "5100_local", "About", "About.xml")); err != nil {
		t.Fatal("the old copy must stay in the library")
	}
	e.MustRun("save")
	links := archoLinks(t, e)
	if len(links) != 1 || !strings.EqualFold(links["_Archo_locked_5100_local2"], mustReal(t, filepath.Join(library(e), "5100_local2"))) {
		t.Fatalf("only the plan's copy is linked: %v", links)
	}
	// Going back to the old copy is an ordinary swap; save relinks.
	ix, _ = e.App.Index()
	e.MustRun("swap", ix.Ref(fresh), ix.Ref(oldID))
	e.MustRun("save")
	if links := archoLinks(t, e); len(links) != 1 || links["_Archo_locked_5100_local"] == "" {
		t.Fatalf("after swapping back: %v", links)
	}
}

// 07 §5: a copy RimArcho made in Mods/ before the library existed moves into the library on
// pin --move-to-library (and on the first pin --update); nothing else leaves Mods/.
func TestPinLegacyMove(t *testing.T) {
	t.Parallel()
	e, ws := pinFixture(t)
	e.MustRun("pin", refOf(t, e, "Lockable", ""))
	// Make it look like an old copy: the folder sits in Mods/ (origin marker included).
	legacy := filepath.Join(e.Game, "Mods", "5100_local")
	e.Move(filepath.Join(library(e), "5100_local"), legacy)
	scanNow(t, e)
	ix, _ := e.App.Index()
	m := ix.ModAt(legacy)
	if m == nil || m.Kind != source.Local {
		t.Fatal("fixture: no legacy copy in Mods/")
	}
	if !inPlan(t, e, m.ID) {
		e.MustRun("swap", refOf(t, e, "Lockable", source.Workshop), ix.Ref(m.ID))
	}
	if got := problemCodes(t, e); got["mod.pinned"] != "info" {
		t.Fatalf("a legacy copy is a locked version too: %v", got)
	}

	out := e.MustRun("pin", ix.Ref(m.ID), "--move-to-library", "--dry-run")
	if !strings.Contains(out, "would move") || !strings.Contains(out, "renamed (same volume)") {
		t.Fatalf("dry run:\n%s", out)
	}
	if _, err := os.Stat(legacy); err != nil {
		t.Fatal("dry run moved the folder")
	}
	// The first pin --update moves it before copying.
	e.WriteFile(filepath.Join(ws, "Defs", "b.xml"), "<Defs><ThingDef><defName>B</defName></ThingDef></Defs>")
	scanNow(t, e)
	out = e.MustRun("pin", ix.Ref(m.ID), "--update")
	if !strings.Contains(out, "made before the lock library") || !strings.Contains(out, "5100_local2") {
		t.Fatalf("update with a legacy copy:\n%s", out)
	}
	if _, err := os.Stat(legacy); err == nil {
		t.Fatal("the legacy copy is still in Mods/")
	}
	if _, err := os.Stat(filepath.Join(library(e), "5100_local", ".rimarcho", "origin.json")); err != nil {
		t.Fatal("the legacy copy did not arrive in the library with its marker")
	}
	if !inPlan(t, e, lockedAt(t, e, "5100_local2")) {
		t.Fatal("the new copy must be in the current plan")
	}

	// Only RimArcho-made copies qualify.
	e.WriteMod(filepath.Join(e.Game, "Mods", "Mine"), testkit.Sample("tester.mine", "Mine"))
	scanNow(t, e)
	if out, code := e.Run("pin", refOf(t, e, "Mine", ""), "--move-to-library"); code == 0 || !strings.Contains(out, "only folders with .rimarcho/origin.json") {
		t.Fatalf("a plain Mods/ folder must not move: exit %d\n%s", code, out)
	}
}

// 07 §5.5: unpinning a library copy swaps the upstream back; the copy stays.
func TestUnpinLocked(t *testing.T) {
	t.Parallel()
	e, _ := pinFixture(t)
	e.MustRun("pin", refOf(t, e, "Lockable", ""))
	cp, up := lockedAt(t, e, "5100_local"), refID(t, e, "Lockable", source.Workshop)
	ix, _ := e.App.Index()
	out := e.MustRun("unpin", ix.Ref(cp), "--dry-run")
	if !strings.Contains(out, "dry run") || !inPlan(t, e, cp) {
		t.Fatalf("dry run:\n%s", out)
	}
	// The upstream ref works too.
	e.MustRun("unpin", ix.Ref(up))
	if !inPlan(t, e, up) || inPlan(t, e, cp) {
		t.Fatal("unpin must swap the upstream back into the current plan")
	}
	if _, err := os.Stat(filepath.Join(library(e), "5100_local")); err != nil {
		t.Fatal("the copy stays in the library")
	}
	if out := e.MustRun("unpin", ix.Ref(cp)); !strings.Contains(out, "nothing changed") {
		t.Fatalf("second unpin:\n%s", out)
	}
	if out, code := e.Run("unpin", refOf(t, e, "Idle", "")); code == 0 || !strings.Contains(out, "not pinned") {
		t.Fatalf("unpin of an unlocked mod: exit %d\n%s", code, out)
	}
}

// 09 §3: on a Mods/ volume without junctions (FAT, exFAT) save refuses with the existing
// reason and writes nothing; there is no copy fallback.
func TestPinNoJunctions(t *testing.T) {
	e, _ := pinFixture(t)
	e.MustRun("pin", refOf(t, e, "Lockable", ""))
	before := e.ReadModsConfig()
	prev := app.CreateLink
	app.CreateLink = func(link, target string) error {
		return &os.PathError{Op: "junction", Path: link, Err: errors.New("the file system does not support reparse points")}
	}
	t.Cleanup(func() { app.CreateLink = prev })
	out, code := e.Run("save")
	if code == 0 || !strings.Contains(out, "must support junctions") {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if e.ReadModsConfig() != before || len(archoLinks(t, e)) != 0 {
		t.Fatal("a refused save must change nothing")
	}
	if _, err := os.Stat(filepath.Join(e.Game, "Mods", "5100_local")); err == nil {
		t.Fatal("no copy fallback into Mods/")
	}
}

// 07 §5.2 step 6: pinning a Mod whose original is a plain Mods/ folder swaps the copy in;
// save then refuses with the --move-duplicates fix and, with it, moves the original into
// the lock library and links the copy (VM 2026-11-10: the plan stayed unchanged).
func TestPinPlainModsFolder(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Local"), testkit.Sample("tester.local", "Local"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.local")
	e.AddEnv(false)
	scanNow(t, e)
	up := refID(t, e, "Local", source.Local)
	out := e.MustRun("pin", refOf(t, e, "Local", ""))
	cp := lockedAt(t, e, "Local_local")
	if strings.Contains(out, "unchanged") || inPlan(t, e, up) || !inPlan(t, e, cp) {
		t.Fatalf("the plan must use the copy:\n%s", out)
	}
	// The save goes on with the original standing in, and says how to play the copy (09 §2).
	if out, code := e.Run("save"); code != 0 || !strings.Contains(out, "fix: archo save --move-duplicates") || !strings.Contains(out, "warning: Mods/Local holds another copy of Local") {
		t.Fatalf("save with the original still in Mods/ (%d):\n%s", code, out)
	}
	e.MustRun("save", "--move-duplicates")
	if _, err := os.Stat(filepath.Join(e.Game, "Mods", "Local")); err == nil {
		t.Fatal("the original is still a plain Mods/ folder")
	}
	if links := archoLinks(t, e); len(links) != 1 || !strings.EqualFold(links["_Archo_locked_Local_local"], mustReal(t, filepath.Join(library(e), "Local_local"))) {
		t.Fatalf("links: %v", links)
	}
}

// A folder standing in for a locked list Mod is one item on Can it run, "the game uses
// Mods/<folder>": not also "the game cannot load <Mod>" (disabling it would drop the Mod the
// game does load) and, before the next start removes RimArcho's link for it, not "Mods/
// holds <Mod> twice" (1.1.9 VM round).
func TestStandInIsTheOnlyItem(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Local"), testkit.Sample("tester.local", "Local"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.local")
	e.AddEnv(false)
	scanNow(t, e)
	e.MustRun("pin", refOf(t, e, "Local", ""))
	e.MustRun("save", "--move-duplicates")
	e.WriteMod(filepath.Join(e.Game, "Mods", "LocalOther"), testkit.Sample("tester.local", "Local"))
	scanNow(t, e)
	codes := func(when string) {
		t.Helper()
		out := e.MustRun("problems")
		if !strings.Contains(out, app.CodeCopyInTheWay) || strings.Contains(out, "pkg.duplicate-mods") || strings.Contains(out, "mod.unloadable") {
			t.Fatalf("%s:\n%s", when, out)
		}
		ps, err := e.App.Problems(false, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range view.BuildNeeds(e.App, ps.State, ps).Items {
			if strings.Contains(it.Title, "cannot load") || strings.Contains(it.Text, "twice") {
				t.Fatalf("%s: %q / %q", when, it.Title, it.Text)
			}
		}
	}
	codes("with RimArcho's link still beside the folder")
	if links := archoLinks(t, e); len(links) != 1 {
		t.Fatalf("links: %v", links)
	}
	e.MustRun("save")
	if links := archoLinks(t, e); len(links) != 0 {
		t.Fatalf("the save kept the link beside the folder: %v", links)
	}
	codes("after the save")
}

// TestRule11WorkshopVersionPlan: 11 §1 a version can be archived or
// selected in a plan. Neither action changes the original Steam folder.
func TestRule11WorkshopVersionPlan(t *testing.T) {
	e, ws := pinFixture(t)
	old := refID(t, e, "Lockable", source.Workshop)
	ref := refOf(t, e, "Lockable", source.Workshop)
	for _, swap := range []bool{false, true} {
		r, err := e.App.FixtureWorkshopVersion(ref, swap)
		if err != nil {
			t.Fatal(err)
		}
		if inPlan(t, e, old) == swap || inPlan(t, e, r.CopyMod.ID) != swap {
			t.Fatal("unexpected plan", swap)
		}
		if _, err := os.Stat(filepath.Join(ws, "revision.txt")); !os.IsNotExist(err) {
			t.Fatal("Steam copy changed")
		}
		if b, err := os.ReadFile(filepath.Join(r.Copy.Dir, "revision.txt")); err != nil || string(b) != "87" {
			t.Fatal(err)
		}
		if b, err := os.ReadFile(filepath.Join(r.Copy.Dir, ".rimarcho", "origin.json")); err != nil || !strings.Contains(string(b), "workshop_manifest") {
			t.Fatal(err)
		}
	}
}

// TestRule11WorkshopVersionTarget: 11 §1 the guarded switch only replaces
// the intended instance in the original plan. A replay never swaps back.
func TestRule11WorkshopVersionTarget(t *testing.T) {
	e, _ := pinFixture(t)
	ref := refOf(t, e, "Lockable", source.Workshop)
	before := mustLoadout(t, e.App)
	backup, err := e.App.FixtureWorkshopVersion(ref, false)
	if err != nil {
		t.Fatal(err)
	}
	old, target := backup.From.ID, backup.CopyMod.ID
	check := func(wantOld, wantTarget bool) {
		t.Helper()
		if inPlan(t, e, old) != wantOld || inPlan(t, e, target) != wantTarget {
			t.Fatal("wrong enabled instance")
		}
	}
	e.MustRun("plan", "new", "other", "--from", "current")
	e.MustRun("plan", "use", "other")
	if _, err := e.App.FixtureWorkshopSwitch(before, backup, false); err == nil {
		t.Fatal("switched a different plan")
	}
	check(true, false)
	e.MustRun("plan", "use", before.Plan.Name)
	e.MustRun("disable", ref)
	if _, err := e.App.FixtureWorkshopSwitch(before, backup, false); err == nil {
		t.Fatal("replaced a disabled instance")
	}
	check(false, false)
	e.MustRun("undo")
	if _, err := e.App.FixtureWorkshopSwitch(before, backup, true); !errors.Is(err, context.Canceled) {
		t.Fatal("ignored cancellation inside workspace guard", err)
	}
	check(true, false)
	for attempt := range 2 {
		r, err := e.App.FixtureWorkshopSwitch(before, backup, false)
		if err != nil || (r.Swap != nil) != (attempt == 0) {
			t.Fatal("expected exactly one switch", attempt, err)
		}
		check(false, true)
	}
	e.MustRun("undo")
	check(true, false)
	if _, err := os.Stat(backup.Copy.Dir); err != nil {
		t.Fatal("lost backup", err)
	}
}

type libraryWaitContext struct {
	context.Context
	fetched bool
	ready   chan struct{}
}

func (c *libraryWaitContext) Err() error {
	err := c.Context.Err()
	if c.fetched && c.ready != nil {
		close(c.ready) // the last pre-lock check has observed a live context
		c.ready = nil
	}
	return err
}

// TestRule11WorkshopVersionCancel: 11 §1 cancellation while acquiring the
// library lock must leave neither a new backup nor a workspace edit.
func TestRule11WorkshopVersionCancel(t *testing.T) {
	e, _ := pinFixture(t)
	ref := refOf(t, e, "Lockable", source.Workshop)
	before := mustLoadout(t, e.App)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ready := make(chan struct{})
	wait := &libraryWaitContext{Context: ctx, ready: ready}
	done := make(chan error, 1)
	unlock := accounts.Lock(e.App.LockDir())
	go func() {
		_, err := e.App.FixtureWorkshopVersionContext(wait, ref, true, func() { wait.fetched = true })
		done <- err
	}()
	select {
	case err := <-done:
		unlock()
		t.Fatal("did not reach library lock", err)
	case <-ready:
		cancel()
		unlock()
	}
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if !before.List.Equal(mustLoadout(t, e.App).List) {
		t.Fatal("changed plan after cancellation")
	}
	if _, err := os.Stat(e.App.LockDir()); !os.IsNotExist(err) {
		t.Fatal("created library after cancellation", err)
	}
}
