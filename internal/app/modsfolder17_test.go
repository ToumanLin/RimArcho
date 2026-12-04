package app_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 09 §3: RimWorld 1.7 ships no Mods/ folder, and Steam removes an empty one when it updates
// a 1.6 game to 1.7 (seen on public 1.7.5028, 2026-12-03). The scan reads the missing folder as
// empty; the first write that links a Mod creates Mods/ (only that folder) instead of
// failing "cannot link ... the Mods/ volume must support junctions".
func TestLinkDeploymentCreatesMissingModsFolder(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	cmdDir := filepath.Join(e.SteamCMD, "8888")
	e.WriteMod(cmdDir, testkit.Sample("tester.cmd", "CmdOnly"))
	mods := filepath.Join(e.Game, "Mods")
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5028 rev893")
	if err := os.RemoveAll(mods); err != nil {
		t.Fatal(err)
	}
	scanNow(t, e)
	if out := e.MustRun("status"); strings.Contains(out, "root missing") {
		t.Fatalf("a game without Mods/ is no missing source:\n%s", out)
	}
	e.MustRun("enable", refOf(t, e, "CmdOnly", ""))
	if out := e.MustRun("save", "--dry-run"); !strings.Contains(out, "+ _Archo_steamcmd_8888") {
		t.Fatalf("dry run does not list the link:\n%s", out)
	}
	if _, err := os.Lstat(mods); !os.IsNotExist(err) {
		t.Fatal("a dry run created Mods/")
	}
	e.MustRun("save")
	if !source.IsLink(filepath.Join(mods, "_Archo_steamcmd_8888")) {
		t.Fatal("save did not create Mods/ and the link")
	}
}

// The folder is created only inside an existing game folder.
func TestLinkDeploymentNeedsTheGameFolder(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	e.WriteMod(filepath.Join(e.SteamCMD, "8888"), testkit.Sample("tester.cmd", "CmdOnly"))
	scanNow(t, e)
	e.MustRun("enable", refOf(t, e, "CmdOnly", ""))
	gone := e.Game + "-gone"
	if err := os.Rename(e.Game, gone); err != nil {
		t.Fatal(err)
	}
	defer os.Rename(gone, e.Game)
	if out, code := e.Run("save"); code == 0 {
		t.Fatalf("save without a game folder succeeded:\n%s", out)
	}
	if _, err := os.Stat(e.Game); !os.IsNotExist(err) {
		t.Fatal("the game folder was created")
	}
}

