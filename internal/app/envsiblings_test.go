package app_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

func TestEnvSiblingsAddCloneAndSwitch(t *testing.T) {
	e := loadoutEnv(t)
	scanNow(t, e)
	original, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	main := original.Ix.Env
	// Include an edit newer than the last saved version.
	e.MustRun("disable", "pkg:tester.a")
	original, err = e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	e.WriteFile(filepath.Join(e.UserData, "Config", "Prefs.xml"), "<Prefs>source</Prefs>")
	e.WriteFile(filepath.Join(e.UserData, "Config", "notes.txt"), "not a setting")
	e.WriteFile(filepath.Join(e.UserData, "HugsLib", "settings.xml"), "<settings/>")
	e.WriteFile(filepath.Join(e.UserData, "Saves", "keep.rws"), "not copied")
	args := `-popupwindow "-savedatafolder=some old folder" -quicktest`
	if err := e.App.Store.SetMeta("env:"+main.ID+":launch_args", args); err != nil {
		t.Fatal(err)
	}
	// An unrelated global plan must not become the new config's current list.
	e.MustRun("plan", "new", "other")
	plansBefore, _ := e.App.Store.Plans()
	var scans, instances, sources int
	count := func() []int {
		t.Helper()
		result := []int{}
		for _, table := range []string{"scan", "instance", "source"} {
			var n int
			if err := e.App.Store.DB.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil {
				t.Fatal(err)
			}
			result = append(result, n)
		}
		return result
	}
	counts := count()
	scans, instances, sources = counts[0], counts[1], counts[2]
	dest := filepath.Join(e.Root, "clone-data")
	e.WriteFile(filepath.Join(dest, "Config", "Prefs.xml"), "<Prefs>destination</Prefs>")
	out := e.MustRun("env", "add", "clone", "--like", "main", "--user-data", dest)
	if !strings.Contains(out, "left -savedatafolder out") {
		t.Fatal(out)
	}
	clone, err := e.App.Store.EnvByName("clone")
	if err != nil || clone.GameID != main.GameID {
		t.Fatalf("installation not reused: %+v %v", clone, err)
	}
	if got := e.App.LaunchArgs(clone.ID); got != "-popupwindow -quicktest" || e.App.LaunchArgs(main.ID) != args {
		t.Fatalf("args clone: %q", got)
	}
	if got := count(); !reflect.DeepEqual(got, []int{scans, instances, sources}) {
		t.Fatalf("clone scanned or duplicated inventory: %v", got)
	}
	e.MustRun("env", "use", "clone")
	cloned, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	if cloned.Plan.ID != original.Plan.ID || !cloned.List.Equal(original.List) {
		t.Fatalf("clone workspace: %s %s", cloned.Plan.Name, cloned.List.Encode())
	}
	if plans, _ := e.App.Store.Plans(); len(plans) != len(plansBefore) {
		t.Fatal("adding a config created a list")
	}
	b, err := os.ReadFile(filepath.Join(dest, "Config", "Prefs.xml"))
	if err != nil || string(b) != "<Prefs>destination</Prefs>" {
		t.Fatalf("destination overwritten: %s %v", b, err)
	}
	for _, p := range []string{filepath.Join(dest, "Config", "ModsConfig.xml"), filepath.Join(dest, "Config", "notes.txt"), filepath.Join(dest, "Saves")} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("copied excluded path %s: %v", p, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dest, "HugsLib", "settings.xml")); err != nil {
		t.Fatal(err)
	}
	e.MustRun("env", "add", "empty", "--game", e.Game, "--saves", "own", "--new-list")
	empty, _ := e.App.Store.EnvByName("empty")
	before := e.ReadModsConfig()
	beforeLinks := linkNames(t, filepath.Join(e.Game, "Mods"))
	// Switching must work while the shared installation runs and do no physical work.
	e.App.GameProbe = func(string) *app.GameRun { return &app.GameRun{PID: 42, ArgsKnown: true, SaveData: main.UserDataRoot} }
	e.MustRun("env", "use", "empty")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	if st.Ix.Env.ID != empty.ID || st.Plan.ID == cloned.Plan.ID || len(st.List) == 0 {
		t.Fatalf("wrong Game Config/plan: %+v", st.Plan)
	}
	for _, en := range st.List {
		if m := st.Ix.ByID[en.Instance]; m == nil || m.Kind != source.Official {
			t.Fatalf("empty Game Config inherited a mod: %+v", en)
		}
	}
	e.MustRun("env", "use", "clone")
	st, err = e.App.Loadout()
	if err != nil || st.Ix.Env.ID != clone.ID || st.Plan.ID != cloned.Plan.ID {
		t.Fatalf("cache borrowed sibling context: %+v %v", st, err)
	}
	if !reflect.DeepEqual(count(), []int{scans, instances, sources}) || before != e.ReadModsConfig() || !reflect.DeepEqual(beforeLinks, linkNames(t, filepath.Join(e.Game, "Mods"))) {
		t.Fatal("sibling switch scanned, linked or wrote ModsConfig")
	}
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	out = e.MustRun("env", "list")
	if strings.Count(out, "game: "+e.Game) != 1 || !strings.Contains(out, "env:empty") || !strings.Contains(out, "env:clone") {
		t.Fatalf("grouping: %s", out)
	}
	if _, _, err := e.App.EnvSet("empty", app.EnvSpec{UserDataRoot: clone.UserDataRoot}); err == nil {
		t.Fatal("set accepted duplicate pair")
	}
	if _, _, err := e.App.EnvAdd("nested", app.EnvSpec{GameRoot: e.Game, UserDataRoot: filepath.Join(dest, "nested")}); err == nil {
		t.Fatal("nested sibling root accepted")
	}
	// An ignore is local even when inventory and enabled list are identical.
	if err := e.App.Store.SetIgnore(main.ID, &store.Ignore{Code: "synthetic", Key: "same", CreatedAt: e.Now()}); err != nil {
		t.Fatal(err)
	}
	ignores, err := e.App.Store.Ignores(clone.ID)
	if err != nil || len(ignores) != 0 {
		t.Fatalf("sibling inherited ignore: %+v %v", ignores, err)
	}
	e.MustRun("env", "remove", "main", "--yes")
	if got := count(); got[1] != instances || got[2] != sources {
		t.Fatalf("nonlast removal deleted inventory: %v", got)
	}
	if st, err := e.App.Loadout(); err != nil || st.Ix.Env.ID != clone.ID {
		t.Fatalf("noncurrent removal changed context: %+v %v", st, err)
	}
}

