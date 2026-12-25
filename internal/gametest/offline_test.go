package gametest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestHookRequestReplacesRatherThanTruncating(t *testing.T) {
	path := filepath.Join(t.TempDir(), "request.txt")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	const request = "shot=menu.png\ncheck=1\n"
	if err := publishHookFile(path, request); err != nil {
		t.Fatal(err)
	}
	if old, err := os.ReadFile(path + ".old"); err != nil || string(old) != "old" {
		t.Fatalf("previous request modified in place: %q: %v", old, err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != request {
		t.Fatalf("published %q: %v", got, err)
	}
}

// offlineHelper stands in for the test hook in TestGameHelper: it reports before any output,
// as the real hook does before Main, and answers one request.
func offlineHelper(mode, dir string) {
	switch mode {
	case "offline-nohook":
		return // the hook never ran
	case "offline-refused":
		publishHookFile(filepath.Join(dir, "hook-error.txt"), "InvalidOperationException: this game build has no type Verse.Steam.SteamManager\n")
		os.Exit(170)
	}
	publishHookFile(filepath.Join(dir, "hook-ready.json"), `{"status":"patched","mods_folder":`+quote(os.Getenv("ARCHO_TESTRUN_MODS"))+`}`)
	publishHookFile(filepath.Join(dir, "steam-skipped.json"), `{"steam_initialized":false}`)
	if strings.HasPrefix(mode, "offline-asked") {
		publishHookFile(filepath.Join(dir, "steam-refused.json"), askedJSON)
	}
	if mode == "offline-asked-loaded" && loadSteamLibrary(dir) != nil {
		os.Exit(92)
	}
	if mode == "offline-asked-quit" {
		os.Exit(0)
	}
	go func() {
		req := filepath.Join(dir, "request.txt")
		for {
			b, err := os.ReadFile(req)
			if err != nil || len(b) == 0 {
				time.Sleep(50 * time.Millisecond)
				continue
			}
			os.Remove(req)
			resp := `{"steam_initialized":false,"program_state":"Playing"`
			for _, line := range strings.Split(string(b), "\n") {
				if shot, ok := strings.CutPrefix(line, "shot="); ok {
					os.WriteFile(shot, []byte("png"), 0o644)
					resp += `,"shot":` + quote(shot)
				}
				if line == "check=1" {
					resp += `,"check":{"issues":[{"package_id":"tester.bad","official":false,"def_type":"ThingDef","def":"Widget","field":"costList[0]","issue":"count 0"}],"total":1}`
				}
			}
			publishHookFile(filepath.Join(dir, "response.json"), resp+"}")
			return
		}
	}()
}

// askedJSON is the hook's file after one refused load.
const askedJSON = `{"count":2,"callers":[{"library":"steam_api64","folder":"asker","assembly":"TestMod","method":"TestMod.Ask","count":2}]}`

// 20 §2 "Offline": a refused load does not end the run: it reaches its target, with the
// refusals in its evidence; a game that quits right after one still has them.
func TestRule20RefusedSteamGoesOn(t *testing.T) {
	t.Parallel()
	for mode, want := range map[string]string{"offline-asked-map": "map", "offline-asked-quit": "exited"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			o := offlineOptions(t, mode)
			o.Map = true
			writeTestFile(t, filepath.Join(o.RunDir, "steam-refused.json"), `{"count":9}`) // an earlier run's
			r, err := Run(context.Background(), o)
			if err != nil {
				t.Fatal(err)
			}
			ev := r.Offline
			if r.Status != want || ev == nil || ev.SteamLibrary != "" || ev.SteamRefused == nil || ev.SteamRefused.Count != 2 || len(ev.SteamRefused.Callers) != 1 || ev.SteamRefused.Callers[0].Folder != "asker" {
				t.Fatalf("status %s, offline %+v", r.Status, ev)
			}
		})
	}
}

