package app_test

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

const resetVer = "1.6.4633 rev1261"

// resetEnv saves default v2 = Core, Harmony, A; B is installed and off, Royalty is
// installed and off.
func resetEnv(t *testing.T) *testkit.Env {
	t.Helper()
	e := loadoutEnv(t)
	e.WriteFile(filepath.Join(e.Steam, "steam.exe"), "")
	e.WriteMod(filepath.Join(e.Game, "Data", "Royalty"), testkit.Mod{PackageID: "ludeon.rimworld.royalty", Name: "Royalty"})
	scanNow(t, e)
	e.MustRun("disable", "pkg:gone.mod")
	e.MustRun("save")
	return e
}

func restart(t *testing.T, e *testkit.Env) {
	t.Helper()
	if err := e.App.Close(); err != nil {
		t.Fatal(err)
	}
	e.Open()
}

func question(t *testing.T, e *testkit.Env) *app.ResetQuestion {
	t.Helper()
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	if st.WS.Conflict != 0 {
		t.Fatalf("an ordinary conflict was set: v%d", st.WS.Conflict)
	}
	q, err := e.App.ResetQuestion(st)
	if err != nil {
		t.Fatal(err)
	}
	return q
}

func asked(t *testing.T, e *testkit.Env, version, kept int, outside app.ListContent) {
	t.Helper()
	q := question(t, e)
	if q == nil || q.Version != version || q.Kept != kept || q.Outside != outside {
		t.Fatalf("question %+v, want v%d, %d kept, outside %+v", q, version, kept, outside)
	}
}

func notAsked(t *testing.T, e *testkit.Env) {
	t.Helper()
	if q := question(t, e); q != nil {
		t.Fatalf("asked: %+v", q)
	}
}

func listIs(t *testing.T, e *testkit.Env, want string) {
	t.Helper()
	if got := joined(active(t, e)); got != want {
		t.Fatalf("list %s, want %s", got, want)
	}
}

// A reset never replaces the list, edited or not, and is recorded once. It sets no ordinary
// conflict, and the question stays after a restart, more syncs, edits and a switch of list.
func TestResetKeepsTheList(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		edited  bool
		list    []string
		outside app.ListContent
	}{
		{"clean, Core", false, []string{"ludeon.rimworld"}, app.ListContent{Core: 1}},
		{"edited, Core", true, []string{"ludeon.rimworld"}, app.ListContent{Core: 1}},
		// Odyssey is not installed here: it is official by its packageId.
		{"clean, Core and DLC", false, []string{"ludeon.rimworld", "ludeon.rimworld.royalty", "ludeon.rimworld.odyssey"}, app.ListContent{Core: 1, DLC: 2}},
		{"edited, empty", true, nil, app.ListContent{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := resetEnv(t)
			list, kept := "Core, Harmony, A", 2
			if c.edited {
				e.MustRun("enable", refOf(t, e, "B", ""))
				list, kept = "Core, Harmony, A, B", 3
			}
			st, _ := e.App.Loadout()
			before := *st.WS
			e.WriteModsConfig(resetVer, c.list...)
			out := e.MustRun("status")
			for _, want := range []string{"keep my list: archo loadout ignore-external", "use the game's list: archo loadout checkout v3"} {
				if !strings.Contains(out, want) {
					t.Fatalf("status lacks %q:\n%s", want, out)
				}
			}
			if strings.Contains(out, "loaded as") || strings.Contains(out, "pending:") {
				t.Fatalf("status:\n%s", out)
			}
			st, _ = e.App.Loadout()
			if *st.WS != before {
				t.Fatalf("the workspace changed: %+v, was %+v", *st.WS, before)
			}
			vs, _ := e.App.Store.Versions(mustPlan(t, e))
			if len(vs) != 3 || vs[0].Source != "external" {
				t.Fatalf("%d versions, newest %+v", len(vs), vs[0])
			}
			asked(t, e, 3, kept, c.outside)

			restart(t, e)
			scanNow(t, e)
			e.MustRun("status")
			asked(t, e, 3, kept, c.outside)
			if n := planVersions(t, e, "default"); n != 3 {
				t.Fatalf("recorded again: %d versions", n)
			}
			e.MustRun("disable", "pkg:tester.a")
			asked(t, e, 3, kept-1, c.outside)
			e.MustRun("undo")
			e.MustRun("plan", "new", "other", "--from", "current")
			e.MustRun("plan", "use", "other")
			notAsked(t, e) // the copy is another list
			if out := e.MustRun("status"); !strings.Contains(out, "archo plan use default") {
				t.Fatalf("status in another list:\n%s", out)
			}
			e.MustRun("plan", "use", "default")
			asked(t, e, 3, kept, c.outside)
			listIs(t, e, list)
		})
	}
}

