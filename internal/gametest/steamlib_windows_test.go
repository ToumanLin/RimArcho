package gametest

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// loadSteamLibrary loads a system library under the name of Steam's into this process, as a
// Mod that gets past the hook (NativeLibrary.Load, a resolver of its own) would the real one.
func loadSteamLibrary(dir string) error {
	b, err := os.ReadFile(filepath.Join(os.Getenv("SystemRoot"), "System32", "version.dll"))
	if err != nil {
		return err
	}
	path := filepath.Join(dir, "steam_api64.dll")
	if err := os.WriteFile(path, b, 0o644); err != nil {
		return err
	}
	_, err = syscall.LoadLibrary(path)
	return err
}

// 20 §2 "Offline": the refusal does not replace the stop: a Steam library in the game's
// process ends the run at once as steam-touched, whatever the hook refused before.
func TestRule20LoadedSteamLibraryStopsRun(t *testing.T) {
	t.Parallel()
	o := offlineOptions(t, "offline-asked-loaded")
	o.Map, o.Timeout = true, 60*time.Second
	r, err := Run(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if ev := r.Offline; r.Status != "steam-touched" || ev == nil || ev.SteamLibrary != "steam_api64.dll" || ev.SteamRefused == nil {
		t.Fatalf("status %s, offline %+v", r.Status, ev)
	}
	if r.TotalSeconds > 30 {
		t.Fatalf("stopped after %.1fs", r.TotalSeconds)
	}
}
