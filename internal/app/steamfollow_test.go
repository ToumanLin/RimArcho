package app_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// reinstallSetup is a game with three subscribed Workshop Mods, all on the list, scanned.
// It returns each Mod's Instance ID by name.
func reinstallSetup(t *testing.T) (*testkit.Env, map[string]string) {
	t.Helper()
	e := setup(t, false)
	for i := 0; i < 3; i++ {
		id := fmt.Sprint(2000 + i)
		e.AddWorkshop(id, testkit.Sample("tester.w"+id, "W"+id))
	}
	scanNow(t, e)
	for i := 0; i < 3; i++ {
		e.MustRun("enable", fmt.Sprintf("pkg:tester.w%d", 2000+i))
	}
	e.MustRun("save")
	ids := map[string]string{}
	for _, m := range allMods(t, e) {
		ids[m.Name] = m.ID
	}
	return e, ids
}

// wantSameLive: every Mod is live with the Instance ID it had before the reinstall.
func wantSameLive(t *testing.T, e *testkit.Env, ids map[string]string) {
	t.Helper()
	mods := allMods(t, e)
	if len(mods) != len(ids) {
		t.Fatalf("instances = %d, want %d", len(mods), len(ids))
	}
	for _, m := range mods {
		if ids[m.Name] != m.ID || m.Status != identity.Live {
			t.Fatalf("%s: id %s status %s, want %s live", m.Name, m.ID, m.Status, ids[m.Name])
		}
	}
}

// writeLibraries makes libraryfolders.vdf in the Steam root list these libraries.
func writeLibraries(e *testkit.Env, libs ...string) {
	var b strings.Builder
	b.WriteString("\"libraryfolders\"\n{\n")
	for i, l := range libs {
		fmt.Fprintf(&b, "\t\"%d\"\n\t{\n\t\t\"path\"\t\t%q\n\t}\n", i, l)
	}
	b.WriteString("}\n")
	e.WriteFile(filepath.Join(e.Steam, "steamapps", "libraryfolders.vdf"), b.String())
}

// reinstallElsewhere: Steam uninstalled RimWorld from the first library and installed it
// again in lib2, with its Workshop items. leftEmpty: Steam left the old, emptied
// workshop/content/294100 behind.
func reinstallElsewhere(e *testkit.Env, lib2 string, leftEmpty bool) (game, ws string) {
	game = filepath.Join(lib2, "steamapps", "common", "RimWorld")
	ws = filepath.Join(lib2, "steamapps", "workshop", "content", env.WorkshopAppID)
	e.Move(e.Game, game)
	e.Move(filepath.Join(e.Steam, "steamapps", "workshop"), filepath.Join(lib2, "steamapps", "workshop"))
	if leftEmpty {
		e.MkdirAll(e.Workshop)
	}
	writeLibraries(e, e.Steam, lib2)
	return game, ws
}

func sourceRoot(t *testing.T, e *testkit.Env, kind source.Kind) *source.Source {
	t.Helper()
	srcs, err := e.App.Store.AllSources()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range srcs {
		if s.Kind == kind && s.Status != source.StatusRetired {
			return s
		}
	}
	t.Fatalf("no %s source", kind)
	return nil
}

// 03 §3.2 item 4 (Tieba 2026-12-06): RimWorld deleted and installed again through Steam, in
// another library. The next scan follows the game and its Workshop folder: no Mod becomes
// "Not installed", every Instance keeps its ID, and the scan says what it followed.
func TestReinstallInAnotherLibraryIsFollowed(t *testing.T) {
	t.Parallel()
	for _, leftEmpty := range []bool{false, true} {
		t.Run(fmt.Sprintf("old workshop folder left empty=%v", leftEmpty), func(t *testing.T) {
			e, ids := reinstallSetup(t)
			lib2 := filepath.Join(e.Root, "Lib2")
			game, ws := reinstallElsewhere(e, lib2, leftEmpty)
			if changed, err := e.App.ModFoldersChanged(); err != nil || !changed {
				t.Fatalf("ModFoldersChanged = %v, %v; want true (Steam moved the game)", changed, err)
			}
			out := e.MustRun("scan")
			if !strings.Contains(out, "Steam moved RimWorld to") || !strings.Contains(out, "Steam's Workshop folder is now") {
				t.Fatalf("scan does not say what it followed:\n%s", e.Scrub(out))
			}
			cur, _ := e.App.Env()
			if env.PathKey(cur.GameRoot) != env.PathKey(game) {
				t.Fatalf("game root %s, want %s", cur.GameRoot, game)
			}
			if s := sourceRoot(t, e, source.Workshop); env.PathKey(s.Root) != env.PathKey(ws) || s.Status != source.StatusOK {
				t.Fatalf("workshop source %s %s, want %s ok", s.Root, s.Status, ws)
			}
			wantSameLive(t, e, ids)
			st, err := e.App.Loadout()
			if err != nil {
				t.Fatal(err)
			}
			if miss := e.App.MissingMods(st); len(miss) != 0 {
				t.Fatalf("missing after the reinstall: %+v", miss)
			}
			if changed, _ := e.App.ModFoldersChanged(); changed {
				t.Fatal("ModFoldersChanged still true after the scan followed")
			}
		})
	}
}

