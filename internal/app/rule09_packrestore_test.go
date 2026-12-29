package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// TestRule09PackRunRestoresLinks: when a pack run's game is gone (it exited, crashed or was
// killed: the process is no longer there), the Game Config's own links come back to Mods/
// and the pack's go, so the next game started from Steam loads the Game Config's Mods, not
// the pack's (09 §3). Nothing changes while the game runs. A RimArcho that starts after the
// game ended restores too (the run is recorded in the data directory, not in memory). A run
// started through Steam that was never seen running is given packRunWait before its game
// counts as gone. Saving the Game Config's list ends the record: Mods/ is the list's again.
func TestRule09PackRunRestoresLinks(t *testing.T) {
	t.Parallel()
	e := packEnv(t)
	e.MustRun("disable", "pkg:gone.mod")
	e.MustRun("save")
	e.MustRun("pack", "build", "p")
	mods := filepath.Join(e.Game, "Mods")
	running := false
	probe := func(root string) *app.GameRun {
		if running && strings.EqualFold(filepath.Clean(root), filepath.Clean(e.Game)) {
			return &app.GameRun{PID: 4242, Exe: filepath.Join(e.Game, "RimWorldWin64.exe"), Started: e.Now()}
		}
		return nil
	}
	e.App.GameProbe = probe
	// Without the Steam client the Game Config's Workshop Mods are _Archo_ links in Mods/.
	e.App.SteamRunning = func() bool { return false }
	e.MustRun("launch")
	own := deployLinks(t, mods)
	if len(own) < 2 {
		t.Fatalf("the Game Config's links: %v", own)
	}
	restore := func(a *app.App) {
		t.Helper()
		if _, err := a.RestorePackRuns(); err != nil {
			t.Fatal(err)
		}
	}
	isPlan := func(when string) {
		t.Helper()
		if got := deployLinks(t, mods); !sameLinks(got, own) {
			t.Fatalf("%s: _Archo_ links %v, want %v", when, got, own)
		}
		if l, _ := filepath.Glob(filepath.Join(mods, "!ArchoPack_*")); len(l) != 0 {
			t.Fatalf("%s: pack links left: %v", when, l)
		}
		if _, err := os.Stat(filepath.Join(e.Home, "packruns.json")); !os.IsNotExist(err) {
			t.Fatalf("%s: the run's record is left", when)
		}
	}
	isPack := func(when string) {
		t.Helper()
		if got := deployLinks(t, mods); len(got) != 0 {
			t.Fatalf("%s: the pack's Mods are also _Archo_ links: %v", when, got)
		}
		if l, _ := filepath.Glob(filepath.Join(mods, "!ArchoPack_p_*")); len(l) == 0 {
			t.Fatalf("%s: no pack links", when)
		}
	}
	e.App.SteamRunning = func() bool { return true }

	// The game runs: its links stay. It ends (exit, crash, kill alike): they go back.
	e.MustRun("pack", "launch", "p")
	isPack("pack started")
	running = true
	if e.App.PackRunsDue() {
		t.Fatal("due while the pack's game runs")
	}
	restore(e.App)
	isPack("pack running")
	running = false
	if !e.App.PackRunsDue() {
		t.Fatal("not due once the pack's game is gone")
	}
	restore(e.App)
	isPlan("pack's game gone")

	// RimArcho was closed while the pack ran: the next one to start puts them back.
	e.MustRun("pack", "launch", "p")
	isPack("second run")
	next, err := e.ChildApp()
	if err != nil {
		t.Fatal(err)
	}
	next.GameProbe = probe
	restore(next)
	next.Close()
	isPlan("RimArcho started after the run")

	// Through Steam the game starts later: unseen, its links wait packRunWait.
	e.WriteFile(filepath.Join(e.Steam, "steam.exe"), "")
	e.MustRun("env", "set", "main", "--launch", "steam")
	e.MustRun("pack", "launch", "p")
	isPack("Steam start")
	restore(e.App)
	isPack("Steam start, game not up yet")
	e.Advance(11 * time.Minute)
	restore(e.App)
	isPlan("Steam start never seen")
	// Seen running once, it is gone as soon as it ends.
	e.MustRun("pack", "launch", "p")
	running = true
	restore(e.App)
	running = false
	restore(e.App)
	isPlan("Steam start seen, then gone")

	// Saving the Game Config's list makes Mods/ its own again: nothing is left to restore.
	e.MustRun("env", "set", "main", "--launch", "direct")
	e.MustRun("pack", "launch", "p")
	e.MustRun("save")
	saved := deployLinks(t, mods)
	if l, _ := filepath.Glob(filepath.Join(mods, "!ArchoPack_*")); len(l) != 0 {
		t.Fatalf("after a save: pack links left: %v", l)
	}
	if _, err := os.Stat(filepath.Join(e.Home, "packruns.json")); !os.IsNotExist(err) {
		t.Fatal("after a save: the run's record is left")
	}
	restore(e.App)
	if got := deployLinks(t, mods); !sameLinks(got, saved) {
		t.Fatalf("a restore after the save changed Mods/: %v, saved %v", got, saved)
	}
}

// deployLinks maps each _Archo_ link in mods to its folder.
func deployLinks(t *testing.T, mods string) map[string]string {
	t.Helper()
	ls, _ := filepath.Glob(filepath.Join(mods, "_Archo_*"))
	out := map[string]string{}
	for _, l := range ls {
		if !source.IsLink(l) {
			continue
		}
		tgt, err := source.RealPath(l)
		if err != nil {
			t.Fatal(err)
		}
		out[filepath.Base(l)] = tgt
	}
	return out
}

func sameLinks(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if !strings.EqualFold(b[k], v) {
			return false
		}
	}
	return true
}

// 09 §3: a Mods path that cannot be listed keeps restoration pending until a retry.
func TestPackRestoreRetriesUnreadableMods(t *testing.T) {
	e := packEnv(t)
	e.MustRun("disable", "pkg:gone.mod")
	e.MustRun("pack", "build", "p")
	e.MustRun("pack", "launch", "p")
	mods := filepath.Join(realDir(e.Game), "Mods")
	moved := mods + ".held"
	links, err := filepath.Glob(filepath.Join(mods, "!ArchoPack_*"))
	if err != nil || len(links) == 0 {
		t.Fatal("no pack links", err)
	}
	if err := os.Rename(mods, moved); err != nil {
		t.Fatal(err)
	}
	e.WriteFile(mods, "temporarily unavailable")
	if _, err := e.App.RestorePackRuns(); err == nil || !strings.Contains(err.Error(), mods) || !e.App.PackRunPending() {
		t.Errorf("lost restoration: %v", err)
	}
	if out, code := e.Run("pack", "unlink"); code == 0 || !strings.Contains(out, filepath.Join("RimWorld", "Mods")) {
		t.Errorf("unlink: %d %s", code, out)
	}
	if err := os.Remove(mods); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(moved, mods); err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.RestorePackRuns(); err != nil || e.App.PackRunPending() {
		t.Fatal("retry", err)
	}
	for _, link := range links {
		if exists(link) {
			t.Errorf("link left: %s", link)
		}
	}
}