func TestEnvSiblingMoveAndReattach(t *testing.T) {
	e := loadoutEnv(t)
	scanNow(t, e)
	e.MustRun("env", "add", "sibling", "--game", e.Game, "--saves", "own")
	main, _ := e.App.Env()
	moved := filepath.Join(e.Root, "moved-game")
	e.Move(e.Game, moved)
	// the sibling moves too: without --yes env set only says so (03 §6.2)
	out := e.MustRun("env", "set", "main", "--game", moved)
	if sibling, _ := e.App.Store.EnvByName("sibling"); sibling.GameRoot == moved || !strings.Contains(out, "dry run") || !strings.Contains(out, "sibling") || !strings.Contains(out, "--yes") {
		t.Fatalf("installation move applied without --yes: %s", out)
	}
	out = e.MustRun("env", "set", "main", "--game", moved, "--yes")
	sibling, _ := e.App.Store.EnvByName("sibling")
	if sibling.GameRoot != moved || sibling.GameID != main.GameID || !strings.Contains(out, "env:sibling") {
		t.Fatalf("move did not follow installation: %+v %s", sibling, out)
	}
	otherGame := secondGame(e, "other-game")
	e.MustRun("env", "add", "other", "--game", otherGame, "--saves", "own")
	other, _ := e.App.Store.EnvByName("other")
	e.MustRun("env", "set", "sibling", "--game", otherGame)
	sibling, _ = e.App.Store.EnvByName("sibling")
	main, _ = e.App.Store.EnvByName("main")
	if sibling.GameID != other.GameID || main.GameRoot != moved || main.GameID == sibling.GameID {
		t.Fatalf("reattach moved another Game Config: %+v %+v", main, sibling)
	}
}

