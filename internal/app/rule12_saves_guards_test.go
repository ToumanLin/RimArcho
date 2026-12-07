package app_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// rule12s4Find finds a save by reference or fails the test.
func rule12s4Find(t *testing.T, e *testkit.Env, ref string) *app.Save {
	t.Helper()
	s, _, err := e.App.FindSave(ref)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// 12 §4.2, §4.3: packageIds compare without case and without the Workshop `_steam`
// suffix, so a save naming its Mods that way matches the list's version (rule 3) and has
// nothing to fix.
func TestRule12SteamSuffixAndCaseMatch(t *testing.T) {
	t.Parallel()
	e := savesFixture(t)
	// Older than the fixture's launch, so only rule 3 (same Mods) can match it.
	e.WriteSave("Steamy.rws", testkit.SaveSpec{Mods: []string{"Ludeon.RimWorld", "tester.alpha_steam", "TESTER.BETA"},
		ModTime: e.Now().Add(-4 * time.Hour)})
	s := rule12s4Find(t, e, "Steamy")
	if s.Match != app.MatchMods || s.Plan == nil || s.Plan.Name != "default" {
		t.Fatalf("match %q plan %+v", s.Match, s.Plan)
	}
	c, err := e.App.CheckSave(s)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Issues) != 0 || len(c.ListOnly) != 0 {
		t.Fatalf("issues %v list-only %+v", issueKinds(c), c.ListOnly)
	}
}

// 12 §4.1 rule 3: saves group by file name without trailing numbers and separators; an
// autosave joins the colony in its folder whose save has the same Mods and is nearest in
// time, else the folder's "Autosaves" group.
func TestRule12ColonyGroupingByNameAndAutosave(t *testing.T) {
	t.Parallel()
	e := savesFixture(t)
	now := e.Now()
	same := []string{"ludeon.rimworld", "tester.alpha", "tester.beta"}
	for i, f := range []string{"Ice.rws", "Ice_03.rws", "Ice-2.rws", "Ice 7.rws"} {
		e.WriteSave(f, testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "tester.beta"}, ModTime: now.Add(-time.Duration(5+i) * time.Hour)})
	}
	// Same Mods as Tundra (-2h), Ashfall's Landing (-3h) and Broken (-10m): Landing is nearest.
	e.WriteSave("Autosave-2.rws", testkit.SaveSpec{Mods: same, ModTime: now.Add(-170 * time.Minute)})
	// Mods no other save has: the Autosaves group.
	e.WriteSave("Autosave-3.rws", testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "tester.lonely"}, ModTime: now.Add(-9 * time.Hour)})
	l, err := e.App.ListSaves()
	if err != nil {
		t.Fatal(err)
	}
	colony := func(name string) *app.Colony {
		t.Helper()
		s, err := l.Find(name)
		if err != nil {
			t.Fatal(err)
		}
		return s.Colony
	}
	ice := colony("Ice")
	for _, n := range []string{"Ice_03", "Ice-2", "Ice 7"} {
		if c := colony(n); c != ice {
			t.Fatalf("%s is in colony %q, not %q", n, c.Name, ice.Name)
		}
	}
	if ice.Name != "Ice" || len(ice.Saves) != 4 {
		t.Fatalf("Ice colony: %q with %d saves", ice.Name, len(ice.Saves))
	}
	if c := colony("Autosave-2"); c.Name != "Ashfall" {
		t.Fatalf("Autosave-2 joined %q, want the nearest same-Mods colony Ashfall", c.Name)
	}
	if c := colony("Autosave-3"); c.Name != "Autosaves" || len(c.Saves) != 1 {
		t.Fatalf("Autosave-3 joined %q (%d saves), want Autosaves", c.Name, len(c.Saves))
	}
}

// 12 §4.4 Copy: the copy is `<name> (copy).rws` in the same folder and keeps the
// original's modification time, so it sorts beside the original.
func TestRule12CopyKeepsModTime(t *testing.T) {
	t.Parallel()
	e := savesFixture(t)
	s := rule12s4Find(t, e, "Tundra")
	to, err := e.App.CopySave(s)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(to) != filepath.Dir(s.Path) || filepath.Base(to) != "Tundra (copy).rws" {
		t.Fatalf("copied to %s", to)
	}
	fi, err := os.Stat(to)
	if err != nil {
		t.Fatal(err)
	}
	if !fi.ModTime().Equal(s.ModTime) {
		t.Fatalf("copy time %v, original %v", fi.ModTime(), s.ModTime)
	}
}