// The game located by hand ("locate" in the window: folder set game:<id>) before Steam had
// downloaded the Workshop items: the Workshop folder follows once they arrive, and the
// Mods a scan in between turned into tombstones come back as themselves.
func TestReinstallWorkshopArrivesAfterGameLocated(t *testing.T) {
	t.Parallel()
	e, ids := reinstallSetup(t)
	lib2 := filepath.Join(e.Root, "Lib2")
	game := filepath.Join(lib2, "steamapps", "common", "RimWorld")
	hold := filepath.Join(e.Root, "hold")
	e.Move(e.Game, game)
	e.Move(e.Workshop, hold)
	e.MkdirAll(e.Workshop) // Steam emptied it
	writeLibraries(e, e.Steam, lib2)
	cur, _ := e.App.Env()
	e.MustRun("folder", "set", "game:"+cur.ID, game)
	sid := scanNow(t, e) // the Workshop is still downloading: the emptied folder is read
	wantKinds(t, eventsOf(t, e, sid), map[string]int{identity.EvDisappeared: 3})
	ws := filepath.Join(lib2, "steamapps", "workshop", "content", env.WorkshopAppID)
	e.Move(hold, ws)
	if changed, _ := e.App.ModFoldersChanged(); !changed {
		t.Fatal("ModFoldersChanged false after Steam's Workshop folder filled in another library")
	}
	sid = scanNow(t, e)
	wantKinds(t, eventsOf(t, e, sid), map[string]int{identity.EvReappeared: 3})
	wantSameLive(t, e, ids)
}

// Same library: the Workshop folder empty while Steam downloads again. A scan in that
// window turns the Mods into tombstones (they are gone); the next scan brings each back
// as itself (R1), nothing is followed, and nothing stays "Not installed".
func TestReinstallSamePathEmptyWindow(t *testing.T) {
	t.Parallel()
	e, ids := reinstallSetup(t)
	hold := filepath.Join(e.Root, "hold")
	e.Move(e.Workshop, hold)
	e.MkdirAll(e.Workshop)
	sid := scanNow(t, e)
	wantKinds(t, eventsOf(t, e, sid), map[string]int{identity.EvDisappeared: 3})
	e.Remove(e.Workshop)
	e.Move(hold, e.Workshop)
	r, err := e.App.Scan(false)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Followed) != 0 {
		t.Fatalf("followed %v in the same library", r.Followed)
	}
	wantKinds(t, eventsOf(t, e, r.ScanID), map[string]int{identity.EvReappeared: 3})
	wantSameLive(t, e, ids)
}

// The game folder gone and back at the same path (Game Config unchanged): while it is
// gone its folders are missing and nothing disappears; back, nothing changed.
func TestReinstallSamePathGoneAndBack(t *testing.T) {
	t.Parallel()
	e, ids := reinstallSetup(t)
	holdG, holdW := filepath.Join(e.Root, "holdg"), filepath.Join(e.Root, "holdw")
	e.Move(e.Game, holdG)
	e.Move(e.Workshop, holdW)
	sid := scanNow(t, e)
	wantKinds(t, eventsOf(t, e, sid), map[string]int{})
	e.Move(holdG, e.Game)
	e.Move(holdW, e.Workshop)
	sid = scanNow(t, e)
	wantKinds(t, eventsOf(t, e, sid), map[string]int{})
	wantSameLive(t, e, ids)
}

// libraryfolders.vdf changed: a library Steam no longer lists still holds the old Workshop
// folder with its Mods, and the game is still in it. RimArcho keeps it (the files are
// there); only a folder that holds no Mod is left for Steam's.
func TestLibraryListChangedKeepsAFolderWithMods(t *testing.T) {
	t.Parallel()
	e, ids := reinstallSetup(t)
	lib2 := filepath.Join(e.Root, "Lib2")
	other := filepath.Join(lib2, "steamapps", "workshop", "content", env.WorkshopAppID)
	e.WriteMod(filepath.Join(other, "3000"), testkit.Sample("tester.x", "X"))
	writeLibraries(e, lib2)
	if changed, _ := e.App.ModFoldersChanged(); changed {
		t.Fatal("ModFoldersChanged true while the registered Workshop folder still has its Mods")
	}
	r, err := e.App.Scan(false)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Followed) != 0 {
		t.Fatalf("followed %v", r.Followed)
	}
	wantSameLive(t, e, ids)
}