func quote(s string) string { return `"` + strings.ReplaceAll(s, `\`, `\\`) + `"` }

// offlineOptions is a 1.7 run with the offline hook, its Mods folder holding a Harmony.
func offlineOptions(t *testing.T, mode string) Options {
	o := testOptions(t, mode, true)
	o.Offline = &Offline{Mods: filepath.Join(filepath.Dir(o.RunDir), "mods")}
	o.Offline.Harmony = filepath.Join(o.Offline.Mods, "h", "0Harmony.dll")
	writeTestFile(t, o.Offline.Harmony, "fake")
	return o
}

// 20 §2 "Offline": a 1.7 run names the test hook after the console hook, with the run's Mods
// folder and Harmony, and records what the hook reported: patched, Steam's start skipped,
// Steam not initialized when asked on arrival, the screenshot and the self-checks.
func TestRule20OfflineRunRecordsSteamSkipped(t *testing.T) {
	t.Parallel()
	o := offlineOptions(t, "offline-map")
	o.Map, o.SelfCheck = true, true
	start := o.Start
	o.Start = func(cmd *exec.Cmd) error {
		env := strings.Join(cmd.Environ(), "\n") + "\n"
		hooks := filepath.Join(o.RunDir, consoleHookName) + string(os.PathListSeparator) + filepath.Join(o.RunDir, testHookName)
		for _, want := range []string{"DOTNET_STARTUP_HOOKS=" + hooks, "ARCHO_TESTRUN_DIR=" + o.RunDir, "ARCHO_TESTRUN_MODS=" + o.Offline.Mods, "ARCHO_TESTRUN_HARMONY=" + o.Offline.Harmony} {
			if !strings.Contains(env, want+"\n") {
				t.Errorf("environment lacks %s", want)
			}
		}
		if b, err := os.ReadFile(filepath.Join(o.RunDir, testHookName)); err != nil || !bytes.Equal(b, testHook) {
			t.Errorf("test hook file: %v", err)
		}
		return start(cmd)
	}
	writeTestFile(t, filepath.Join(o.RunDir, "hook-error.txt"), "left by an earlier run")
	r, err := Run(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	ev := r.Offline
	if r.Status != "map" || ev == nil || ev.Hook != "patched" || !ev.SteamSkipped || ev.SteamInitialized == nil || *ev.SteamInitialized || ev.ModsFolder != o.Offline.Mods {
		t.Fatalf("status %s, offline %+v", r.Status, ev)
	}
	if len(r.Screenshots) != 1 || filepath.Base(r.Screenshots[0]) != "screenshot-map.png" {
		t.Fatalf("screenshots %v", r.Screenshots)
	}
	if sc := r.SelfCheck; sc == nil || sc.Total != 1 || sc.Issues[0].Key() != "ThingDef|Widget|costList[0]|count 0" {
		t.Fatalf("self-check %+v", sc)
	}
}

// 20 §2 "Offline": fail closed. A hook that refused the game build, a game that wrote output
// before the hook reported (the hook runs before Main), and a game that restarted itself
// (the replacement meets the hook, which stops it) end the run as offline-failed.
func TestRule20OfflineFailsClosed(t *testing.T) {
	t.Parallel()
	for mode, want := range map[string]string{
		"offline-refused": "no type Verse.Steam.SteamManager",
		"offline-nohook":  "",
		"offline-restart": "restarted itself",
	} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			o := offlineOptions(t, mode)
			o.Map, o.Timeout = true, 20*time.Second
			r, err := Run(context.Background(), o)
			if err != nil {
				t.Fatal(err)
			}
			ev := r.Offline
			if r.Status != "offline-failed" || ev == nil || ev.Hook == "patched" || !strings.Contains(ev.Error, want) {
				t.Fatalf("status %s, offline %+v", r.Status, ev)
			}
			if r.TotalSeconds > 15 {
				t.Fatalf("stopped after %.1fs", r.TotalSeconds)
			}
		})
	}
}