// Lists with nothing to lose, and lists that still have something, keep the ordinary rules.
func TestNotAReset(t *testing.T) {
	t.Parallel()
	e := resetEnv(t)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Monitor"), testkit.Mod{PackageID: app.MonitorPackage, Name: "Monitor"})
	e.WriteMod(filepath.Join(e.Game, "Mods", "Looks"), testkit.Mod{PackageID: app.LooksPackage, Name: "Looks"})
	scanNow(t, e)
	step := func(version string, want string, packages ...string) {
		t.Helper()
		e.WriteModsConfig(resetVer, packages...)
		if out := e.MustRun("status"); !strings.Contains(out, "loaded as plan:default "+version) || strings.Contains(out, "question:") {
			t.Fatalf("status:\n%s", out)
		}
		listIs(t, e, want)
		notAsked(t, e)
	}
	// part of the list left, and RimArcho's own Mod still there
	step("v3", "Core, Harmony", "ludeon.rimworld", "brrainz.harmony")
	st, _ := e.App.Loadout()
	if from, to := e.App.DroppedByOutsideChange(st); from != 2 || to != 3 {
		t.Fatalf("the left the list card: v%d → v%d", from, to)
	}
	step("v4", "Core, Monitor", "ludeon.rimworld", app.MonitorPackage)
	// a list of official content and RimArcho's own Mods has nothing to keep
	step("v5", "Core, Monitor, Looks", "ludeon.rimworld", app.MonitorPackage, app.LooksPackage)
	step("v6", "Core, Royalty", "ludeon.rimworld", "ludeon.rimworld.royalty")
	step("v7", "Core", "ludeon.rimworld")
	// and an ordinary change of an edited list is still a conflict
	e.MustRun("enable", refOf(t, e, "B", ""))
	e.WriteModsConfig(resetVer, "ludeon.rimworld", "brrainz.harmony")
	if out := e.MustRun("status"); !strings.Contains(out, "kept as plan:default v8, not loaded") || strings.Contains(out, "question:") {
		t.Fatalf("an ordinary conflict:\n%s", out)
	}
}

// Official is what the game has in Data/, whatever a Mod calls itself.
func TestResetJudgesOfficialByTheGame(t *testing.T) {
	t.Parallel()
	e := resetEnv(t)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Fake"), testkit.Sample("ludeon.rimworld.fake", "Fake"))
	scanNow(t, e)
	st, _ := e.App.Loadout()
	if m := st.Ix.ByID[st.List[0].Instance]; m == nil || m.Kind != source.Official {
		t.Fatalf("Core is %+v", m)
	}
	e.WriteModsConfig(resetVer, "ludeon.rimworld", "ludeon.rimworld.fake")
	if out := e.MustRun("status"); !strings.Contains(out, "loaded as plan:default v3") {
		t.Fatalf("status:\n%s", out)
	}
}