// A Steam Workshop folder whose items are mostly not the ones RimArcho knew (another
// account's subscriptions) is not taken silently: the re-binding waits for the answer.
func TestSteamWorkshopOfOtherItemsAsks(t *testing.T) {
	t.Parallel()
	e, _ := reinstallSetup(t)
	lib2 := filepath.Join(e.Root, "Lib2")
	e.Remove(e.Workshop)
	e.Move(e.Game, filepath.Join(lib2, "steamapps", "common", "RimWorld"))
	other := filepath.Join(lib2, "steamapps", "workshop", "content", env.WorkshopAppID)
	for i := 0; i < 5; i++ {
		e.WriteMod(filepath.Join(other, fmt.Sprint(4000+i)), testkit.Sample(fmt.Sprintf("tester.o%d", i), fmt.Sprintf("O%d", i)))
	}
	writeLibraries(e, e.Steam, lib2)
	out := e.MustRun("scan")
	if !strings.Contains(out, "archo env rebind src:workshop yes|no") {
		t.Fatalf("no question:\n%s", e.Scrub(out))
	}
	if s := sourceRoot(t, e, source.Workshop); s.Status != source.StatusRebindPending {
		t.Fatalf("workshop source %s, want rebind-pending", s.Status)
	}
	for _, m := range allMods(t, e) {
		if m.Status != identity.Live {
			t.Fatalf("%s became %s while the answer waits", m.Name, m.Status)
		}
	}
}

// A player with no Workshop Mods yet: the empty Workshop folder next to the game is
// Steam's; a leftover folder with Mods in another library is not followed.
func TestEmptyWorkshopNextToTheGameStays(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	scanNow(t, e)
	lib2 := filepath.Join(e.Root, "Lib2")
	e.WriteMod(filepath.Join(lib2, "steamapps", "workshop", "content", env.WorkshopAppID, "3000"), testkit.Sample("tester.x", "X"))
	writeLibraries(e, e.Steam, lib2)
	r, err := e.App.Scan(false)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Followed) != 0 {
		t.Fatalf("followed %v", r.Followed)
	}
	if s := sourceRoot(t, e, source.Workshop); env.PathKey(s.Root) != env.PathKey(e.Workshop) {
		t.Fatalf("workshop source moved to %s", s.Root)
	}
}

// 03 §4.2 on macOS: RimWorld 1.7.5041 moved Data/, Mods/ and Version.txt from beside
// RimWorld.app into it. The next look at the folders scans, and the scan follows: Core and
// the local Mods keep their records, and the game's version is known. Nothing moves in the
// middle of the update, while Data/Core is missing.
func TestRule03FollowsDataIntoTheMacBundle(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	e.WriteFile(filepath.Join(e.Game, "RimWorld.app", "Contents", "Info.plist"), "")
	e.WriteMod(filepath.Join(e.Game, "Mods", "Mine"), testkit.Sample("tester.mine", "Mine"))
	scanNow(t, e)
	ids := map[string]string{}
	for _, m := range allMods(t, e) {
		ids[m.Name] = m.ID
	}
	if len(ids) < 2 {
		t.Fatalf("Core and the local Mod are not both there: %v", ids)
	}
	app := filepath.Join(e.Game, "RimWorld.app")
	e.Remove(filepath.Join(e.Game, "Version.txt"))
	e.WriteFile(filepath.Join(app, "Version.txt"), "1.7.5041 rev1065\n")
	e.Move(filepath.Join(e.Game, "Mods"), filepath.Join(app, "Mods"))
	if notes, err := e.App.FollowSteam(); err != nil || len(notes) != 0 {
		t.Fatalf("moved during the update: %v %v", notes, err)
	}
	e.Move(filepath.Join(e.Game, "Data"), filepath.Join(app, "Data"))
	if ch, err := e.App.ModFoldersChanged(); err != nil || !ch {
		t.Fatalf("the update went unseen: %v %v", ch, err)
	}
	scanNow(t, e)
	wantSameLive(t, e, ids)
	if r := sourceRoot(t, e, source.Official).Root; r != filepath.Join(app, "Data") {
		t.Errorf("Data source %s", r)
	}
	if r := sourceRoot(t, e, source.Local).Root; r != filepath.Join(app, "Mods") {
		t.Errorf("Mods source %s", r)
	}
	if cur, err := e.App.Env(); err != nil || cur.GameVersion != "1.7.5041 rev1065" {
		t.Errorf("game version %+v %v", cur, err)
	}
	if ch, err := e.App.ModFoldersChanged(); err != nil || ch {
		t.Errorf("still changed after the scan: %v %v", ch, err)
	}
}