func TestSiblingSaveRecoversInterruptedTestJournal(t *testing.T) {
	e := loadoutEnv(t)
	scanNow(t, e)
	main, _ := e.App.Env()
	e.MustRun("env", "add", "sibling", "--game", e.Game, "--saves", "own")
	mods := filepath.Join(e.Game, "Mods")
	hidden := filepath.Join(e.Game, "_ArchoTestHidden", "restored")
	e.WriteFile(filepath.Join(hidden, "marker"), "restore")
	rec, _ := json.Marshal(map[string]any{"mods": mods, "links": []any{}, "hidden": []map[string]string{{"name": "restored", "to": hidden}}})
	journal := filepath.Join(e.Home, "tests", main.ID, "links.json")
	e.WriteFile(journal, string(rec))
	e.MustRun("env", "use", "sibling")
	if _, err := e.App.Save(false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(mods, "restored", "marker")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(journal); !os.IsNotExist(err) {
		t.Fatalf("journal retained: %v", err)
	}
}

func TestSiblingPackVisibilityAndOrigin(t *testing.T) {
	e := packEnv(t)
	e.MustRun("disable", "pkg:gone.mod")
	e.MustRun("pack", "build", "shared-pack")
	e.MustRun("env", "add", "sibling", "--game", e.Game, "--saves", "own")
	e.MustRun("env", "use", "sibling")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	packs, _, err := e.App.PacksOf(st.Ix.Env)
	if err != nil || len(packs) != 1 || packs[0].Env != "main" {
		t.Fatalf("pack visibility/origin: %+v %v", packs, err)
	}
	if out := e.MustRun("pack", "list"); !strings.Contains(out, "env main") {
		t.Fatal(out)
	}
	p, err := e.App.ReadPack("shared-pack")
	if err != nil || p.Env != "main" {
		t.Fatalf("manifest origin changed: %+v %v", p, err)
	}
}

func TestEnvAddListSelectionValidation(t *testing.T) {
	e := loadoutEnv(t)
	scanNow(t, e)
	e.MustRun("plan", "new", "fresh")
	e.MustRun("env", "add", "fresh", "--like", "main", "--new-list")
	fresh, _ := e.App.Store.EnvByName("fresh")
	plan, _ := e.App.Store.CurrentPlan(fresh.ID)
	if plan.Name != "fresh 2" {
		t.Fatalf("new list name: %s", plan.Name)
	}
	e.MustRun("env", "add", "selected", "--like", "main", "--list", "fresh")
	selected, _ := e.App.Store.EnvByName("selected")
	want, _ := e.App.Store.PlanByName("fresh")
	if e.App.Store.CurrentPlanID(selected.ID) != want.ID {
		t.Fatal("explicit list not selected")
	}
	for _, args := range [][]string{{"--list", "missing"}, {"--list", "fresh", "--new-list"}} {
		argv := append([]string{"env", "add", "invalid", "--like", "main"}, args...)
		if out, code := e.Run(argv...); code == 0 {
			t.Fatalf("accepted invalid list selection: %s", out)
		}
		if got, _ := e.App.Store.EnvByName("invalid"); got != nil {
			t.Fatal("invalid selection registered a config")
		}
	}
}

func TestEnvAddNewListBeforeFirstScan(t *testing.T) {
	e := testkit.New(t)
	e.WriteMod(filepath.Join(e.Game, "Data", "Biotech"), testkit.Sample("ludeon.rimworld.biotech", "Biotech"))
	e.WriteMod(filepath.Join(e.Game, "Data", "Royalty"), testkit.Sample("ludeon.rimworld.royalty", "Royalty"))
	e.MustRun("env", "add", "fresh", "--game", e.Game, "--saves", "own", "--new-list")
	plans, err := e.App.Store.Plans()
	if err != nil || len(plans) != 1 || plans[0].Name != "fresh" {
		t.Fatalf("initial plans: %+v %v", plans, err)
	}
	st, err := e.App.Loadout()
	if err != nil || len(st.List) != 3 {
		t.Fatalf("initial Core/DLC list: %+v %v", st, err)
	}
	for i, pkg := range []string{"ludeon.rimworld", "ludeon.rimworld.royalty", "ludeon.rimworld.biotech"} {
		if got := st.Ix.ByID[st.List[i].Instance].PackageID; got != pkg {
			t.Fatalf("official order: %s != %s", got, pkg)
		}
	}
}

// VM 2026-12-06 V2 bug 1: pointing one Game Config of an installation at a game folder no
// Game Config uses, while its siblings' game is still there, moves only that one: it gets
// an installation of its own, and the siblings keep theirs (03 §6.2).
func TestEnvSetLeavesSiblingsOnTheirGame(t *testing.T) {
	e := loadoutEnv(t)
	scanNow(t, e)
	e.MustRun("env", "add", "sibling", "--game", e.Game, "--saves", "own")
	before, _ := e.App.Store.EnvByName("sibling")
	otherGame := secondGame(e, "other-game")
	// step 1 of the VM report: main joins an installation another Game Config has
	e.MustRun("env", "add", "other", "--game", otherGame, "--saves", "own")
	if out := e.MustRun("env", "set", "main", "--game", otherGame); strings.Contains(out, "dry run") {
		t.Fatalf("a reattach that leaves a sibling needs no --yes: %s", out)
	}
	// step 2: back to a folder no installation has any more... here, a fresh game folder
	fresh := secondGame(e, "fresh-game")
	lines, err := e.App.EnvGameChangePreview("main", fresh)
	if err != nil || len(lines) != 1 || !strings.Contains(lines[0], "only Game Config main") {
		t.Fatalf("preview: %v %v", lines, err)
	}
	out := e.MustRun("env", "set", "main", "--game", fresh)
	main, _ := e.App.Store.EnvByName("main")
	other, _ := e.App.Store.EnvByName("other")
	sibling, _ := e.App.Store.EnvByName("sibling")
	if strings.Contains(out, "dry run") || main.GameRoot != fresh || other.GameRoot != otherGame || main.GameID == other.GameID {
		t.Fatalf("other Game Configs moved along: main %+v other %+v\n%s", main, other, out)
	}
	if sibling.GameRoot != e.Game || sibling.GameID != before.GameID {
		t.Fatalf("sibling changed: %+v", sibling)
	}
	srcs, err := e.App.Store.Sources(main.GameID)
	if err != nil {
		t.Fatal(err)
	}
	roots := map[source.Kind]string{}
	for _, s := range srcs {
		if s.EnvID == main.GameID {
			roots[s.Kind] = s.Root
		}
	}
	if roots[source.Official] != filepath.Join(fresh, "Data") || roots[source.Local] != filepath.Join(fresh, "Mods") {
		t.Fatalf("new installation's sources: %v", roots)
	}
	if g, err := e.App.Store.GameByID(main.GameID); err != nil || g == nil || g.GameRoot != fresh {
		t.Fatalf("game row: %+v %v", g, err)
	}
	if osrc, _ := e.App.Store.Sources(other.GameID); len(osrc) == 0 {
		t.Fatal("the other installation lost its sources")
	}
}

// VM 2026-12-06 V2 bug 2: `env rebind src:local` without --env refuses when the label waits
// in another installation than the current Game Config's, naming the Game Configs; --env
// picks one (03 §4.2).
func TestEnvRebindNamesTheInstallation(t *testing.T) {
	e := loadoutEnv(t)
	scanNow(t, e)
	otherGame := secondGame(e, "other-game")
	for i := 0; i < 5; i++ {
		e.WriteMod(filepath.Join(otherGame, "Mods", "Local"+string(rune('0'+i))), testkit.Sample("tester.l"+string(rune('0'+i)), "Local "+string(rune('0'+i))))
	}
	e.MustRun("env", "add", "other", "--game", otherGame, "--saves", "own")
	e.App.EnvName = "other" // the global --env (cmdline)
	e.MustRun("scan")
	e.App.EnvName = ""
	// other's game folder moves to a game whose Mods/ differ: its src:local waits
	elsewhere := secondGame(e, "elsewhere")
	for i := 0; i < 5; i++ {
		e.WriteMod(filepath.Join(elsewhere, "Mods", "Other"+string(rune('0'+i))), testkit.Sample("tester.o"+string(rune('0'+i)), "Other "+string(rune('0'+i))))
	}
	e.MustRun("env", "set", "other", "--game", elsewhere)
	other, _ := e.App.Store.EnvByName("other")
	pending := false
	srcs, _ := e.App.Store.Sources(other.GameID)
	for _, s := range srcs {
		pending = pending || s.Label == "local" && s.Status == source.StatusRebindPending
	}
	if !pending {
		t.Fatal("setup: other's src:local should wait for a re-binding")
	}
	out, code := e.Run("env", "rebind", "src:local", "no")
	if code == 0 || !strings.Contains(out, "env:other") || !strings.Contains(out, "--env") {
		t.Fatalf("rebind guessed the current Game Config's source: %d %s", code, out)
	}
	main, _ := e.App.Store.EnvByName("main")
	msrc, _ := e.App.Store.Sources(main.GameID)
	for _, s := range msrc {
		if s.EnvID == main.GameID && s.Status != source.StatusOK {
			t.Fatalf("main's source changed: %+v", s)
		}
	}
	e.App.EnvName = "other"
	out = e.MustRun("env", "rebind", "src:local", "no")
	if !strings.Contains(out, "new source") {
		t.Fatalf("rebind --env: %s", out)
	}
}