// No save or launch writes either list while the question is open, whether it was open
// before or that very call finds it; a dry run says so too. Both answers then go through.
func TestResetStopsEveryWrite(t *testing.T) {
	t.Parallel()
	for _, argv := range [][]string{{"save", "--dry-run"}, {"save"}, {"launch", "--dry-run"}, {"launch"}} {
		for _, found := range []string{"before", "by the call"} {
			t.Run(strings.Join(argv, " ")+" "+found, func(t *testing.T) {
				t.Parallel()
				e := resetEnv(t)
				e.WriteModsConfig(resetVer, "ludeon.rimworld")
				file := e.ReadModsConfig()
				if found == "before" {
					e.MustRun("status")
				}
				out, code := e.Run(argv...)
				if code == 0 || !strings.Contains(out, "nothing was written") || !strings.Contains(out, "keep my list: archo loadout ignore-external") ||
					!strings.Contains(out, "use the game's list: archo loadout checkout v3") {
					t.Fatalf("%v: exit %d\n%s", argv, code, out)
				}
				if e.ReadModsConfig() != file || len(e.Launched) != 0 || planVersions(t, e, "default") != 3 {
					t.Fatalf("%v wrote or launched", argv)
				}
				listIs(t, e, "Core, Harmony, A")
			})
		}
	}
	e := resetEnv(t)
	e.WriteModsConfig(resetVer, "ludeon.rimworld")
	var re *app.ResetError
	if _, err := e.App.Save(false); !errors.As(err, &re) || !errors.Is(err, app.ErrResetQuestion) || re.Question.Version != 3 {
		t.Fatalf("Save: %v", err)
	}
	// Keep: the list as it is, no undo step, and a save puts it back in the game.
	steps := e.App.Store.StepCount(mustPlan(t, e), "undo")
	if out := e.MustRun("loadout", "ignore-external"); !strings.Contains(out, "v3") {
		t.Fatal(out)
	}
	notAsked(t, e)
	if n := e.App.Store.StepCount(mustPlan(t, e), "undo"); n != steps {
		t.Fatalf("keeping made %d undo steps", n-steps)
	}
	st, _ := e.App.Loadout()
	if n := len(e.App.Unwritten(st)); n != 2 {
		t.Fatalf("%d changes to save after keeping, want Harmony and A", n)
	}
	// the same file does not ask again, rewritten, after a restart or with another version
	e.WriteFile(e.ModsConfig, strings.ReplaceAll(e.ReadModsConfig(), "    <li>", "\t\t<li>"))
	restart(t, e)
	scanNow(t, e)
	notAsked(t, e)
	e.WriteModsConfig("1.6.9999 rev1", "ludeon.rimworld")
	e.MustRun("status")
	notAsked(t, e)
	listIs(t, e, "Core, Harmony, A")
	e.MustRun("save")
	if f := e.ReadModsConfig(); !strings.Contains(f, "brrainz.harmony") || !strings.Contains(f, "tester.a") {
		t.Fatalf("the kept list was not saved:\n%s", f)
	}
	notAsked(t, e)
	// a later reset asks again, though it holds the list kept over before
	e.WriteModsConfig(resetVer, "ludeon.rimworld")
	e.MustRun("status")
	if q := question(t, e); q == nil {
		t.Fatal("a later reset was not asked about")
	}
	listIs(t, e, "Core, Harmony, A")
	// Use: one undoable step, then the launch goes through with it.
	e.MustRun("loadout", "checkout", fmt.Sprintf("v%d", question(t, e).Version))
	notAsked(t, e)
	listIs(t, e, "Core")
	e.MustRun("undo")
	listIs(t, e, "Core, Harmony, A")
	notAsked(t, e)
	e.MustRun("redo")
	e.MustRun("launch")
	if len(e.Launched) != 1 || strings.Contains(e.ReadModsConfig(), "tester.a") {
		t.Fatalf("launched %v:\n%s", e.Launched, e.ReadModsConfig())
	}
	notAsked(t, e)
}

