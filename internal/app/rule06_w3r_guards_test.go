package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/logs"
)

// 06 §7: a pack's run reads its companion in the pack's own userdata folder: the run's
// data root is the pack's, not the Game Config's, and the companion is looked up there.
func TestRule06PackRunCompanionInPackUserData(t *testing.T) {
	envRoot, packRoot := t.TempDir(), t.TempDir()
	st := &LoadoutState{Ix: &Index{Env: &env.Environment{UserDataRoot: envRoot}}}
	a := &App{}
	if got := a.RunDataRoot(st, RunWhat{Pack: "p", UserData: packRoot}); got != packRoot {
		t.Fatalf("pack run data root %q, want %q", got, packRoot)
	}
	if got := a.RunDataRoot(st, RunWhat{}); got != envRoot {
		t.Fatalf("list run data root %q, want %q", got, envRoot)
	}
	logPath := filepath.Join(packRoot, "Player.log")
	if err := os.WriteFile(logPath, []byte("RimWorld 1.6.4633 rev1261\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mon := filepath.Join(packRoot, logs.MonitorLog)
	if err := os.WriteFile(mon, []byte(`{"timestamp":"2026-11-21 10:00:00.000","kind":"session","source":"archo-monitor","schema":1,"context":{"session":"s1"}}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := CompanionForRun(logPath, a.RunDataRoot(st, RunWhat{Pack: "p", UserData: packRoot})); got != mon {
		t.Fatalf("companion %q, want %q", got, mon)
	}
}
