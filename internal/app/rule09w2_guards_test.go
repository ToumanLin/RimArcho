package app_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// rule09w2CmdEnv: loadoutEnv plus a SteamCMD Mod CmdOnly (deployable, linked into Mods/ on
// a write), launching directly.
func rule09w2CmdEnv(t *testing.T) *testkit.Env {
	t.Helper()
	e := loadoutEnv(t)
	e.WriteMod(filepath.Join(e.SteamCMD, "8888"), testkit.Sample("tester.cmd", "CmdOnly"))
	scanNow(t, e)
	e.MustRun("env", "set", "main", "--launch", "direct")
	return e
}

func rule09w2LaunchCount(t *testing.T, e *testkit.Env) int {
	t.Helper()
	var n int
	if err := e.App.Store.DB.QueryRow(`SELECT count(*) FROM launch`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// 09 §1: a pack launch plays in the pack's own user data folder (-savedatafolder) and leaves
// the Game Config's ModsConfig.xml and Saves folder untouched.
func TestRule09PackLeavesEnvironmentDataAlone(t *testing.T) {
	t.Parallel()
	e := packEnv(t)
	e.MustRun("disable", "pkg:gone.mod")
	e.MustRun("save")
	save := e.WriteSave("colony.rws", testkit.SaveSpec{})
	saveBefore, _ := os.ReadFile(save)
	e.MustRun("pack", "build", "first")
	cfg := e.ReadModsConfig()
	savesBefore, _ := os.ReadDir(e.SavesDir())
	e.MustRun("pack", "launch", "first")
	userdata := filepath.Join(e.App.PacksDir(), "first", "userdata")
	if len(e.Launched) != 1 || !strings.Contains(e.Launched[0], "-savedatafolder="+userdata) {
		t.Fatalf("launched %v, want -savedatafolder=%s", e.Launched, userdata)
	}
	if e.ReadModsConfig() != cfg {
		t.Error("the pack launch changed the Game Config's ModsConfig.xml")
	}
	savesAfter, _ := os.ReadDir(e.SavesDir())
	if after, _ := os.ReadFile(save); string(after) != string(saveBefore) || len(savesAfter) != len(savesBefore) {
		t.Errorf("the pack launch changed the Game Config's Saves (%d entries, was %d)", len(savesAfter), len(savesBefore))
	}
}

// 09 §2 step 1: an existing ModsConfig.xml that cannot be read refuses the launch before
// anything starts, asking the player to fix or remove it.
func TestRule09UnreadableModsConfigRefuses(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.MustRun("env", "set", "main", "--launch", "direct")
	e.WriteFile(e.ModsConfig, "<ModsConfigData><activeMods><li>broken")
	out, code := e.Run("launch")
	if code == 0 || !strings.Contains(out, "fix or remove the file first") {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if len(e.Launched) != 0 || rule09w2LaunchCount(t, e) != 0 {
		t.Fatal("a launch over an unreadable ModsConfig.xml started the game")
	}
	if got := e.ReadModsConfig(); got != "<ModsConfigData><activeMods><li>broken" {
		t.Fatalf("the unreadable file was overwritten:\n%s", got)
	}
}

// 09 §2 step 3: links are handled before ModsConfig.xml is written, so a failed link
// operation leaves the file unchanged. Not parallel: it replaces app.CreateLink.
func TestRule09FailedLinkLeavesModsConfig(t *testing.T) {
	e := rule09w2CmdEnv(t)
	e.MustRun("enable", refOf(t, e, "CmdOnly", ""))
	before := e.ReadModsConfig()
	prev := app.CreateLink
	app.CreateLink = func(link, target string) error { return errors.New("rule09w2: link refused") }
	t.Cleanup(func() { app.CreateLink = prev })
	if out, code := e.Run("launch"); code == 0 {
		t.Fatalf("launch with a failing link: exit 0\n%s", out)
	}
	if e.ReadModsConfig() != before || len(e.Launched) != 0 {
		t.Fatal("a failed link step still wrote ModsConfig.xml or started the game")
	}
}

// 09 §2: extra launch arguments are stored as env:<id>:launch_args, a JSON argv keeps its
// token boundaries, they come last on the command line, and the game starts in the game
// directory.
func TestRule09LaunchArgsJSONAppendedLast(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	own := filepath.Join(e.Root, "OwnData")
	e.MustRun("env", "set", "main", "--launch", "direct", "--user-data", own)
	e.MustRun("env", "set", "main", "--launch-args", `["-popupwindow","two words"]`)
	if got := e.App.Store.Meta("env:" + mustEnv(t, e) + ":launch_args"); got != `["-popupwindow","two words"]` {
		t.Fatalf("stored launch_args %q", got)
	}
	var argv []string
	var dir string
	e.App.Launcher = func(exe string, args []string, d string) error { argv, dir = args, d; return nil }
	e.MustRun("launch")
	if n := len(argv); n < 3 || argv[n-2] != "-popupwindow" || argv[n-1] != "two words" || !strings.HasPrefix(argv[0], "-savedatafolder=") {
		t.Fatalf("argv %q: want -savedatafolder first and the JSON argv last, tokens kept", argv)
	}
	if dir != e.Game {
		t.Fatalf("working directory %q, want the game directory", dir)
	}
}

// 09 §2: a Steam launch with no Steam client to start refuses with app.ErrSteamNotFound and
// suggests `archo env set --launch direct`; a direct launch without an executable names the
// folder it searched. Nothing is written either way.
func TestRule09MissingSteamOrExecutableRefuses(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	before := e.ReadModsConfig()
	e.MustRun("enable", refOf(t, e, "B", ""))
	_, err := e.App.Launch(false)
	if !errors.Is(err, app.ErrSteamNotFound) || !errors.Is(err, app.ErrLaunchBlocked) || !strings.Contains(err.Error(), "archo env set --launch direct") {
		t.Fatalf("Steam launch without Steam: %v", err)
	}
	e.MustRun("env", "set", "main", "--launch", "direct")
	os.Remove(filepath.Join(e.Game, "RimWorldWin64.exe"))
	os.Remove(filepath.Join(e.Game, "RimWorld.exe"))
	if _, err := e.App.Launch(false); err == nil || !strings.Contains(err.Error(), "no game executable in "+e.Game) {
		t.Fatalf("direct launch without an executable: %v", err)
	}
	if e.ReadModsConfig() != before || len(e.Launched) != 0 {
		t.Fatal("a refused launch wrote or started")
	}
}

// 09 §2: RimArcho never adds Core on launch; a list without Core is written without it
// (only Sort adds Core).
func TestRule09LaunchNeverAddsCore(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.MustRun("env", "set", "main", "--launch", "direct")
	e.MustRun("disable", "pkg:ludeon.rimworld")
	e.MustRun("launch")
	if got := e.ReadModsConfig(); strings.Contains(got, "<li>ludeon.rimworld</li>") || len(e.Launched) != 1 {
		t.Fatalf("launched %v; ModsConfig.xml:\n%s", e.Launched, got)
	}
}

// 09 §8 J8, §2: a ModsConfig.xml with an old version is rewritten with the game's version
// and does not block the launch.
func TestRule09OldModsConfigVersionRewritten(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	e.WriteModsConfig("1.0.2150 rev1", "ludeon.rimworld", "brrainz.harmony", "tester.a")
	scanNow(t, e)
	e.MustRun("env", "set", "main", "--launch", "direct")
	e.MustRun("launch")
	got := e.ReadModsConfig()
	if len(e.Launched) != 1 || !strings.Contains(got, "<version>1.6.4633 rev1261</version>") || strings.Contains(got, "1.0.2150") {
		t.Fatalf("launched %v; ModsConfig.xml:\n%s", e.Launched, got)
	}
}

// 09 §8 J12, §2: archo save writes ModsConfig.xml and the links but starts no process and
// records no launch.
func TestRule09SaveStartsNothing(t *testing.T) {
	t.Parallel()
	e := rule09w2CmdEnv(t)
	e.MustRun("enable", refOf(t, e, "CmdOnly", ""))
	e.MustRun("save")
	if !strings.Contains(e.ReadModsConfig(), "<li>tester.cmd</li>") || !source.IsLink(filepath.Join(e.Game, "Mods", "_Archo_steamcmd_8888")) {
		t.Fatal("save did not write the list and its link")
	}
	if len(e.Launched) != 0 || rule09w2LaunchCount(t, e) != 0 {
		t.Fatalf("save started %v or recorded %d launches", e.Launched, rule09w2LaunchCount(t, e))
	}
}

// 09 §8 H7, §5: unpinning a locked copy swaps the original back into the current plan only;
// the copy stays in the lock library and other plans that use it keep it.
func TestRule09UnpinSwapsOnlyCurrentPlan(t *testing.T) {
	t.Parallel()
	e, _ := pinFixture(t)
	e.MustRun("pin", refOf(t, e, "Lockable", ""))
	cp, up := lockedAt(t, e, "5100_local"), refID(t, e, "Lockable", source.Workshop)
	e.MustRun("plan", "new", "b", "--from", "current")
	ix, _ := e.App.Index()
	other := planList(t, e, "b")
	e.MustRun("unpin", ix.Ref(cp))
	if !inPlan(t, e, up) || inPlan(t, e, cp) {
		t.Fatal("unpin did not swap the original back into the current plan")
	}
	if got := planList(t, e, "b"); got != other {
		t.Fatalf("plan b changed: %q, was %q", got, other)
	}
	if _, err := os.Stat(filepath.Join(library(e), "5100_local")); err != nil {
		t.Fatal("the locked copy left the library")
	}
}

// 09 §3 "Pre-enable checks" (deploySet): an existing _Archo_ link's target that is no longer
// in the plan does not count as in Mods/ when the plan holds another Instance of the same
// package; the plan's own copy does.
func TestRule09StaleLinkTargetLeftOutForSamePackage(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	old := testkit.Sample("tester.cmd", "CmdOld")
	old.Files = map[string]string{"Defs/a.xml": "<Defs><ThingDef><defName>Old</defName></ThingDef></Defs>"}
	e.WriteMod(filepath.Join(e.SteamCMD, "8888"), old)
	e.WriteMod(filepath.Join(e.SteamCMD, "9999"), testkit.Sample("tester.cmd", "CmdNew"))
	scanNow(t, e)
	oldID, newID := refID(t, e, "CmdOld", ""), refID(t, e, "CmdNew", "")
	e.MustRun("enable", refOf(t, e, "CmdOld", ""))
	e.MustRun("save")
	if !source.IsLink(filepath.Join(e.Game, "Mods", "_Archo_steamcmd_8888")) {
		t.Fatal("no link for the old copy")
	}
	ix := mustIndex(t, e)
	e.MustRun("lineage", "merge", ix.LRef(ix.ByID[oldID].LineageID), ix.Ref(newID))
	if out, code := e.Run("swap", refOf(t, e, "CmdOld", ""), refOf(t, e, "CmdNew", "")); code != 0 {
		t.Fatalf("swap: exit %d\n%s", code, out)
	}
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	if st.Deployed(st.Ix.ByID[oldID]) || !st.Deployed(st.Ix.ByID[newID]) {
		t.Fatalf("deployed: old %v, new %v; want only the plan's copy", st.Deployed(st.Ix.ByID[oldID]), st.Deployed(st.Ix.ByID[newID]))
	}
}

// 09 §4 "Display": the window and the TUI (both read view.LiveTracker) name the Game Config
// actually running: a sibling's game blocks with its name and is never shown as the selected
// config's run, so it supplies no live error count.
func TestRule09LiveNamesTheRunningSibling(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	other := filepath.Join(e.Root, "Other", "RimWorld")
	e.WriteFile(filepath.Join(other, "RimWorldWin64.exe"), "")
	e.WriteFile(filepath.Join(other, "Version.txt"), "1.6.4633 rev1261\n")
	e.MustRun("env", "add", "second", "--game", other)
	e.MustRun("env", "use", "main")
	e.App.GameProbe = func(root string) *app.GameRun {
		if env.PathKey(root) == env.PathKey(other) {
			return &app.GameRun{PID: 4242, Exe: filepath.Join(other, "RimWorldWin64.exe"), Started: e.Now()}
		}
		return nil
	}
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	var tr view.LiveTracker
	l, err := tr.Update(e.App, st)
	if err != nil {
		t.Fatal(err)
	}
	if l.Running || l.Errors != 0 || !strings.Contains(l.Blocked, "Game Config second is running") {
		t.Fatalf("live for main while second runs: %+v", l)
	}
}

// 09 §4 "Display": when the selected config's game exits, the live view stops following
// (no longer running) and suggests analysing the run's log.
func TestRule09GameExitSuggestsLogAnalysis(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.HarmonyLogFixture()
	running := true
	e.App.GameProbe = func(root string) *app.GameRun {
		if running && env.PathKey(root) == env.PathKey(e.Game) {
			return &app.GameRun{PID: 7, Exe: filepath.Join(e.Game, "RimWorldWin64.exe"), Started: e.Now().Add(-time.Minute), ArgsKnown: true}
		}
		return nil
	}
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	var tr view.LiveTracker
	if l, err := tr.Update(e.App, st); err != nil || !l.Running {
		t.Fatalf("while running: %+v %v", l, err)
	}
	running = false
	l, err := tr.Update(e.App, st)
	if err != nil || l.Running || l.NewLog != view.T("analyse this run's log") {
		t.Fatalf("after exit: %+v %v", l, err)
	}
}

// 09 §2 step 6: a launch is recorded only after the game process started; a launcher that
// fails leaves no launch record.
func TestRule09FailedStartLeavesNoRecord(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.MustRun("env", "set", "main", "--launch", "direct")
	e.App.Launcher = func(string, []string, string) error { return errors.New("rule09w2: cannot start") }
	_, err := e.App.Launch(false)
	if n := rule09w2LaunchCount(t, e); n != 0 {
		t.Fatalf("a failed start left %d launch records", n)
	}
	if err == nil {
		t.Fatal("a failed start reported success")
	}
}

// 09 §2: -savedatafolder is appended only when the user data folder differs from the
// game's default, compared as normalized paths (a trailing separator does not count, nor case
// where the file system ignores it: Windows and macOS, not Linux).
func TestRule09SaveDataFolderComparedNormalized(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.MustRun("env", "set", "main", "--launch", "direct")
	def := e.App.DefaultUserData(e.Game)
	if def == "" {
		t.Fatal("no default user data folder")
	}
	spelled := def
	if runtime.GOOS != "linux" {
		spelled = strings.ToUpper(def[:1]) + strings.ToLower(def[1:])
		if spelled == def {
			spelled = strings.ToUpper(def)
		}
	}
	e.MustRun("env", "set", "main", "--user-data", spelled+string(filepath.Separator))
	cur, err := e.App.Env()
	if err != nil {
		t.Fatal(err)
	}
	if got := cur.UserDataRoot; got == def && runtime.GOOS != "linux" {
		t.Fatalf("the folder was stored as the default spelling %q; the test needs another spelling", got)
	}
	out := e.MustRun("launch", "--dry-run")
	if strings.Contains(out, "-savedatafolder") {
		t.Fatalf("the default folder spelled differently got -savedatafolder:\n%s", out)
	}
}

// 09 §4 "What is being played": without a command line, a pack is inferred from the latest
// launch record before the process start plus 1 minute, and only when that record is within
// 10 minutes of the start; otherwise the game plays the Game Config's list.
func TestRule09WhatRunsLaunchRecordWindows(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	en, err := e.App.Env()
	if err != nil {
		t.Fatal(err)
	}
	start := e.Now().Add(-24 * time.Hour)
	for _, c := range []struct {
		name   string
		offset time.Duration // record time relative to the process start
		pack   bool
	}{
		{"9 minutes before", -9 * time.Minute, true},
		{"11 minutes before", -11 * time.Minute, false},
		{"30 s after", 30 * time.Second, true},
		{"2 minutes after", 2 * time.Minute, false},
	} {
		// Each case an hour after the last: the earlier records are far outside the window.
		start = start.Add(time.Hour)
		if err := e.App.Store.AddLaunchRecord(&store.LaunchRecord{EnvID: en.ID, Started: start.Add(c.offset), Method: "pack:Big Pack", Command: "x"}); err != nil {
			t.Fatal(err)
		}
		w := e.App.WhatRuns(en, &app.GameRun{Started: start})
		if (w.Pack == "Big Pack") != c.pack || (c.pack && !w.Guess) {
			t.Errorf("%s: %+v, want pack %v (from the launch records)", c.name, w, c.pack)
		}
	}
}

// 09 §3: before writing to Mods/, RimArcho refuses when Mods/ holds or sits inside the
// RimArcho data directory.
func TestRule09RefusesModsOverlappingDataDir(t *testing.T) {
	t.Parallel()
	e := rule09w2CmdEnv(t)
	e.MustRun("enable", refOf(t, e, "CmdOnly", ""))
	before := e.ReadModsConfig()
	home := e.App.Home
	t.Cleanup(func() { e.App.Home = home })
	e.App.Home = filepath.Join(e.Game, "Mods", "rule09w2-data")
	// A data directory exists (the Unix launch lock opens it; a missing one reads as busy).
	e.MkdirAll(e.App.Home)
	out, code := e.Run("save")
	if code == 0 || !strings.Contains(out, "overlaps") {
		t.Fatalf("save into a Mods/ holding the data directory: exit %d\n%s", code, out)
	}
	if _, err := os.Lstat(filepath.Join(e.Game, "Mods", "_Archo_steamcmd_8888")); err == nil || e.ReadModsConfig() != before {
		t.Fatal("the refused save wrote to Mods/ or ModsConfig.xml")
	}
}