// A second outside change never replaces the kept list nor becomes a conflict; the question
// names the newest list, and using it takes that one. Going back ends the question.
func TestResetThenTheFileChangesAgain(t *testing.T) {
	t.Parallel()
	for _, edited := range []bool{false, true} {
		e := resetEnv(t)
		kept := e.ReadModsConfig()
		list, n := "Core, Harmony, A", 2
		e.WriteModsConfig(resetVer, "ludeon.rimworld")
		e.MustRun("status")
		if edited {
			e.MustRun("enable", refOf(t, e, "B", ""))
			list, n = "Core, Harmony, A, B", 3
		}
		e.WriteModsConfig(resetVer, "ludeon.rimworld", "ludeon.rimworld.royalty")
		e.MustRun("status")
		asked(t, e, 4, n, app.ListContent{Core: 1, DLC: 1})
		e.WriteModsConfig(resetVer, "ludeon.rimworld", "brrainz.harmony")
		out := e.MustRun("status")
		asked(t, e, 5, n, app.ListContent{Core: 1, Mods: 1})
		if !strings.Contains(out, "a list with 1 mod") {
			t.Fatalf("status:\n%s", out)
		}
		e.MustRun("status")
		listIs(t, e, list)
		if got := planVersions(t, e, "default"); got != 5 {
			t.Fatalf("%d versions, want one for each change", got)
		}
		// The kept file comes back with the same bytes RimArcho wrote.
		e.WriteFile(e.ModsConfig, kept)
		e.MustRun("status")
		notAsked(t, e)
		listIs(t, e, list)
		if got := planVersions(t, e, "default"); got != 6 {
			t.Fatalf("%d versions after going back", got)
		}
		st, _ := e.App.Loadout()
		if got := len(e.App.Unwritten(st)); edited && got != 1 || !edited && got != 0 {
			t.Fatalf("%d unsaved changes after going back (edited %v)", got, edited)
		}
		// A new reset after that asks again, and after a save the newest list can be used.
		e.WriteModsConfig(resetVer, "ludeon.rimworld")
		e.MustRun("status")
		asked(t, e, 7, n, app.ListContent{Core: 1})
		e.WriteModsConfig(resetVer, "ludeon.rimworld", "tester.b")
		e.MustRun("loadout", "checkout", "v7") // an older one settles nothing
		if q := question(t, e); q == nil || q.Version != 8 {
			t.Fatalf("after checking out an older list: %+v", q)
		}
		e.MustRun("loadout", "checkout", "v8")
		notAsked(t, e)
		listIs(t, e, "Core, B")
		e.MustRun("save")
	}
}

// After "keep my list" and before the save, the kept list coming back is no conflict.
func TestResetKeptThenTheFileComesBack(t *testing.T) {
	t.Parallel()
	e := resetEnv(t)
	kept := e.ReadModsConfig()
	e.WriteModsConfig(resetVer, "ludeon.rimworld")
	e.MustRun("loadout", "ignore-external")
	e.WriteFile(e.ModsConfig, kept)
	e.MustRun("status")
	notAsked(t, e)
	st, _ := e.App.Loadout()
	if n := len(e.App.Unwritten(st)); n != 0 {
		t.Fatalf("%d unsaved changes", n)
	}
	// and the next reset, the same file as before, is asked about
	e.WriteModsConfig(resetVer, "ludeon.rimworld")
	e.MustRun("status")
	asked(t, e, 5, 2, app.ListContent{Core: 1})
}

// An unloaded outside version the reset took the place of comes back with the file.
func TestResetOverAConflict(t *testing.T) {
	t.Parallel()
	e := resetEnv(t)
	e.MustRun("enable", refOf(t, e, "B", ""))
	e.WriteModsConfig(resetVer, "ludeon.rimworld", "brrainz.harmony")
	e.MustRun("status")
	if st, _ := e.App.Loadout(); st.WS.Conflict != 3 {
		t.Fatalf("conflict v%d", st.WS.Conflict)
	}
	e.WriteModsConfig(resetVer, "ludeon.rimworld")
	e.MustRun("status")
	asked(t, e, 4, 3, app.ListContent{Core: 1})
	e.WriteModsConfig(resetVer, "ludeon.rimworld", "brrainz.harmony")
	e.MustRun("status")
	st, _ := e.App.Loadout()
	if q, err := e.App.ResetQuestion(st); err != nil || q != nil || st.WS.Conflict != 5 {
		t.Fatalf("question %+v, conflict v%d, %v", q, st.WS.Conflict, err)
	}
	listIs(t, e, "Core, Harmony, A, B")
}

// An import that replaces the list settles the question, and one that adds to it does not.
// A list made the same as the game's has nothing to ask about; undoing that asks again.
func TestResetSettledAnotherWay(t *testing.T) {
	t.Parallel()
	e := resetEnv(t)
	file := filepath.Join(e.Root, "Night.txt")
	e.WriteFile(file, "ludeon.rimworld\ntester.b\n")
	e.WriteModsConfig(resetVer, "ludeon.rimworld")
	e.MustRun("disable", "pkg:tester.a", "pkg:brrainz.harmony")
	notAsked(t, e)
	e.MustRun("undo")
	asked(t, e, 3, 2, app.ListContent{Core: 1})
	il, err := app.ReadLoadoutFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.ApplyImport(il, "Night", true); err != nil {
		t.Fatal(err)
	}
	asked(t, e, 3, 3, app.ListContent{Core: 1})
	e.MustRun("loadout", "import", file)
	notAsked(t, e)
	e.MustRun("undo")
	notAsked(t, e)
	listIs(t, e, "Core, B, Harmony, A")
	e.MustRun("save")
}

