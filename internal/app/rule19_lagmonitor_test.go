package app_test

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/gametest"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 19 §10: a lag analysis of a list without Archo Monitor is refused at once: nothing would
// measure or quit the game, so the run went on to its time limit (30 minutes and more) before
// it said why. No step begins, no game starts and no test data is made, for the current list
// and for one named with --plan; with Monitor in the list the run goes ahead.
func TestRule19LagRefusesAListWithoutMonitor(t *testing.T) {
	t.Parallel()
	e := offlineEnv(t, true)
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5028 rev893\n")
	e.WriteMod(filepath.Join(e.Game, "Mods", "Monitor"), testkit.Mod{PackageID: app.MonitorPackage, Name: "Archo Monitor", Author: "Tester"})
	e.MustRun("scan")
	e.MustRun("disable", "pkg:"+app.MonitorPackage) // the scan puts a new one in the list
	started := 0
	e.App.TestGameStart = func(*exec.Cmd) error { started++; return errors.New("no game in a test") }
	e.App.TestGameStartHidden = func(*exec.Cmd) (gametest.Process, string, error) {
		started++
		return nil, "", errors.New("no game in a test")
	}
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	e.WriteFile(filepath.Join(e.UserData, "Saves", "Colony.rws"), "<savegame><meta><gameVersion>1.7.5028 rev893</gameVersion><modIds><li>ludeon.rimworld</li></modIds><modSteamIds><li>0</li></modSteamIds><modNames><li>Core</li></modNames></meta></savegame>")
	for _, plan := range []string{"", st.Plan.Name} {
		steps := 0
		_, err := e.App.AnalyzeLag(context.Background(), app.LagOptions{Save: "Colony", Plan: plan, Step: func(app.LagStep) { steps++ }})
		if err == nil || !strings.Contains(err.Error(), "needs Archo Monitor") || !strings.Contains(err.Error(), "nothing was started") {
			t.Fatalf("plan %q: %v", plan, err)
		}
		if steps != 0 || started != 0 {
			t.Fatalf("plan %q: %d steps, %d games started", plan, steps, started)
		}
		if fs, _ := filepath.Glob(filepath.Join(e.Home, "tests", "*")); len(fs) != 0 {
			t.Fatalf("plan %q: test data was made: %v", plan, fs)
		}
	}
	e.MustRun("enable", "pkg:"+app.MonitorPackage)
	if _, err := e.App.AnalyzeLag(context.Background(), app.LagOptions{Save: "Colony"}); err == nil || started != 1 {
		t.Fatalf("with Archo Monitor in the list: %d games started, %v", started, err)
	}
}