// 12 §4.4: while the game runs, rename is refused ("the game is running"); copies and
// backups still work (read-only access to the source).
func TestRule12GameRunningRefusesRenameOnly(t *testing.T) {
	t.Parallel()
	e := savesFixture(t)
	e.App.GameProbe = func(string) *app.GameRun { return &app.GameRun{PID: 9} }
	s := rule12s4Find(t, e, "Tundra")
	if _, err := e.App.RenameSave(s, "Renamed"); !errors.Is(err, app.ErrGameRunning) {
		t.Fatalf("rename while the game runs: %v", err)
	}
	if _, err := os.Stat(s.Path); err != nil {
		t.Fatal("the refused rename moved the save:", err)
	}
	if _, err := e.App.CopySave(s); err != nil {
		t.Fatalf("copy while the game runs: %v", err)
	}
	if r, err := e.App.BackupSaves([]*app.Save{s}, true, ""); err != nil || !r.Done || len(r.Errs) != 0 {
		t.Fatalf("backup while the game runs: %+v %v", r, err)
	}
}

// 12 §4.4 automatic copy: the copy is staged in `.auto-*` and renamed to `<time>`, or
// `<time>-2` when a backup already has that name; a staging folder older than an hour is
// deleted by the next copy, a fresh one is kept.
func TestRule12LaunchCopyFolderNames(t *testing.T) {
	t.Parallel()
	e, saves := launchCopyEnv(t)
	root := filepath.Join(e.Home, "backups", "saves")
	stamp := e.Now().In(e.App.Loc).Format("20060102-150405")
	e.WriteFile(filepath.Join(root, stamp, "A.rws"), "the player's backup")
	e.WriteFile(filepath.Join(root, ".auto-old-1", "B.rws"), "cut short long ago")
	e.WriteFile(filepath.Join(root, ".auto-fresh-1", "B.rws"), "being copied")
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(filepath.Join(root, ".auto-old-1"), old, old); err != nil {
		t.Fatal(err)
	}
	r := e.App.LaunchCopy(saves)
	if r.Err != nil || r.Dir != filepath.Join(root, stamp+"-2") {
		t.Fatalf("copy: %+v, want %s-2", r, stamp)
	}
	if b, err := os.ReadFile(filepath.Join(root, stamp, "A.rws")); err != nil || string(b) != "the player's backup" {
		t.Fatalf("the player's backup: %q %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(root, ".auto-old-1")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("an old staging folder stayed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".auto-fresh-1")); err != nil {
		t.Fatalf("a fresh staging folder was deleted: %v", err)
	}
	for _, de := range rule12s4Entries(t, root) {
		if strings.HasPrefix(de, ".auto-") && de != ".auto-fresh-1" {
			t.Fatalf("the copy left its staging folder %s", de)
		}
	}
}

// rule12s4Entries lists dir's entry names.
func rule12s4Entries(t *testing.T, dir string) []string {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, de := range ents {
		out = append(out, de.Name())
	}
	return out
}

// 12 §4.2 rule 2: a save matches the latest launch before it, not an earlier one, and a
// pack's launch does not match a save in a game folder (packs save in their own folder).
func TestRule12PackLaunchDoesNotMatchGameFolderSave(t *testing.T) {
	t.Parallel()
	e := savesFixture(t)
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	// Between Tundra 2 (-30m) and its autosave (-20m), a pack of the same plan was launched.
	if err := e.App.Store.AddLaunchRecord(&store.LaunchRecord{EnvID: st.Ix.Env.ID, PlanID: st.Plan.ID, Started: e.Now().Add(-25 * time.Minute).UTC(),
		Method: "pack:P1", Command: "RimWorldWin64.exe", Fingerprint: app.ListFingerprint(st.List)}); err != nil {
		t.Fatal(err)
	}
	if s := rule12s4Find(t, e, "Tundra 2"); s.Match != app.MatchLaunch {
		t.Fatalf("Tundra 2, saved before the pack's launch: %q", s.Match)
	}
	if s := rule12s4Find(t, e, "Autosave-1"); s.Match == app.MatchLaunch || s.Match == app.MatchPack {
		t.Fatalf("a game-folder save after a pack's launch matched %q", s.Match)
	}
}

// 12 §4.4: `saves fix --launch` does not launch a malformed save, as for a cut-off one.
func TestRule12FixLaunchRefusesMalformed(t *testing.T) {
	t.Parallel()
	e := savesFixture(t)
	e.MustRun("env", "set", "main", "--launch", "direct")
	e.WriteSave("Bad.rws", testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "tester.alpha", "tester.beta"}, Body: "<oops></nope>",
		ModTime: e.Now().Add(-5 * time.Hour)})
	if err := e.App.RunSavesIndex("", []string{"Bad"}, nil); err != nil {
		t.Fatal(err)
	}
	if c := checkNamed(t, e, "Bad"); c.Level != app.LevelError || c.Issues[0].Kind != app.IssueMalformed {
		t.Fatalf("not malformed: %v", issueKinds(c))
	}
	out, _ := e.Run("saves", "fix", "Bad", "--launch")
	if len(e.Launched) != 0 {
		t.Fatalf("launched a malformed save:\n%s", out)
	}
}