// Two games share the folder: the question belongs to the plan that wrote the file. Another
// plan saves as before, and the question stays until it is answered.
func TestResetSharedUserData(t *testing.T) {
	t.Parallel()
	e := resetEnv(t)
	other := filepath.Join(e.Root, "Other", "RimWorld")
	e.WriteFile(filepath.Join(other, "Version.txt"), resetVer+"\n")
	e.WriteMod(filepath.Join(other, "Data", "Core"), testkit.Mod{PackageID: "ludeon.rimworld", Name: "Core"})
	e.MustRun("env", "add", "second", "--game", other, "--user-data", e.UserData, "--workshop", e.Workshop)
	e.MustRun("env", "use", "second")
	e.MustRun("scan")
	e.MustRun("plan", "new", "b", "--from", "current")
	e.MustRun("plan", "use", "b")
	bBefore := planList(t, e, "b")

	// Royalty is only in main's Data/, and main wrote the file.
	e.WriteModsConfig(resetVer, "ludeon.rimworld", "ludeon.rimworld.royalty")
	out := e.MustRun("status")
	if !strings.Contains(out, "env:main plan:default v3") || !strings.Contains(out, "archo plan use default") {
		t.Fatalf("status in second:\n%s", out)
	}
	notAsked(t, e)
	if planList(t, e, "b") != bBefore || planVersions(t, e, "b") != 1 || planVersions(t, e, "default") != 3 {
		t.Fatal("plan b was changed")
	}
	e.MustRun("save", "--dry-run")
	e.MustRun("save") // b is written, as today
	if !strings.Contains(e.ReadModsConfig(), "tester.a") {
		t.Fatal("b was not written")
	}
	e.MustRun("env", "use", "main")
	e.MustRun("plan", "use", "default")
	asked(t, e, 3, 2, app.ListContent{Core: 1, DLC: 1})
	listIs(t, e, "Core, Harmony, A")
	if out, code := e.Run("save"); code == 0 || !strings.Contains(out, "open question") {
		t.Fatalf("save: exit %d\n%s", code, out)
	}
	// Answered for the list without making it current, as Can it run's item does.
	e.MustRun("plan", "use", "b")
	if err := e.App.DismissConflict("default"); err != nil {
		t.Fatal(err)
	}
	e.MustRun("plan", "use", "default")
	notAsked(t, e)
	e.MustRun("save")
}

// Saving the kept list from another game leaves this game's file as it was, so there is
// still something to save here although the list equals its newest version.
func TestResetKeptListIsSavableInEveryGame(t *testing.T) {
	t.Parallel()
	e := resetEnv(t)
	other := filepath.Join(e.Root, "Other", "RimWorld")
	e.WriteFile(filepath.Join(other, "Version.txt"), resetVer+"\n")
	e.WriteMod(filepath.Join(other, "Data", "Core"), testkit.Mod{PackageID: "ludeon.rimworld", Name: "Core"})
	data := filepath.Join(e.Root, "OtherData")
	e.WriteFile(filepath.Join(data, "Config", "Prefs.xml"), "<PrefsData/>")
	e.MustRun("env", "add", "second", "--game", other, "--user-data", data, "--workshop", e.Workshop)
	e.WriteModsConfig(resetVer, "ludeon.rimworld")
	e.MustRun("loadout", "ignore-external")
	e.MustRun("env", "use", "second")
	e.MustRun("scan")
	e.MustRun("plan", "use", "default")
	e.MustRun("save")
	e.MustRun("env", "use", "main")
	e.MustRun("plan", "use", "default")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	if n := len(e.App.Unwritten(st)); n != 2 {
		t.Fatalf("%d changes to save in main, want Harmony and A", n)
	}
	e.MustRun("save")
	if st, _ = e.App.Loadout(); len(e.App.Unwritten(st)) != 0 {
		t.Fatal("still something to save")
	}
}

