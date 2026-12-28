package app_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/gametest"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// offlineEnv is a 1.7 game with Harmony (1.7 library) and a Mod from the Workshop, and a Mod
// in the game's Mods/.
func offlineEnv(t *testing.T, harmony bool) *testkit.Env {
	e := testkit.New(t)
	e.AddEnv(true)
	e.WriteFile(filepath.Join(e.Game, "Waylith.dll"), "MZ")
	e.WriteFile(filepath.Join(e.Game, "RimWorld.exe"), "MZ")
	files := map[string]string{"Assemblies/0Harmony.dll": "MZ"}
	if harmony {
		files["1.7/Assemblies/0Harmony.dll"] = "MZ"
	}
	e.AddWorkshop("2009463077", testkit.Mod{PackageID: "brrainz.harmony", Name: "Harmony", Files: files})
	e.AddWorkshop("1001", testkit.Sample("tester.a", "A"))
	e.WriteMod(filepath.Join(e.Game, "Mods", "B"), testkit.Sample("tester.b", "B"))
	e.WriteModsConfig("1.7.5028 rev893", "ludeon.rimworld", "brrainz.harmony", "tester.a", "tester.b")
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	e.App.SteamRunning = func() bool { return true }
	scanNow(t, e)
	return e
}

// hookedGame stands in for a game the test hook patched: the hook's files come first, then
// the game (fakeTestGame); during says what the run's game would see.
func hookedGame(t *testing.T, during func(cmd *exec.Cmd)) (func(*exec.Cmd) error, func(*exec.Cmd) (gametest.Process, string, error)) {
	start := fakeTestGame(t, "menu", "")
	visible := func(cmd *exec.Cmd) error {
		env := map[string]string{}
		for _, kv := range cmd.Environ() {
			k, v, _ := strings.Cut(kv, "=")
			env[k] = v
		}
		if dir := env["ARCHO_TESTRUN_DIR"]; dir != "" {
			os.WriteFile(filepath.Join(dir, "hook-ready.json"), []byte(`{"status":"patched"}`), 0o644)
			os.WriteFile(filepath.Join(dir, "steam-skipped.json"), []byte(`{}`), 0o644)
		}
		during(cmd)
		return start(cmd)
	}
	hidden := func(cmd *exec.Cmd) (gametest.Process, string, error) {
		if err := visible(cmd); err != nil {
			return nil, "", err
		}
		return gametest.CmdProcess(cmd), "ArchoTestRun-test", nil
	}
	return visible, hidden
}

func dirNames(t *testing.T, dir string) []string {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var out []string
	for _, d := range ents {
		out = append(out, d.Name())
	}
	return out
}

// 20 §2 "Offline": a 1.7 run links every plan Mod outside Data/ (the Workshop one too, with
// Steam running) into its own Mods folder, names that folder and the Harmony inside it to the
// hook, writes the list with plain packageIds, and leaves the game's Mods/ untouched; the
// links are gone after the run, and the report says it ran offline.
func TestRule20OfflineRunUsesOwnModsFolder(t *testing.T) {
	t.Parallel()
	e := offlineEnv(t, true)
	gameMods := dirNames(t, filepath.Join(e.Game, "Mods"))
	var linked []string
	var harmony, config string
	e.App.TestGameStart, e.App.TestGameStartHidden = hookedGame(t, func(cmd *exec.Cmd) {
		for _, kv := range cmd.Environ() {
			if v, ok := strings.CutPrefix(kv, "ARCHO_TESTRUN_MODS="); ok {
				linked = dirNames(t, v)
			}
			if v, ok := strings.CutPrefix(kv, "ARCHO_TESTRUN_HARMONY="); ok {
				harmony = v
			}
			if v, ok := strings.CutPrefix(kv, "ARCHO_TESTRUN_DIR="); ok {
				b, _ := os.ReadFile(filepath.Join(filepath.Dir(filepath.Dir(v)), "userdata", "Config", "ModsConfig.xml"))
				config = string(b)
			}
		}
		if got := dirNames(t, filepath.Join(e.Game, "Mods")); !slices.Equal(got, gameMods) {
			t.Errorf("the game's Mods/ during the run: %v, before %v", got, gameMods)
		}
	})
	r, err := e.App.TestRun(context.Background(), app.TestRunOptions{Timeout: 10 * time.Second, Settle: time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if len(linked) != 3 || !strings.HasSuffix(harmony, filepath.Join("1.7", "Assemblies", "0Harmony.dll")) || !strings.Contains(harmony, linked[0][:len(app.DeployPrefix)]) {
		t.Fatalf("links during the run %v, harmony %s", linked, harmony)
	}
	if strings.Contains(config, "_steam") || !strings.Contains(config, "<li>tester.a</li>") || !strings.Contains(config, "<li>tester.b</li>") {
		t.Fatalf("ModsConfig.xml of the run:\n%s", config)
	}
	if r.Status != "menu" || len(r.Missing) != 0 || len(r.Linked) != 3 {
		t.Fatalf("status %s, missing %+v, linked %v", r.Status, r.Missing, r.Linked)
	}
	ev := r.Evidence
	if ev == nil || ev.Offline == nil || ev.Offline.Hook != "patched" || ev.OfflineNote != "" || ev.FailedStep != "" {
		t.Fatalf("evidence %+v", ev)
	}
	if got := dirNames(t, filepath.Join(e.Game, "Mods")); !slices.Equal(got, gameMods) {
		t.Fatalf("the game's Mods/ after the run: %v, before %v", got, gameMods)
	}
	if left := dirNames(t, filepath.Join(e.App.Home, "tests")); len(left) == 1 {
		if mods := dirNames(t, filepath.Join(e.App.Home, "tests", left[0], "mods")); len(mods) != 0 {
			t.Fatalf("links left after the run: %v", mods)
		}
	}
}

// 20 §2 "Offline": without an installed 1.7 Harmony a 1.7 run cannot be kept offline, so it
// is refused before anything is linked or started; --online runs it as before.
func TestRule20OfflineNeedsHarmony(t *testing.T) {
	t.Parallel()
	e := offlineEnv(t, false)
	started := false
	e.App.TestGameStart, e.App.TestGameStartHidden = hookedGame(t, func(*exec.Cmd) { started = true })
	_, err := e.App.TestRun(context.Background(), app.TestRunOptions{Timeout: 10 * time.Second, Settle: time.Millisecond})
	if err == nil || !strings.Contains(err.Error(), "--online") || strings.Contains(err.Error(), "offline") || started {
		t.Fatalf("err %v, started %t", err, started)
	}
	r, err := e.App.TestRun(context.Background(), app.TestRunOptions{Online: true, Visible: true, Timeout: 10 * time.Second, Settle: time.Millisecond})
	if err != nil || !started || r.Evidence.Offline != nil || r.Evidence.OfflineNote != "Steam allowed (--online)" || r.Evidence.Window != "visible" {
		t.Fatalf("online run: err %v, started %t, evidence %+v", err, started, r.Evidence)
	}
}