// subscribe local (16 §2.9) also creates a missing Mods/; its dry run names the folder
// without creating it.
func TestInstallLocalModCreatesModsFolder(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.WriteModsConfig("1.7.5028 rev893", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	mods := filepath.Join(e.Game, "Mods")
	if err := os.RemoveAll(mods); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(e.Root, "Downloads", "Colony Tweaks")
	e.WriteMod(src, testkit.Sample("tester.tweaks", "Colony Tweaks"))
	dry, err := e.App.InstallLocalMod(src, true)
	if err != nil || dry.Items[0].Folder != filepath.Join(mods, "Colony Tweaks") {
		t.Fatalf("dry run: %+v %v", dry, err)
	}
	if _, err := os.Lstat(mods); !os.IsNotExist(err) {
		t.Fatal("a dry run created Mods/")
	}
	if op, err := e.App.InstallLocalMod(src, false); err != nil || op.Items[0].Result != "installed" {
		t.Fatalf("install: %+v %v", op, err)
	}
	if _, err := os.Stat(filepath.Join(mods, "Colony Tweaks", "About", "About.xml")); err != nil {
		t.Fatal("the Mod is not in the new Mods folder:", err)
	}

	// Without the game folder neither the dry run nor the install promises or makes Mods/.
	gone := e.Game + "-gone"
	if err := os.Rename(e.Game, gone); err != nil {
		t.Fatal(err)
	}
	defer os.Rename(gone, e.Game)
	for _, dry := range []bool{true, false} {
		if _, err := e.App.InstallLocalMod(src, dry); err == nil || !strings.Contains(err.Error(), "game folder") {
			t.Fatalf("dry=%v without a game folder: %v", dry, err)
		}
	}
	if _, err := os.Stat(e.Game); !os.IsNotExist(err) {
		t.Fatal("the game folder was created")
	}
}

// 04 §1.6: Steam updates the game (1.6 to 1.7 on 2026-12-03) without any Mod folder changing.
// The window's folder check sees the new Version.txt and rescans; until then archo status
// warns that its checks use the old version.
func TestGameUpdateIsAFolderChange(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	if foldersChanged(t, e) {
		t.Fatal("changed right after a scan")
	}
	if out := e.MustRun("status"); strings.Contains(out, "updated to") {
		t.Fatalf("status warns before any update:\n%s", out)
	}
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5028 rev893")
	if !foldersChanged(t, e) {
		t.Fatal("a game update is not noticed")
	}
	out := e.MustRun("status")
	if !strings.Contains(out, "warning: the game was updated to 1.7.5028 rev893 since the last scan; checks still use 1.6") || !strings.Contains(out, "archo scan") {
		t.Fatalf("status:\n%s", out)
	}
	scanNow(t, e)
	if foldersChanged(t, e) {
		t.Fatal("still changed after the rescan")
	}
	if out := e.MustRun("status"); strings.Contains(out, "updated to") || !strings.Contains(out, "RimWorld 1.7.5028 rev893") {
		t.Fatalf("status after the rescan:\n%s", out)
	}
}

// 06 §4, 03 §6.3: every 1.7 game writes the default folder's Logs/Player.log, whatever its
// -savedatafolder. Once Steam's game is 1.7 too, a second 1.7 Game Config (a copy, a download,
// an own-folder config) overwrites the Steam config's log. Waylith's header names the game it
// started (`Command:`), so the log belongs to that game, not to the newest launch before it
// (VM 2026-12-03: the Steam config called the other config's log "current").
func TestWaylithLogOwnerFromCommandLine(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5028 rev893")
	scanNow(t, e)
	other := filepath.Join(e.Root, "Games", "RimWorld 1.7 copy")
	e.WriteFile(filepath.Join(other, "RimWorld.exe"), "")
	e.WriteFile(filepath.Join(other, "Version.txt"), "1.7.5014 rev1195\n")
	e.MustRun("env", "add", "copy17", "--game", other, "--user-data", filepath.Join(e.Root, "own17"))
	e.MustRun("env", "use", "main")
	main, _ := e.App.Store.EnvByName("main")
	if err := e.App.Store.AddLaunchRecord(&store.LaunchRecord{EnvID: main.ID, Started: e.Now().Add(-30 * time.Minute), Method: "direct"}); err != nil {
		t.Fatal(err)
	}
	own17 := filepath.Join(e.Root, "own17")
	// The header of a run of game with the data folder data ("" the default).
	headerData := func(game, data string) string {
		arg := ""
		if data != "" {
			arg = " -savedatafolder=" + data
		}
		return "=== Waylith log ===\nStarted:   2026-12-03 15:52:12.641 -08:00\nVersion:   1.7.5014.1195\n" +
			"Log file:  " + filepath.Join(e.UserData, "Logs", "Player.log") + "\n" +
			"Command:   " + filepath.Join(game, "RimWorld.dll") + arg + " -quicktest\n\n" +
			"2026-12-03 15:52:13.000 ERROR [Verse] Exception ticking CopyPawn: System.NullReferenceException: copy-only\n"
	}
	header := func(game string) string { // copy17 runs with own17, main with the default
		if sameDir(game, e.Game) {
			return headerData(game, "")
		}
		return headerData(game, own17)
	}
	log := filepath.Join(e.UserData, "Logs", "Player.log")
	writeLogAt(t, e, log, header(other), e.Now())
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	if err := e.App.CheckLogOwner(st, log); err == nil || !strings.Contains(err.Error(), "copy17") {
		t.Fatalf("the other game's log is not excluded: %v", err)
	}
	if out := e.MustRun("status"); strings.Contains(out, "current (from the launch") || strings.Contains(out, "CopyPawn") {
		t.Fatalf("status claims the other game's run:\n%s", out)
	}
	writeLogAt(t, e, log, header(e.Game), e.Now())
	if err := e.App.CheckLogOwner(st, log); err != nil {
		t.Fatalf("its own log: %v", err)
	}

	// The other game reached through a junction is still that game.
	alias := filepath.Join(e.Root, "alias17")
	e.Junction(alias, other)
	writeLogAt(t, e, log, header(alias), e.Now())
	if err := e.App.CheckLogOwner(st, log); err == nil || !strings.Contains(err.Error(), "copy17") {
		t.Fatalf("a junction to the other game: %v", err)
	}
	// A folder no Game Config has (the game moved since): the newest 1.7 launch decides.
	copy17, _ := e.App.Store.EnvByName("copy17")
	if err := e.App.Store.AddLaunchRecord(&store.LaunchRecord{EnvID: copy17.ID, Started: e.Now().Add(-10 * time.Minute), Method: "direct"}); err != nil {
		t.Fatal(err)
	}
	writeLogAt(t, e, log, headerData(filepath.Join(e.Root, "moved"), own17), e.Now())
	if err := e.App.CheckLogOwner(st, log); err == nil || !strings.Contains(err.Error(), "copy17") {
		t.Fatalf("an unregistered folder after the other game's launch: %v", err)
	}
	if err := e.App.Store.AddLaunchRecord(&store.LaunchRecord{EnvID: main.ID, Started: e.Now().Add(-5 * time.Minute), Method: "direct"}); err != nil {
		t.Fatal(err)
	}
	writeLogAt(t, e, log, headerData(filepath.Join(e.Root, "moved"), ""), e.Now())
	if own, err := app.LogOwner(e.App, st, log); own || err != nil {
		t.Fatalf("an unregistered folder after this game's launch is an unknown owner: own=%v %v", own, err)
	}
	writeLogAt(t, e, log, header(e.Game), e.Now())
	if own, err := app.LogOwner(e.App, st, log); !own || err != nil {
		t.Fatalf("its own log is a positive match: own=%v %v", own, err)
	}
}

// 06 §4: a header naming this game's folder keeps the log with that folder's Game Configs,
// even when this game has a sibling (no early positive match) and another 1.7 game launched
// later: that launch did not write it.
func TestWaylithLogOwnerSiblingKeepsItsLog(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5028 rev893")
	scanNow(t, e)
	e.MustRun("env", "add", "sib", "--like", "main")
	other := filepath.Join(e.Root, "Games", "RimWorld 1.7 copy")
	e.WriteFile(filepath.Join(other, "RimWorld.exe"), "")
	e.WriteFile(filepath.Join(other, "Version.txt"), "1.7.5014 rev1195\n")
	e.MustRun("env", "add", "copy17", "--game", other, "--user-data", filepath.Join(e.Root, "own17"))
	e.MustRun("env", "use", "main")
	main, _ := e.App.Store.EnvByName("main")
	copy17, _ := e.App.Store.EnvByName("copy17")
	for env, ago := range map[string]time.Duration{main.ID: 30 * time.Minute, copy17.ID: 10 * time.Minute} {
		if err := e.App.Store.AddLaunchRecord(&store.LaunchRecord{EnvID: env, Started: e.Now().Add(-ago), Method: "direct"}); err != nil {
			t.Fatal(err)
		}
	}
	log := filepath.Join(e.UserData, "Logs", "Player.log")
	writeLogAt(t, e, log, "=== Waylith log ===\nVersion:   1.7.5028.893\nCommand:   "+filepath.Join(e.Game, "RimWorld.dll")+" -quicktest\n\n", e.Now())
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	if err := e.App.CheckLogOwner(st, log); err != nil {
		t.Fatalf("this game's log given to another game: %v", err)
	}
}

// 06 §4 (VM 2026-12-03 V2 bug 4): sibling Game Configs on one 1.7 folder. The header's
// -savedatafolder says which data folder the run used: a run with a folder no Game Config
// has (the exe started by hand) is no Game Config's run, even right after a sibling's
// launch; a run with a sibling's folder is that sibling's.
func TestWaylithLogOwnerFromSaveDataFolder(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5028 rev893")
	scanNow(t, e)
	e.MustRun("env", "add", "sib2", "--like", "main")
	sib2, _ := e.App.Store.EnvByName("sib2")
	main, _ := e.App.Store.EnvByName("main")
	if err := e.App.Store.AddLaunchRecord(&store.LaunchRecord{EnvID: sib2.ID, Started: e.Now().Add(-10 * time.Minute), Method: "direct"}); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(e.UserData, "Logs", "Player.log")
	write := func(data string) {
		arg := ""
		if data != "" {
			arg = " -savedatafolder=" + data
		}
		writeLogAt(t, e, log, "=== Waylith log ===\nVersion:   1.7.5028.893\nCommand:   "+filepath.Join(e.Game, "RimWorld.dll")+arg+" -logfile x\n\n", e.Now())
	}
	owner := func(name string) (bool, error) {
		e.App.EnvName = name
		defer func() { e.App.EnvName = "" }()
		st, err := e.App.Loadout()
		if err != nil {
			t.Fatal(err)
		}
		return app.LogOwner(e.App, st, log)
	}
	// Started by hand with a folder of its own, with spaces in it.
	write(filepath.Join(e.Root, "ra2 extern"))
	for _, n := range []string{"sib2", "main"} {
		if own, err := owner(n); own || err != nil {
			t.Fatalf("%s claims a run of another data folder: own=%v %v", n, own, err)
		}
	}
	e.App.EnvName = "sib2"
	out := e.MustRun("status")
	e.App.EnvName = ""
	if strings.Contains(out, "current (from the launch") {
		t.Fatalf("status calls another data folder's run current:\n%s", out)
	}
	// sib2's own folder: sib2's, never main's.
	write(sib2.UserDataRoot)
	if own, err := owner("sib2"); !own || err != nil {
		t.Fatalf("sib2's own run: own=%v %v", own, err)
	}
	if own, err := owner("main"); own || err == nil || !strings.Contains(err.Error(), "sib2") {
		t.Fatalf("main takes sib2's run: own=%v %v", own, err)
	}
	// The default folder: main's, though sib2 launched last.
	write("")
	if own, err := owner("main"); !own || err != nil {
		t.Fatalf("main's run with the default folder: own=%v %v", own, err)
	}
	if own, err := owner("sib2"); own || err == nil || !strings.Contains(err.Error(), main.Name) {
		t.Fatalf("sib2 takes main's run: own=%v %v", own, err)
	}
}

// 20 §2, §3, 09 §3: a test run and a probe run on a game without Mods/ (1.7) create it to
// link the plan's linked Mods and the probe, instead of reporting them missing.
func TestTestRunCreatesMissingModsFolder(t *testing.T) {
	t.Parallel()
	e := testRunEnv(t)
	e.WriteMod(filepath.Join(e.SteamCMD, "1002"), testkit.Sample("test.cmd", "CmdOnly"))
	e.MustRun("scan")
	e.MustRun("enable", "pkg:test.cmd")
	mods := filepath.Join(e.Game, "Mods")
	if err := os.RemoveAll(mods); err != nil {
		t.Fatal(err)
	}
	e.MustRun("scan")
	r, err := e.App.TestRun(context.Background(), app.TestRunOptions{Timeout: 5 * time.Second, Settle: time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Missing) != 0 || len(r.Linked) != 1 {
		t.Fatalf("missing %+v, linked %v", r.Missing, r.Linked)
	}
	if fi, err := os.Stat(mods); err != nil || !fi.IsDir() {
		t.Fatalf("Mods/ not created: %v", err)
	}
}

func TestProbeRunCreatesMissingModsFolder(t *testing.T) {
	t.Parallel()
	e := testRunEnv(t)
	probe := filepath.Join(e.Root, "work", "probe")
	e.WriteMod(probe, testkit.Mod{PackageID: "Probe.Scenario", Name: "Probe", Author: "probe"})
	mods := filepath.Join(e.Game, "Mods")
	if err := os.RemoveAll(mods); err != nil {
		t.Fatal(err)
	}
	e.MustRun("scan")
	e.App.TestGameStart = fakeTestGame(t, "probe", probeLog)
	r, err := e.App.TestRun(context.Background(), app.TestRunOptions{Probe: probe, Timeout: 5 * time.Second, Settle: time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if r.Probe == nil || r.Probe.Outcome == "none" {
		t.Fatalf("probe report %+v", r.Probe)
	}
	if fi, err := os.Stat(mods); err != nil || !fi.IsDir() {
		t.Fatalf("Mods/ not created: %v", err)
	}
}

func sameDir(a, b string) bool { return strings.EqualFold(filepath.Clean(a), filepath.Clean(b)) }

// 06 §4 (review of the V2 bug 4 fix): the data folder is read from a Waylith header only. A
// 1.6 log whose Mod writes a line starting with `Command:` (here a fake -savedatafolder) stays
// its Game Config's: the line is no header.
func TestUnityLogStrayCommandLine(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.MustRun("env", "add", "sib", "--like", "main")
	sib, _ := e.App.Store.EnvByName("sib")
	log := filepath.Join(sib.UserDataRoot, "Player.log")
	head := "Mono path[0] = '" + filepath.ToSlash(filepath.Join(e.Game, "RimWorldWin64_Data", "Managed")) + "'\nRimWorld 1.6.4633 rev1261\n" +
		"=== Waylith log === (a Mod quoting another log)\n" +
		"Command:   " + filepath.Join(e.Game, "RimWorld.dll") + " -savedatafolder=" + e.UserData + "\n"
	writeLogAt(t, e, log, head, e.Now())
	e.App.EnvName = "sib"
	st, err := e.App.Loadout()
	e.App.EnvName = ""
	if err != nil {
		t.Fatal(err)
	}
	if err := e.App.CheckLogOwner(st, log); err != nil {
		t.Fatalf("a 1.6 log with a stray Command: line was refused: %v", err)
	}
	if _, ok := app.WaylithHeaderData([]byte(head)); ok {
		t.Fatal("a 1.6 log has no Waylith header")
	}
	// The plain stray line, without anything that looks like a header around it.
	head = strings.Replace(head, "=== Waylith log === (a Mod quoting another log)\n", "", 1)
	writeLogAt(t, e, log, head, e.Now())
	if err := e.App.CheckLogOwner(st, log); err != nil {
		t.Fatalf("a 1.6 log with a stray Command: line was refused: %v", err)
	}
}

// 06 §4, 10 §3 (review of the V2 bug 4 fix): a header's data folder also matches the folders
// a Game Config's launches recorded, so a pack's run (its own userdata) and a run before
// `env set --user-data` stay that Game Config's. When two Game Configs share the header's
// folder, the refusal names the one that launched last before the log.
func TestWaylithLogOwnerFromLaunchedDataFolder(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5028 rev893")
	scanNow(t, e)
	e.MustRun("env", "add", "sib2", "--like", "main")
	sib2, _ := e.App.Store.EnvByName("sib2")
	main, _ := e.App.Store.EnvByName("main")
	log := filepath.Join(e.UserData, "Logs", "Player.log")
	write := func(data string) {
		writeLogAt(t, e, log, "=== Waylith log ===\nVersion:   1.7.5028.893\nCommand:   "+filepath.Join(e.Game, "RimWorld.dll")+" -savedatafolder="+data+" -logfile x\n\n", e.Now())
	}
	owner := func(name string) (bool, error) {
		e.App.EnvName = name
		defer func() { e.App.EnvName = "" }()
		st, err := e.App.Loadout()
		if err != nil {
			t.Fatal(err)
		}
		return app.LogOwner(e.App, st, log)
	}
	launch := func(o *env.Environment, method, data string, ago time.Duration) {
		t.Helper()
		if err := e.App.Store.AddLaunchRecord(&store.LaunchRecord{EnvID: o.ID, GameID: o.GameID, UserDataRoot: data, Started: e.Now().Add(-ago), Method: method}); err != nil {
			t.Fatal(err)
		}
	}
	// sib2 played a pack, with the pack's own userdata.
	pack := filepath.Join(e.Root, "packs", "Big Pack", "userdata")
	launch(sib2, "pack:Big Pack", pack, 10*time.Minute)
	write(pack)
	if own, err := owner("sib2"); !own || err != nil {
		t.Fatalf("sib2's pack run: own=%v %v", own, err)
	}
	if own, err := owner("main"); own || err == nil || !strings.Contains(err.Error(), "sib2") {
		t.Fatalf("main takes sib2's pack run: own=%v %v", own, err)
	}
	// main played with a folder it has since left (env set --user-data).
	old := filepath.Join(e.Root, "old data")
	launch(main, "direct", old, 20*time.Minute)
	write(old)
	if own, err := owner("main"); !own || err != nil {
		t.Fatalf("main's run before its folder changed: own=%v %v", own, err)
	}
	// Two Game Configs on the header's folder (sib3 played on sib2's folder before it got its
	// own): the refusal names the one that launched last before the log.
	e.MustRun("env", "add", "sib3", "--like", "main")
	sib3, _ := e.App.Store.EnvByName("sib3")
	launch(sib2, "direct", sib2.UserDataRoot, 30*time.Minute)
	launch(sib3, "direct", sib2.UserDataRoot, 5*time.Minute)
	write(sib2.UserDataRoot)
	if _, err := owner("main"); err == nil || !strings.Contains(err.Error(), "sib3") || strings.Contains(err.Error(), "sib2") {
		t.Fatalf("main's refusal of sib3's run: %v", err)
	}
}

// 06 §4 (review of the V2 fixes): a log whose header names another game's folder is refused
// in the name of the Game Config on that game that uses the header's data folder, not the
// first Game Config on that game.
func TestForeignGameLogNamesItsDataFolderOwner(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	other := e.OtherGame("RimWorld 1.7", "1.7.5028 rev893")
	e.MustRun("env", "add", "g17", "--game", other, "--saves", "own", "--launch", "direct")
	e.MustRun("env", "add", "g17b", "--like", "g17")
	g17b, _ := e.App.Store.EnvByName("g17b")
	log := filepath.Join(e.UserData, "Logs", "Player.log")
	writeLogAt(t, e, log, "=== Waylith log ===\nVersion:   1.7.5028.893\nCommand:   "+filepath.Join(other, "RimWorld.dll")+" -savedatafolder="+g17b.UserDataRoot+" -logfile x\n\n", e.Now())
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	// g17b alone: not g17 (the first Game Config on that game) and not "g17 or g17b"
	if own, err := app.LogOwner(e.App, st, log); own || err == nil || err.Error() != "log belongs to Game Config g17b" {
		t.Fatalf("main's refusal of g17b's run: own=%v %v", own, err)
	}
	// review of the V3 fixes: a data folder none of that game's Game Configs uses names none
	// of them (not "g17 or g17b"), and the log is still not main's
	hand := filepath.Join(t.TempDir(), "by hand")
	writeLogAt(t, e, log, "=== Waylith log ===\nVersion:   1.7.5028.893\nCommand:   "+filepath.Join(other, "RimWorld.dll")+" -savedatafolder="+hand+"\n\n", e.Now().Add(time.Minute))
	if own, err := app.LogOwner(e.App, st, log); own || err == nil || strings.Contains(err.Error(), "g17") || !strings.Contains(err.Error(), other) {
		t.Fatalf("a data folder no Game Config uses: own=%v %v", own, err)
	}
}
