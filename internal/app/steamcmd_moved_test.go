package app_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/deps"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// steamCMDStub answers every SteamCMD start with a successful sign-in in dir's console log
// and records each start; no program runs.
type steamCMDStart struct {
	exe     string
	args    []string
	console bool
}

func stubSteamCMD(e *testkit.Env, dir *string, starts *[]steamCMDStart) {
	e.App.SteamCMDStart = func(exe string, args []string, console bool) (app.SteamCMDProc, error) {
		*starts = append(*starts, steamCMDStart{exe, append([]string{}, args...), console})
		return accountProc{func() error {
			log := filepath.Join(*dir, "logs", "console_log.txt")
			if err := os.MkdirAll(filepath.Dir(log), 0o755); err != nil {
				return err
			}
			f, err := os.OpenFile(log, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
			if err != nil {
				return err
			}
			defer f.Close()
			_, err = f.WriteString("Logging in user 'fixture-player' to Steam Public...OK\nWaiting for user info...OK\n")
			return err
		}}, nil
	}
}

// RimArcho's own SteamCMD moved on the directories page stays its own (17 §2.1): sign-in
// opens the SteamCMD window from the new folder, local forgetting cleans that folder, and
// removal and uninstall treat it as RimArcho's.
func TestMovedOwnSteamCMDSignsIn(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.App.SteamCMDNoPath = true
	own := filepath.Join(e.App.LocalDir(), "steamcmd")
	e.WriteFile(filepath.Join(own, deps.SteamCMDExecutable()), "stub marker")
	e.MustRun("config", "set", "steamcmd.account", "fixture-player")
	moved := filepath.Join(e.Root, "Tools", "SteamCMD")
	e.MkdirAll(filepath.Dir(moved))
	if _, err := e.App.MoveDirectory("steamcmd-tool", moved); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(moved, deps.SteamCMDExecutable())
	if i := e.App.Deps().Status(deps.SteamCMD); !i.Own || i.Path != exe || i.Dir != moved {
		t.Fatalf("moved copy is not RimArcho's own: %+v", i)
	}
	if s := e.App.SteamAccountStatus(); !s.Managed {
		t.Fatalf("moved copy shows as external: %+v", s)
	}
	var starts []steamCMDStart
	stubSteamCMD(e, &moved, &starts)
	if err := e.App.SteamAccountAction("login"); err != nil {
		t.Fatal(err)
	}
	want := []steamCMDStart{
		{exe, []string{"+login", "fixture-player", "+quit"}, true},
		{exe, []string{"+login", "fixture-player", "+licenses_print", "+quit"}, false},
	}
	if !reflect.DeepEqual(starts, want) {
		t.Fatalf("starts = %+v, want the sign-in window then the check", starts)
	}
	if s := e.App.SteamAccountStatus(); !s.LoggedIn {
		t.Fatalf("not signed in: %+v", s)
	}

	// Local forgetting cleans the moved folder's caches and nothing else.
	for _, p := range []string{"config/config.vdf", "ssfn123"} {
		e.WriteFile(filepath.Join(moved, filepath.FromSlash(p)), "offline auth fixture")
	}
	other := filepath.Join(own, "config", "config.vdf")
	e.WriteFile(other, "default folder fixture")
	if err := e.App.SteamAccountAction("local-forget"); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"config/config.vdf", "ssfn123"} {
		if _, err := os.Stat(filepath.Join(moved, filepath.FromSlash(p))); !os.IsNotExist(err) {
			t.Fatal("moved folder's cache kept:", p)
		}
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatal("the default folder was cleaned instead")
	}
	if err := os.RemoveAll(own); err != nil {
		t.Fatal(err)
	}

	// Uninstall deletes the moved folder, as it does the default one.
	p, err := e.App.PlanUninstall(app.UninstallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	items := p.Step(app.UnSteamCMD).Items
	if len(items) != 1 || items[0].Path != moved || items[0].Do != app.DoDelete {
		t.Fatalf("uninstall plan for the moved SteamCMD: %+v", items)
	}
	// Only that folder: never its parent, which holds a file of the player's.
	keep := filepath.Join(filepath.Dir(moved), "player-notes.txt")
	e.WriteFile(keep, "player file")
	for _, step := range p.Steps {
		for _, it := range step.Items {
			if it.Do != app.DoLeave && it.Do != app.DoKeep && source.Within(keep, it.Path) {
				t.Fatalf("uninstall reaches the moved folder's parent: %+v", it)
			}
		}
	}
	for _, dir := range p.AfterExit.Dirs {
		if source.Within(keep, dir) {
			t.Fatalf("uninstall deletes the moved folder's parent after exit: %s", dir)
		}
	}

	// Removing it is allowed and leaves its folder unused, not "moved".
	if err := e.App.RemoveDep(deps.SteamCMD); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(moved); !os.IsNotExist(err) {
		t.Fatal("moved copy not removed")
	}
	if d := directory(t, e.App, "steamcmd-tool"); d.Path != moved || d.Status != "unused" {
		t.Fatalf("after removal: %+v", d)
	}
}

// A SteamCMD the player chose by hand stays external, also after the directories page moves
// it, and so does a hand-set path after an earlier move.
func TestHandSetSteamCMDStaysExternal(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.App.SteamCMDNoPath = true
	e.MustRun("config", "set", "steamcmd.account", "fixture-player")
	var starts []steamCMDStart
	var logDir string
	stubSteamCMD(e, &logDir, &starts)
	refused := func(when string) {
		t.Helper()
		if s := e.App.SteamAccountStatus(); s.Managed {
			t.Fatalf("%s: shows as RimArcho's own: %+v", when, s)
		}
		for _, action := range []string{"login", "logout", "local-forget"} {
			err := e.App.SteamAccountAction(action)
			if err == nil || err.Error() != app.ErrExternalSteamCMDLogin {
				t.Fatalf("%s: %s: %v", when, action, err)
			}
		}
		if len(starts) != 0 {
			t.Fatalf("%s: SteamCMD started: %+v", when, starts)
		}
	}

	external := filepath.Join(e.Root, "PlayerTools", "steamcmd")
	cache := filepath.Join(external, "config", "config.vdf")
	e.WriteFile(filepath.Join(external, deps.SteamCMDExecutable()), "stub marker")
	e.WriteFile(cache, "player's own login")
	e.MustRun("config", "set", "steamcmd.path", filepath.Join(external, deps.SteamCMDExecutable()))
	refused("hand-set")
	moved := filepath.Join(e.Root, "PlayerTools", "steamcmd-moved")
	if _, err := e.App.MoveDirectory("steamcmd-tool", moved); err != nil {
		t.Fatal(err)
	}
	refused("hand-set, then moved")
	if _, err := os.Stat(filepath.Join(moved, "config", "config.vdf")); err != nil {
		t.Fatal("the player's login cache was touched")
	}
	p, err := e.App.PlanUninstall(app.UninstallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range p.Step(app.UnSteamCMD).Items {
		if it.Do == app.DoDelete {
			t.Fatalf("uninstall deletes the player's SteamCMD: %+v", it)
		}
	}

	// RimArcho's own moved copy, then a path set by hand elsewhere: external again.
	e.MustRun("config", "set", "steamcmd.path", "")
	own := filepath.Join(e.App.LocalDir(), "steamcmd")
	e.WriteFile(filepath.Join(own, deps.SteamCMDExecutable()), "stub marker")
	if _, err := e.App.MoveDirectory("steamcmd-tool", filepath.Join(e.Root, "OwnMoved")); err != nil {
		t.Fatal(err)
	}
	if !e.App.SteamAccountStatus().Managed {
		t.Fatal("own copy not managed after its move")
	}
	e.MustRun("config", "set", "steamcmd.path", filepath.Join(moved, deps.SteamCMDExecutable()))
	refused("hand-set after a move")
}

// A moved folder that has become a link to another SteamCMD is not RimArcho's: sign-in and
// local forgetting are refused and nothing behind the link is deleted.
func TestMovedSteamCMDRedirectRefused(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.App.SteamCMDNoPath = true
	e.MustRun("config", "set", "steamcmd.account", "fixture-player")
	own := filepath.Join(e.App.LocalDir(), "steamcmd")
	e.WriteFile(filepath.Join(own, deps.SteamCMDExecutable()), "stub marker")
	moved := filepath.Join(e.Root, "Moved")
	if _, err := e.App.MoveDirectory("steamcmd-tool", moved); err != nil {
		t.Fatal(err)
	}
	elsewhere := filepath.Join(e.Root, "Elsewhere")
	e.WriteFile(filepath.Join(elsewhere, deps.SteamCMDExecutable()), "other stub")
	cache := filepath.Join(elsewhere, "config", "config.vdf")
	e.WriteFile(cache, "other login")
	if err := os.RemoveAll(moved); err != nil {
		t.Fatal(err)
	}
	e.Junction(moved, elsewhere)
	var starts []steamCMDStart
	stubSteamCMD(e, &moved, &starts)
	if i := e.App.Deps().Status(deps.SteamCMD); i.Own {
		t.Fatalf("redirected folder counts as own: %+v", i)
	}
	for _, action := range []string{"login", "local-forget"} {
		if err := e.App.SteamAccountAction(action); err == nil || !strings.Contains(err.Error(), "not installed by RimArcho") {
			t.Fatalf("%s: %v", action, err)
		}
	}
	if len(starts) != 0 {
		t.Fatalf("SteamCMD started: %+v", starts)
	}
	if err := e.App.ForgetAccounts(); err == nil {
		t.Fatal("forgetting followed the redirected folder")
	}
	if _, err := os.Stat(cache); err != nil {
		t.Fatal("the cache behind the link was removed")
	}
	if err := e.App.RemoveDep(deps.SteamCMD); err == nil {
		t.Fatal("removal followed the redirected folder")
	}
}

// Naming the SteamCMD folder's current location on the folders page does not make the folder
// RimArcho's own: it may be any SteamCMD (a tools folder, another Mod manager's). It stays
// external, the refusal says what to do, and uninstall leaves it alone; this also undoes an
// earlier move's record.
func TestLocatedSteamCMDStaysExternal(t *testing.T) {
	t.Parallel()
	for _, movedBefore := range []bool{false, true} {
		t.Run(map[bool]string{false: "default", true: "moved before"}[movedBefore], func(t *testing.T) {
			e := testkit.New(t)
			e.App.SteamCMDNoPath = true
			e.MustRun("config", "set", "steamcmd.account", "fixture-player")
			own := filepath.Join(e.App.LocalDir(), "steamcmd")
			e.WriteFile(filepath.Join(own, deps.SteamCMDExecutable()), "stub marker")
			if movedBefore {
				if _, err := e.App.MoveDirectory("steamcmd-tool", filepath.Join(e.Root, "Moved")); err != nil {
					t.Fatal(err)
				}
				if !e.App.SteamAccountStatus().Managed {
					t.Fatal("own copy not managed after its move")
				}
			}
			picked := filepath.Join(e.Root, "RimSort", "steamcmd")
			cache := filepath.Join(picked, "config", "config.vdf")
			e.WriteFile(filepath.Join(picked, deps.SteamCMDExecutable()), "another manager's copy")
			e.WriteFile(cache, "another manager's login")
			if err := e.App.SetDirectory("steamcmd-tool", picked); err != nil {
				t.Fatal(err)
			}
			if i := e.App.Deps().Status(deps.SteamCMD); i.Own || i.Path != filepath.Join(picked, deps.SteamCMDExecutable()) {
				t.Fatalf("located folder: %+v", i)
			}
			var starts []steamCMDStart
			stubSteamCMD(e, &picked, &starts)
			for _, action := range []string{"login", "logout", "local-forget"} {
				err := e.App.SteamAccountAction(action)
				if err == nil || err.Error() != app.ErrExternalSteamCMDLogin || !strings.Contains(err.Error(), "use default") {
					t.Fatalf("%s: %v", action, err)
				}
			}
			if len(starts) != 0 {
				t.Fatalf("SteamCMD started: %+v", starts)
			}
			if err := e.App.ForgetAccounts(); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(cache); err != nil {
				t.Fatal("the located folder's login cache was removed")
			}
			p, err := e.App.PlanUninstall(app.UninstallOptions{})
			if err != nil {
				t.Fatal(err)
			}
			for _, step := range p.Steps {
				for _, it := range step.Items {
					if it.Do != app.DoLeave && it.Do != app.DoKeep && source.Within(picked, it.Path) {
						t.Fatalf("uninstall deletes the located folder: %+v", it)
					}
				}
			}
			for _, dir := range p.AfterExit.Dirs {
				if source.Within(picked, dir) {
					t.Fatalf("located folder deleted after exit via %s", dir)
				}
			}
			if err := e.App.RemoveDep(deps.SteamCMD); err == nil {
				t.Fatal("removal accepted for the located folder")
			}
		})
	}
}

// state-steamcmd-account: the account record belongs to RimArcho's SteamCMD, wherever the
// directories page moves it: signed in before a move, it still is after.
func TestSteamRecordFollowsMove(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.App.SteamCMDNoPath = true
	own := filepath.Join(e.App.LocalDir(), "steamcmd")
	e.WriteFile(filepath.Join(own, deps.SteamCMDExecutable()), "stub marker")
	e.MustRun("config", "set", "steamcmd.account", "fixture-player")
	var starts []steamCMDStart
	stubSteamCMD(e, &own, &starts)
	if err := e.App.SteamAccountAction("login"); err != nil {
		t.Fatal(err)
	}
	before := e.App.SteamAccountStatus()
	if !before.LoggedIn {
		t.Fatalf("not signed in: %+v", before)
	}
	moved := filepath.Join(e.Root, "Tools", "SteamCMD")
	e.MkdirAll(filepath.Dir(moved))
	if _, err := e.App.MoveDirectory("steamcmd-tool", moved); err != nil {
		t.Fatal(err)
	}
	if s := e.App.SteamAccountStatus(); !s.LoggedIn || !s.Verified.Equal(before.Verified) || s.State != before.State {
		t.Fatalf("after the move: %+v, before: %+v", s, before)
	}
}

// Records written before the own SteamCMD's records were kept under its default path were
// keyed by its moved path: they are still read (and kept) there.
func TestSteamRecordBeforeMoveKeyIsRead(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.App.SteamCMDNoPath = true
	own := filepath.Join(e.App.LocalDir(), "steamcmd")
	e.WriteFile(filepath.Join(own, deps.SteamCMDExecutable()), "stub marker")
	e.MustRun("config", "set", "steamcmd.account", "fixture-player")
	moved := filepath.Join(e.Root, "Tools", "SteamCMD")
	e.MkdirAll(filepath.Dir(moved))
	if _, err := e.App.MoveDirectory("steamcmd-tool", moved); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(moved, deps.SteamCMDExecutable())
	h := sha256.Sum256([]byte(strings.ToLower(exe) + "\x00" + "fixture-player"))
	legacy := "account:steamcmd:" + hex.EncodeToString(h[:]) + ":"
	if err := e.App.Store.SetMeta(legacy, `{"state":"signed in","loggedIn":true,"verified":"2026-12-01T10:00:00Z"}`); err != nil {
		t.Fatal(err)
	}
	if s := e.App.SteamAccountStatus(); !s.LoggedIn || s.State != "signed in" {
		t.Fatalf("a record under the moved path is lost: %+v", s)
	}
}