// Without a write record the question belongs to the current plan, whose list is kept; a
// deleted plan takes its question along, and its ID is free again.
func TestResetWithoutARecordAndPlanRemoval(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e) // imported, never written
	e.MustRun("plan", "new", "b", "--from", "current")
	e.MustRun("plan", "use", "b")
	before := joined(active(t, e))
	e.WriteModsConfig(resetVer, "ludeon.rimworld")
	e.MustRun("status")
	asked(t, e, 2, 3, app.ListContent{Core: 1})
	listIs(t, e, before)
	e.MustRun("plan", "use", "default")
	e.MustRun("plan", "remove", "b", "--yes")
	e.MustRun("plan", "new", "c", "--from", "current")
	e.MustRun("plan", "use", "c")
	notAsked(t, e)
}

// The file RimArcho wrote last is not what it holds after a reset, so nothing later takes
// the reset for RimArcho's own write.
func TestResetForgetsTheWrittenHash(t *testing.T) {
	t.Parallel()
	e := resetEnv(t)
	e.WriteModsConfig(resetVer, "ludeon.rimworld")
	e.MustRun("status")
	mcs, err := e.App.Store.ModsConfigStateAt(e.UserData)
	if err != nil {
		t.Fatal(err)
	}
	if len(mcs.Written) != 0 || !bytes.Equal(mcs.Seen, loadout.Hash([]byte(e.ReadModsConfig()))) || mcs.WriterVersion != 3 {
		t.Fatalf("record %+v", mcs)
	}
}

// One list in two games with their own user data: a question is about one game's file. The
// other game neither asks it nor answers it, and its own file follows the ordinary rules.
func TestResetIsPerGame(t *testing.T) {
	t.Parallel()
	e := resetEnv(t)
	other := filepath.Join(e.Root, "Other", "RimWorld")
	e.WriteFile(filepath.Join(other, "Version.txt"), resetVer+"\n")
	e.WriteMod(filepath.Join(other, "Data", "Core"), testkit.Mod{PackageID: "ludeon.rimworld", Name: "Core"})
	data := filepath.Join(e.Root, "OtherData")
	e.WriteFile(filepath.Join(data, "Config", "Prefs.xml"), "<PrefsData/>")
	e.MustRun("env", "add", "second", "--game", other, "--user-data", data, "--workshop", e.Workshop)
	e.MustRun("env", "use", "second")
	e.MustRun("scan")
	e.MustRun("plan", "use", "default")
	e.MustRun("save")
	mainFile, otherFile := e.ModsConfig, filepath.Join(data, "Config", "ModsConfig.xml")
	writeOther := func(active ...string) {
		e.ModsConfig = otherFile
		defer func() { e.ModsConfig = mainFile }()
		e.WriteModsConfig(resetVer, active...)
	}

	e.MustRun("env", "use", "main")
	e.WriteModsConfig(resetVer, "ludeon.rimworld")
	e.MustRun("status")
	q := question(t, e)
	if q == nil {
		t.Fatal("main's reset was not asked")
	}
	mainV := q.Version

	// The other game is not asked, saves, and its "keep" does not answer main's question.
	e.MustRun("env", "use", "second")
	notAsked(t, e)
	if out, code := e.Run("save"); code != 0 {
		t.Fatalf("save in second: exit %d\n%s", code, out)
	}
	e.MustRun("loadout", "ignore-external")
	e.MustRun("env", "use", "main")
	asked(t, e, mainV, 2, app.ListContent{Core: 1})

	// An ordinary change in the other game's menu is loaded, not held as a question.
	e.MustRun("env", "use", "second")
	writeOther("ludeon.rimworld", "brrainz.harmony")
	e.MustRun("status")
	notAsked(t, e)
	listIs(t, e, "Core, Harmony")

	// Each game resets; using main's list leaves the other game's question open.
	writeOther("ludeon.rimworld", "ludeon.rimworld.royalty")
	e.MustRun("status")
	q = question(t, e)
	if q == nil {
		t.Fatal("second's reset was not asked")
	}
	otherV := q.Version
	e.MustRun("env", "use", "main")
	asked(t, e, mainV, 1, app.ListContent{Core: 1})
	e.MustRun("loadout", "checkout", fmt.Sprintf("v%d", mainV))
	notAsked(t, e)
	e.MustRun("env", "use", "second")
	asked(t, e, otherV, 0, app.ListContent{Core: 1, DLC: 1})
}
