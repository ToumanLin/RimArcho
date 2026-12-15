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

// TestRule03OwnFolder17ConsoleLog: RimWorld 1.7 ignores -logfile (03 §6.3), so a Game Config
// with its own data folder started directly on 1.7 gets -NoFileLog and its console goes to
// that folder's Player.log, under a header naming the folder, as a pack's does (10 §3); RimArcho
// neither writes nor rotates the default folder's Logs/Player.log, and the log is read and
// counted as that Game Config's run. The stub the game itself writes there at exit
// (noFileLogStub) is never read as a run: the default Game Config reads the player's log it
// moved to Player-prev.log, and a stored selection of the stub is ignored. When a later run of it started through Steam wrote the
// default folder's Logs/, that newer log is the one read. A 1.6 game keeps -logfile.
func TestRule03OwnFolder17ConsoleLog(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	e.WriteFile(filepath.Join(e.Game, "Waylith.dll"), "MZ")
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5028 rev893")
	e.WriteFile(filepath.Join(e.Game, "RimWorld.exe"), "")
	native := filepath.Join(e.UserData, "Logs", "Player.log")
	e.WriteFile(native, "=== Waylith log ===\nthe player's own run\n")
	if err := os.Chtimes(native, e.Now().Add(-time.Hour), e.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	scanNow(t, e)
	e.MustRun("env", "set", "main", "--launch", "direct")
	e.MustRun("env", "add", "own", "--like", "main", "--saves", "own")
	e.MustRun("env", "use", "own")
	st, _ := e.App.Loadout()
	data := st.Ix.Env.UserDataRoot
	own := filepath.Join(data, "Player.log")
	e.WriteFile(own, "the previous run")

	e.Launched = nil
	e.MustRun("launch")
	if len(e.Launched) != 1 || !strings.Contains(e.Launched[0], "-NoFileLog") || strings.Contains(e.Launched[0], "-logfile") {
		t.Fatalf("command: %q", e.Launched)
	}
	head := readFile(t, own)
	if !strings.HasPrefix(head, "=== Waylith log ===\n") || !strings.Contains(head, "-savedatafolder="+data) {
		t.Fatalf("header:\n%s", head)
	}
	if got := readFile(t, filepath.Join(data, "Player-prev.log")); got != "the previous run" {
		t.Fatalf("the previous log: %q", got)
	}
	if got := readFile(t, native); got != "=== Waylith log ===\nthe player's own run\n" {
		t.Fatalf("the default folder's log changed: %q", got)
	}
	if _, err := os.Stat(filepath.Join(e.UserData, "Logs", "Player-prev.log")); !os.IsNotExist(err) {
		t.Fatal("the default folder's log was rotated")
	}

	// The console the game appends is this Game Config's run.
	e.Advance(10 * time.Second)
	f, err := os.OpenFile(own, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("12:00:01  INFO Loading game\n12:00:02 ERROR [Versions] Patch operation failed\n")
	f.Close()
	if err := os.Chtimes(own, e.Now(), e.Now()); err != nil {
		t.Fatal(err)
	}
	st, _ = e.App.Loadout()
	if cur, _ := e.App.LogPaths(st); cur != own {
		t.Fatalf("log %q, want %q", cur, own)
	}
	if err := e.App.CheckLogOwner(st, own); err != nil {
		t.Fatal(err)
	}
	if p := e.App.EnvPlayerLog(st.Ix.Env); p != own {
		t.Fatalf("env list player-log %q", p)
	}
	r := logRun(t, e)
	if r.Path != own || r.OtherRun || r.Unknown || r.Source == nil || r.Source.EnvID != st.Ix.Env.ID {
		t.Fatalf("run: %+v source %+v", r, r.Source)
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

	// At exit the game still writes a stub to the default folder's Logs/ under another banner
	// (only what it logged before reading -NoFileLog) and moves the player's log to
	// Player-prev.log (release VM round 2026-12-14). The stub is nobody's run: this Game
	// Config reads its own console, the default one reads the player's log it moved.
	e.Advance(time.Minute)
	nativePrev := filepath.Join(e.UserData, "Logs", "Player-prev.log")
	stub := func() {
		if err := os.Rename(native, nativePrev); err != nil {
			t.Fatal(err)
		}
		e.WriteFile(native, "=== RimWorld by Ludeon Studios log ===\nVersion:   1.7.5028.893\nProcess:   pid 1368\nLog file:  "+native+
			"\nCommand:   "+filepath.Join(e.Game, "RimWorld.dll")+" -savedatafolder="+data+" -NoFileLog\n\n"+
			"2026-12-14 05:12:41.407  WARN [Verse] [Steamworks.NET] SteamAPI.Init() failed.\n"+
			"    at Verse.Log.Warning(String text) [0x19]\n2026-12-14 05:16:39.349  INFO Log closed.\n")
		if err := os.Chtimes(native, e.Now(), e.Now()); err != nil {
			t.Fatal(err)
		}
	}
	stub()
	st, _ = e.App.Loadout()
	if cur, _ := e.App.LogPaths(st); cur != own {
		t.Fatalf("after the stub: log %q, want %q", cur, own)
	}
	// The launch kept a copy of the player's logs, and the first read after the stub puts
	// them back: Player.log is the player's own run again, and the copy it pushed to
	// Player-prev.log is gone (02 §1, user decision 2026-12-15).
	if got := readFile(t, native); got != "=== Waylith log ===\nthe player's own run\n" {
		t.Fatalf("the player's log was not put back: %q", got)
	}
	if _, err := os.Stat(nativePrev); !os.IsNotExist(err) {
		t.Fatal("the player's log moved by the stub is still in Player-prev.log")
	}
	// A stub with no kept copy behind it (a run RimArcho did not start) stays, and is read
	// as nobody's run, as below.
	stub()
	if cur, _ := e.App.LogPaths(st); cur != own {
		t.Fatalf("after a stub with no copy: log %q, want %q", cur, own)
	}
	if p := e.App.EnvPlayerLog(st.Ix.Env); p != own {
		t.Fatalf("after the stub: env list player-log %q", p)
	}
	if p := e.App.RunLog(st, app.RunWhat{UserData: data}); p != own {
		t.Fatalf("after the stub: run log %q", p)
	}
	// A selection of the stub stored before it was known (Player-Test, pre-release VM round
	// 2026-12-15): problems, status, Start and the lag card read the run's own log, not the
	// newer stub, and the stub cannot be selected again.
	if err := e.App.Store.SetMeta("log.selected:"+st.Ix.Env.ID, native); err != nil {
		t.Fatal(err)
	}
	if p := e.App.ProblemLog(st); p != own {
		t.Fatalf("stub selected: problems read %q, want %q", p, own)
	}
	if err := e.App.SelectLog(st, native); err == nil {
		t.Fatal("the stub can be selected")
	}
	// Its own log deleted, this Game Config's last run has no log: never the stub.
	if err := os.Rename(own, own+".away"); err != nil {
		t.Fatal(err)
	}
	if cur, _ := e.App.LogPaths(st); cur == native {
		t.Fatal("own log deleted: the stub is read as the run")
	}
	if p := e.App.EnvPlayerLog(st.Ix.Env); p == native {
		t.Fatal("own log deleted: env list names the stub")
	}
	if err := os.Rename(own+".away", own); err != nil {
		t.Fatal(err)
	}
	e.MustRun("env", "use", "main")
	main, _ := e.App.Loadout()
	if cur, prev := e.App.LogPaths(main); cur != nativePrev || prev != "" {
		t.Fatalf("default Game Config after the stub: log %q, %q, want the player's %q", cur, prev, nativePrev)
	}
	e.MustRun("env", "use", "own")
	st, _ = e.App.Loadout()

	// A later run through Steam keeps -logfile, which 1.7 ignores: the default folder's
	// newer log is that run's.
	e.Advance(time.Minute)
	if err := e.App.Store.AddLaunchRecord(&store.LaunchRecord{EnvID: st.Ix.Env.ID, GameID: st.Ix.Env.GameID, UserDataRoot: data, Method: "steam", Started: e.Now()}); err != nil {
		t.Fatal(err)
	}
	e.Advance(time.Minute)
	e.WriteFile(native, "=== Waylith log ===\nVersion:   1.7.5028.893\nCommand:   x -savedatafolder="+data+" -logfile "+own+"\n")
	if err := os.Chtimes(native, e.Now(), e.Now()); err != nil {
		t.Fatal(err)
	}
	if cur, _ := e.App.LogPaths(st); cur != native {
		t.Fatalf("after a Steam start: log %q, want %q", cur, native)
	}

	// 1.6 writes where -logfile says: unchanged.
	if err := os.Remove(filepath.Join(e.Game, "Waylith.dll")); err != nil {
		t.Fatal(err)
	}
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.6.4633 rev1261")
	e.WriteFile(filepath.Join(e.Game, "RimWorldWin64.exe"), "")
	scanNow(t, e)
	e.Launched = nil
	e.MustRun("launch")
	if len(e.Launched) != 1 || strings.Contains(e.Launched[0], "-NoFileLog") || !strings.Contains(e.Launched[0], "-logfile") {
		t.Fatalf("1.6 command: %q", e.Launched)
	}
}