// 20 §2: a 1.6 game is no .NET program: an offline request leaves it as before, without the hook.
func TestRule20OfflineSkips16(t *testing.T) {
	t.Parallel()
	o := testOptions(t, "menu", false)
	o.Offline = &Offline{Mods: t.TempDir(), Harmony: "x"}
	r, err := Run(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != "menu" || r.Offline != nil {
		t.Fatalf("status %s, offline %+v", r.Status, r.Offline)
	}
	if _, err := os.Stat(filepath.Join(o.RunDir, testHookName)); !os.IsNotExist(err) {
		t.Fatalf("hook written for 1.6: %v", err)
	}
}

// 20 §2 "Hidden": a hidden run starts the game on a desktop of its own, still capturing its
// output, and reports the desktop.
func TestRule20HiddenRunUsesOwnDesktop(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("hidden desktops are a Windows feature")
	}
	t.Parallel()
	o := testOptions(t, "menu", true)
	testExe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	seen := filepath.Join(t.TempDir(), "desktop.txt")
	o.Hidden = true
	o.Start = func(*exec.Cmd) error { t.Error("started visibly"); return nil }
	o.StartHidden = func(cmd *exec.Cmd) (Process, string, error) {
		helperCommand(cmd, testExe, "menu", o, true)
		cmd.Env = append(cmd.Env, "RIMARCHO_HELPER_DESKTOP="+seen)
		return startHidden(cmd)
	}
	r, err := Run(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(seen)
	if r.Status != "menu" || !strings.HasPrefix(r.Desktop, "ArchoTestRun-") || string(got) != r.Desktop {
		t.Fatalf("status %s, desktop %q, the game saw %q", r.Status, r.Desktop, got)
	}
	if b, _ := os.ReadFile(filepath.Join(o.RunDir, "stdout.log")); !bytes.Contains(b, []byte("stdout captured")) || !bytes.Contains(b, []byte("stderr captured")) {
		t.Fatalf("output not captured: %q", b)
	}
	if r.ExitCode == nil {
		t.Fatal("no exit code")
	}
}

// TestTestHookBuilt fails when testhook/StartupHook.cs changed without testhook/build.ps1.
func TestTestHookBuilt(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("testhook", "StartupHook.cs"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join("testhook", "source.sha256"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(bytes.ReplaceAll(src, []byte("\r\n"), []byte("\n")))
	if got := hex.EncodeToString(sum[:]); got != strings.TrimSpace(string(want)) {
		t.Fatalf("StartupHook.cs hashes to %s, built from %s: run pwsh internal/gametest/testhook/build.ps1", got, want)
	}
}

// 20 §2 "Offline": a game build that turns .NET startup hooks off is refused before it starts:
// the hook would not run, and the game starts Steam first thing.
func TestRule20OfflineRefusesHooksOff(t *testing.T) {
	t.Parallel()
	o := offlineOptions(t, "offline-map")
	writeTestFile(t, filepath.Join(o.GameRoot, "RimWorld.runtimeconfig.json"), `{"runtimeOptions":{"configProperties":{"System.StartupHookProvider.IsSupported":false}}}`)
	o.Start = func(*exec.Cmd) error { t.Error("started"); return nil }
	if r, err := Run(context.Background(), o); err == nil || r != nil || !strings.Contains(err.Error(), "startup hooks off") {
		t.Fatalf("result %+v, err %v", r, err)
	}
}

// 20 §2: a 1.7 game that crashed shows a dialog and stays alive; the run stops at its crash
// line with status crashed and the crash report's path, instead of waiting out the timeout.
func TestRule20CrashedGameStopsTheRun(t *testing.T) {
	t.Parallel()
	o := testOptions(t, "crash", true)
	o.Timeout = 25 * time.Second
	r, err := Run(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != "crashed" || r.CrashReport != `C:\Crashes\crash-1.txt` || r.TotalSeconds > 15 || r.LastLine == "" {
		t.Fatalf("status %s, report %q, after %.1fs, last %q", r.Status, r.CrashReport, r.TotalSeconds, r.LastLine)
	}
}

// 20 §2 "Offline": with the displays off the game writes no screenshot, so a run does not ask
// for one nor wait for it: the result says why, and the self-checks still run.
func TestRule20NoScreenshotWithTheDisplaysOff(t *testing.T) {
	t.Parallel()
	o := offlineOptions(t, "offline-map")
	o.Map, o.SelfCheck = true, true
	o.DisplaysOff = func() bool { return true }
	r, err := Run(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != "map" || len(r.Screenshots) != 0 || r.ShotSkipped != DisplaysOffNote {
		t.Fatalf("status %s, screenshots %v, skipped %q", r.Status, r.Screenshots, r.ShotSkipped)
	}
	if shots, _ := filepath.Glob(filepath.Join(o.RunDir, "screenshot-*.png")); len(shots) != 0 {
		t.Fatalf("a screenshot was asked for: %v", shots)
	}
	if sc := r.SelfCheck; sc == nil || sc.Total != 1 {
		t.Fatalf("self-check %+v", sc)
	}
}

// 20 §2: at a timeout the hook's answer says what the game was doing: a 1.7 game that loaded
// the save and answered from its main loop as Playing was not paused, and a log naming a CPU
// device ("(Cpu, ...") records the software renderer it drew with (Linux VM round
// 2026-12-14, llvmpipe).
func TestRule20TimeoutRecordsHookStateAndCPUGPU(t *testing.T) {
	t.Parallel()
	o := offlineOptions(t, "offline-playing")
	o.Ticks, o.MapQuiet, o.Timeout = 100_000_000, time.Hour, 3*time.Second
	o.Save = filepath.Join(t.TempDir(), "Colony.rws")
	writeTestFile(t, o.Save, "<savegame>colony</savegame>")
	r, err := Run(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != "timeout" || r.Phase != "save" || r.State != "Playing" {
		t.Fatalf("status %q phase %q state %q, want timeout, save, Playing", r.Status, r.Phase, r.State)
	}
	if r.CPUGPU != "llvmpipe (LLVM 20.1.2, 256 bits)" {
		t.Fatalf("CPU device %q", r.CPUGPU)
	}
}
