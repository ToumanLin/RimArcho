package app_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule02OwnFoldersOnGameDrive: RimArcho's folders whose Mods the game loads through
// _Archo_ links in Mods/ — the lock library, the packs and Archo Monitor, like the download
// folders and Looks — default to RimArcho\<name> at the root of the game's drive when the
// game is not on the drive of the local folder, so wiping the system drive (or
// %LOCALAPPDATA%) leaves no link in Mods/ pointing at nothing, on which RimWorld started from
// Steam stays on a black screen. The place is fixed when RimArcho first writes there and stays
// when the player switches Game Config; a folder already in use under the local folder, a
// setting, the same drive, or a game's drive that cannot be used keeps the local folder
// (02 §1, 09 §3, 11 §1 item 3).
func TestRule02OwnFoldersOnGameDrive(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("5100", testkit.Sample("tester.gamedrive", "Game Drive"))
	e.AddEnv(false)
	gameDrives(e, "Steam", "Other")
	scanNow(t, e)
	drive := filepath.Join(e.Root, "Drive-Steam", "RimArcho")
	dirs := map[string]func() string{"lock": e.App.LockDir, "packs": e.App.PacksDir, "monitor": e.App.MonitorDir}
	names := map[string]string{"lock": "locked", "packs": "packs", "monitor": "monitor"}
	for id, dir := range dirs {
		if got := dir(); got != filepath.Join(drive, names[id]) {
			t.Fatalf("%s default: %s", id, got)
		}
		if d := directory(t, e.App, id); d.Status != "unused" {
			t.Fatalf("%s before its first use: %+v", id, d)
		}
	}

	// Locking a Mod puts the copy on the game's drive; its _Archo_ link points there.
	e.MustRun("enable", "ws:5100")
	e.MustRun("pin", "ws:5100")
	e.MustRun("save")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	var link string
	for _, m := range st.Ix.Mods {
		if m.SourceLabel == app.LockLabel {
			link = filepath.Join(e.Game, "Mods", app.DeployName(m))
		}
	}
	target, err := source.RealPath(link)
	realLock, _ := source.RealPath(filepath.Join(drive, "locked"))
	if link == "" || err != nil || !source.Within(target, realLock) {
		t.Fatalf("the locked copy's link %s points at %s (%v), not into %s", link, target, err, realLock)
	}
	// Archo Monitor and a pack go there too.
	e.App.MonitorBundle = monitorBundle(t, e, "0.9.0")
	if r, err := e.App.EnsureMonitor(false); err != nil || !source.Within(r.Target, filepath.Join(drive, "monitor")) {
		t.Fatalf("monitor installed at %+v (%v)", r, err)
	}
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	if _, err := e.App.BuildPack("Drive", false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(drive, "packs", "Drive", "pack.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(e.App.LockBase, "RimArcho")); !os.IsNotExist(err) {
		t.Fatalf("something was made under the local folder: %v", err)
	}

	// Another Game Config on a third drive: the folders stay where they were made.
	game := e.OtherGame("Other", "1.6.4633 rev1261")
	e.MustRun("env", "add", "other", "--game", game, "--saves", "own")
	e.MustRun("env", "use", "other")
	for id, dir := range dirs {
		if got := dir(); got != filepath.Join(drive, names[id]) {
			t.Fatalf("%s moved with the Game Config: %s", id, got)
		}
		if d := directory(t, e.App, id); d.Status != "ok" {
			t.Fatalf("%s after the switch: %+v", id, d)
		}
	}
}

// Homes and drives where the folders stay under the local folder (02 §1): a lock library
// already there, a setting, the game on the same drive, a game's drive that is no fixed drive.
func TestOwnFoldersStayLocal(t *testing.T) {
	t.Parallel()
	local := func(e *testkit.Env, name string) string { return filepath.Join(e.App.LocalDir(), name) }

	t.Run("in use", func(t *testing.T) {
		t.Parallel()
		e := setup(t, false)
		gameDrives(e, "Steam")
		e.MkdirAll(local(e, "locked"))
		if got := e.App.LockDir(); got != local(e, "locked") {
			t.Fatalf("a lock library in use moved: %s", got)
		}
		if got := e.App.PacksDir(); got != filepath.Join(e.Root, "Drive-Steam", "RimArcho", "packs") {
			t.Fatalf("unused packs: %s", got)
		}
	})
	t.Run("setting", func(t *testing.T) {
		t.Parallel()
		e := setup(t, false)
		gameDrives(e, "Steam")
		mine := filepath.Join(e.Root, "MyPacks")
		e.MustRun("config", "set", "pack.dir", mine)
		if got := e.App.PacksDir(); env.PathKey(got) != env.PathKey(mine) {
			t.Fatalf("pack.dir ignored: %s", got)
		}
	})
	t.Run("same drive", func(t *testing.T) {
		t.Parallel()
		e := setup(t, false)
		e.App.SameVolume = func(string, string) bool { return true }
		if got := e.App.MonitorDir(); got != local(e, "monitor") {
			t.Fatalf("monitor on the same drive: %s", got)
		}
	})
	t.Run("not a fixed drive", func(t *testing.T) {
		t.Parallel()
		e := testkit.New(t)
		e.AddWorkshop("5100", testkit.Sample("tester.gamedrive", "Game Drive"))
		e.AddEnv(false)
		gameDrives(e, "Steam")
		e.App.FixedVolume = func(string) bool { return false }
		scanNow(t, e)
		e.MustRun("pin", "ws:5100")
		if got := e.App.LockDir(); got != local(e, "locked") {
			t.Fatalf("lock library on a drive that is not fixed: %s", got)
		}
		if _, err := os.Stat(filepath.Join(e.Root, "Drive-Steam", "RimArcho")); !os.IsNotExist(err) {
			t.Fatalf("a folder was made on that drive: %v", err)
		}
	})
}
