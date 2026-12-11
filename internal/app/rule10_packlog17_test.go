package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// TestRule10PackRun17OwnLog: RimWorld 1.7 ignores -logfile and writes its file log to the
// default folder's Logs/ (03 §6.3), so a pack started directly on 1.7 gets -NoFileLog and its
// console goes to the pack's userdata/Player.log, under a header naming the pack's data
// folder; the player's Logs/Player.log is neither written nor rotated (10 §3; 1.1.11
// regression round L1 bug 3). Through Steam the game cannot hand over its output: -logfile
// stays (TestRule10ConsoleLogDirectOnly).
func TestRule10PackRun17OwnLog(t *testing.T) {
	t.Parallel()
	e := packEnv(t)
	e.WriteFile(filepath.Join(e.Game, "Waylith.dll"), "MZ")
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5028 rev893")
	e.WriteFile(filepath.Join(e.Game, "RimWorld.exe"), "")
	native := filepath.Join(e.UserData, "Logs", "Player.log")
	e.WriteFile(native, "=== Waylith log ===\nthe player's own run\n")
	scanNow(t, e)
	e.MustRun("disable", "pkg:gone.mod")
	e.MustRun("save")
	e.MustRun("pack", "build", "p17")
	data := filepath.Join(e.App.PacksDir(), "p17", "userdata")
	own := filepath.Join(data, "Player.log")
	e.WriteFile(own, "the pack's previous run")

	e.Launched = nil
	if _, err := e.App.LaunchPack("p17", false); err != nil {
		t.Fatal(err)
	}
	if len(e.Launched) != 1 || !strings.Contains(e.Launched[0], "-NoFileLog") || strings.Contains(e.Launched[0], "-logfile") {
		t.Fatalf("command: %q", e.Launched)
	}
	head := readFile(t, own)
	if !strings.HasPrefix(head, "=== Waylith log ===\n") || !strings.Contains(head, "Version:   1.7.5028.893") ||
		!strings.Contains(head, "Command:   ") || !strings.Contains(head, "-savedatafolder="+data) {
		t.Fatalf("header:\n%s", head)
	}
	if got := readFile(t, filepath.Join(data, "Player-prev.log")); got != "the pack's previous run" {
		t.Fatalf("the pack's previous log: %q", got)
	}
	if got := readFile(t, native); got != "=== Waylith log ===\nthe player's own run\n" {
		t.Fatalf("the player's log changed: %q", got)
	}
	if _, err := os.Stat(filepath.Join(e.UserData, "Logs", "Player-prev.log")); !os.IsNotExist(err) {
		t.Fatal("the player's log was rotated")
	}

	// The game's console, appended to that file, reads as its log: the Mod's name stays.
	f, err := os.OpenFile(own, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("12:00:01  INFO Loading game\n12:00:02 ERROR [Versions] Patch operation failed\n")
	f.Close()
	st, _ := e.App.Loadout()
	if p := e.App.RunLog(st, app.RunWhat{Pack: "p17", UserData: data}); p != own {
		t.Fatalf("run log %q", p)
	}
	rep, err := e.App.AnalyzeLog(own)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range rep.Clusters {
		if c.First != nil && strings.Contains(c.First.Message, "[Versions] Patch operation failed") {
			found = true
		}
	}
	if !found {
		t.Fatalf("the console's error is not read: %+v", rep.Clusters)
	}

}

// TestRule06PackLogNotThePlans: a 1.7 log in the default folder whose header names a pack's
// data folder is that pack's run, even when the newest launch record before it is a plan's
// or the list's last write is: its errors (a crash at start) never count on the Game
// Config's list (06 §4, 10 §3; 1.1.11 regression round W2 bug 3).
func TestRule06PackLogNotThePlans(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	e.WriteFile(filepath.Join(e.Game, "Waylith.dll"), "MZ")
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5014 rev1195")
	e.WriteFile(filepath.Join(e.Game, "RimWorld.exe"), "")
	scanNow(t, e)
	e.MustRun("env", "set", "main", "--launch", "direct")
	e.MustRun("launch")
	st, _ := e.App.Loadout()
	main := st.Ix.Env
	data := filepath.Join(e.App.PacksDir(), "rg16p", "userdata")
	e.Advance(time.Minute)
	if err := e.App.Store.AddLaunchRecord(&store.LaunchRecord{EnvID: main.ID, GameID: main.GameID, UserDataRoot: data, Method: "pack:rg16p", Started: e.Now()}); err != nil {
		t.Fatal(err)
	}
	e.Advance(10 * time.Second)
	cur := filepath.Join(e.UserData, "Logs", "Player.log")
	e.WriteFile(cur, "=== Waylith log ===\nVersion:   1.7.5014.1195\nCommand:   "+filepath.Join(e.Game, "RimWorld.dll")+" -savedatafolder="+data+" -logfile "+filepath.Join(data, "Player.log")+"\n\n"+
		"2026-12-11 00:18:51.321  INFO [Verse] Command line arguments: -savedatafolder="+data+"\n"+
		"2026-12-11 00:18:54.000 ERROR [Verse] !!!CRASH!!!\n"+
		"2026-12-11 00:18:54.100  CRIT [Crash] === CRASH ===\nSystem.NotImplementedException: boom\n")
	if err := os.Chtimes(cur, e.Now(), e.Now()); err != nil {
		t.Fatal(err)
	}
	out := e.MustRun("status")
	if strings.Contains(out, "current (from") {
		t.Fatalf("the pack's crash counts on the plan:\n%s", out)
	}
}
