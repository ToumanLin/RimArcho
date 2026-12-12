package app_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
)

// 11 §2 "Only Valve's library": a Windows game whose steam_api64.dll is not Valve's (a Steam
// emulator) gets no worker at all: the library is neither copied nor loaded, so the emulator's
// own "cannot start" dialog never appears; Workshop calls are "Steam not available" of kind
// not-valve, which the vote buttons read quietly. A non-Valve copy an earlier RimArcho left in
// the runtime folder is replaced by the game's genuine one.
func TestRule11NotValveLibrary(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the signature check is Windows'")
	}
	t.Parallel()
	e := setup(t, false)
	e.App.SteamLibCheck = steamworks.CheckLib
	calls := 0
	e.App.SteamWorker = func(string, []string) (string, error) { calls++; return "", nil }
	src := filepath.Join(e.Game, steamworks.LibName)
	e.WriteFile(src, "SOVEREIGN emulator stand-in")
	stale := filepath.Join(e.App.LocalDir(), "steam", steamworks.LibName)
	e.WriteFile(stale, "SOVEREIGN copied by an earlier RimArcho")

	_, err := e.App.SteamRuntime()
	if err == nil || !strings.Contains(err.Error(), steamworks.NotValve) {
		t.Fatalf("runtime: %v", err)
	}
	_, err = e.App.WorkshopVote("ws:7100", "")
	var u *app.SteamUnavailable
	if !errors.As(err, &u) || u.Kind() != "not-valve" || !errors.Is(err, app.ErrSteamUnavailable) {
		t.Fatalf("vote read: %v", err)
	}
	if calls != 0 {
		t.Fatalf("the worker started %d times for a library that is not Valve's", calls)
	}

	// the game's library is genuine again (Steam verified the files): the stale copy is
	// replaced, though it is as long and newer than the game's
	e.App.SteamLibCheck = func(p string) error {
		if b, _ := os.ReadFile(p); strings.HasPrefix(string(b), "SOVEREIGN") {
			return errors.New(steamworks.NotValve)
		}
		return nil
	}
	e.WriteFile(src, "Valve's library, same len")
	e.WriteFile(stale, "SOVEREIGN copy, same lens")
	dir, err := e.App.SteamRuntime()
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, steamworks.LibName)); string(b) != "Valve's library, same len" {
		t.Fatalf("runtime copy: %q", b)
	}
}
