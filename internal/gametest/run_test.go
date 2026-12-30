package gametest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/logs"
	testhide "github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func testOptions(t *testing.T, mode string, waylith bool) Options {
	t.Helper()
	// Run resolves paths; resolve here too so 8.3 short TEMP names (TOUMAN~1) compare equal.
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	o := Options{
		GameRoot: filepath.Join(base, "game"), DataDir: filepath.Join(base, "data"),
		RunDir: filepath.Join(base, "run with spaces"), Timeout: 5 * time.Second,
		Settle: time.Millisecond, MapQuiet: time.Millisecond,
		// the host's real displays may be asleep (a night run): a test says off itself
		DisplaysOff: func() bool { return false },
	}
	writeTestFile(t, filepath.Join(o.GameRoot, "RimWorldWin64.exe"), "fake")
	writeTestFile(t, filepath.Join(o.GameRoot, "RimWorld.exe"), "fake")
	version := "1.6.4871 rev1261"
	if waylith {
		version = "1.7.4985 rev1269"
		writeTestFile(t, filepath.Join(o.GameRoot, "Waylith.dll"), "fake")
	}
	writeTestFile(t, filepath.Join(o.GameRoot, "Version.txt"), version)
	writeTestFile(t, filepath.Join(o.DataDir, "Config", "ModsConfig.xml"), "<ModsConfigData/>")
	writeTestFile(t, filepath.Join(o.DataDir, "ShaderCache", "reused"), "cache")
	testExe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	o.Start = func(cmd *exec.Cmd) error {
		if cmd.Dir != o.GameRoot {
			t.Errorf("working directory %q", cmd.Dir)
		}
		if _, err := os.Stat(filepath.Join(o.DataDir, "Config", "Knowledge.xml")); !os.IsNotExist(err) {
			t.Errorf("old knowledge marker not removed: %v", err)
		}
		hook := filepath.Join(o.RunDir, consoleHookName)
		// The console hook comes first; an offline run names the test hook after it.
		if hasHook := slices.ContainsFunc(cmd.Environ(), func(kv string) bool {
			return kv == "DOTNET_STARTUP_HOOKS="+hook || strings.HasPrefix(kv, "DOTNET_STARTUP_HOOKS="+hook+string(os.PathListSeparator))
		}); hasHook != waylith {
			t.Errorf("UTF-8 console hook in environment: %t, want %t", hasHook, waylith)
		}
		if b, err := os.ReadFile(hook); waylith && (err != nil || !bytes.Equal(b, consoleHook)) {
			t.Errorf("console hook file: %v", err)
		}
		helperCommand(cmd, testExe, mode, o, waylith)
		return cmd.Start()
	}
	return o
}

// helperCommand makes cmd start TestGameHelper in mode instead of the game.
func helperCommand(cmd *exec.Cmd, testExe, mode string, o Options, waylith bool) {
	cmd.Env = append(cmd.Environ(), "RIMARCHO_GAME_HELPER="+mode,
		"RIMARCHO_HELPER_DATA="+o.DataDir, "RIMARCHO_HELPER_LOG="+filepath.Join(o.RunDir, "Player.log"),
		fmt.Sprintf("RIMARCHO_HELPER_WAYLITH=%t", waylith))
	cmd.Path = testExe
	cmd.Args = []string{testExe, "-test.run=^TestGameHelper$"}
}

func assertResult(t *testing.T, o Options, r *Result, status string) {
	t.Helper()
	if r == nil || r.Status != status {
		t.Fatalf("result %+v, want %s", r, status)
	}
	if r.TotalSeconds <= 0 || r.ExitCode == nil {
		t.Fatalf("missing timing or exit code: %+v", r)
	}
	b, err := os.ReadFile(filepath.Join(o.RunDir, "result.json"))
	if err != nil {
		t.Fatal(err)
	}
	var stored Result
	if err := json.Unmarshal(b, &stored); err != nil || !reflect.DeepEqual(&stored, r) {
		t.Fatalf("stored %+v differs from %+v: %v", stored, r, err)
	}
	for _, path := range []string{r.LogPath, filepath.Join(o.RunDir, "stdout.log"),
		filepath.Join(o.DataDir, "Config", "ModsConfig.xml"), filepath.Join(o.DataDir, "ShaderCache", "reused")} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("artifact %s: %v", path, err)
		}
	}
}

func TestRunMenu(t *testing.T) {
	for _, waylith := range []bool{false, true} {
		t.Run(fmt.Sprint(waylith), func(t *testing.T) {
			t.Parallel()
			o := testOptions(t, "menu", waylith)
			// The game logs a late error 600 ms after the menu. A 3 s settle waits for it;
			// testOptions' 1 ms left it to the 500 ms sampling, which a loaded machine
			// lost (17 §4). The timeout only has to outlast the settle.
			o.Settle, o.Timeout = 3*time.Second, 30*time.Second
			writeTestFile(t, filepath.Join(o.DataDir, "Config", "Knowledge.xml"), "old marker")
			o.ExtraArgs = []string{"-some-option", "value with spaces"}
			r, err := Run(context.Background(), o)
			if err != nil {
				t.Fatal(err)
			}
			assertResult(t, o, r, "menu")
			if r.Waylith != waylith || r.LoadSeconds <= 0 || r.TotalSeconds <= r.LoadSeconds {
				t.Fatalf("result: %+v", r)
			}
			want := []string{"-savedatafolder=" + o.DataDir}
			if waylith {
				want = append(want, "-NoFileLog", "-NoCrashDialog")
				if filepath.Base(r.Exe) != "RimWorld.exe" {
					t.Fatalf("exe %q", r.Exe)
				}
			} else {
				want = append(want, "-logfile", r.LogPath, "-popupwindow")
				if filepath.Base(r.Exe) != "RimWorldWin64.exe" {
					t.Fatalf("exe %q", r.Exe)
				}
			}
			want = append(want, o.ExtraArgs...)
			if !reflect.DeepEqual(want, r.Args) {
				t.Fatalf("args %q, want %q", r.Args, want)
			}
			b, err := os.ReadFile(r.LogPath)
			if err != nil || !strings.Contains(string(b), "Late error") {
				t.Fatalf("late log %q: %v", b, err)
			}
			if waylith {
				f, err := logs.Parse(strings.NewReader(string(b)))
				if err != nil || !f.Waylith || f.Version != "1.7.4985 rev1269" || len(f.Entries) != 2 || f.Entries[1].Level != "ERROR" {
					t.Fatalf("log %+v: %v", f, err)
				}
			}
			capture, _ := os.ReadFile(filepath.Join(o.RunDir, "stdout.log"))
			if !strings.Contains(string(capture), "stdout captured") || !strings.Contains(string(capture), "stderr captured") {
				t.Fatalf("capture %q", capture)
			}
		})
	}
}

func TestRunTimeout(t *testing.T) {
	t.Parallel()
	o := testOptions(t, "idle", false)
	o.Timeout = 650 * time.Millisecond
	// A newly written file with an old mtime is not a menu marker.
	o.Start = staleMarkerStarter(o.Start, o.DataDir)
	r, err := Run(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	assertResult(t, o, r, "timeout")
	if r.LoadSeconds != 0 {
		t.Fatalf("stale marker accepted: %+v", r)
	}
}

func staleMarkerStarter(start func(*exec.Cmd) error, dataDir string) func(*exec.Cmd) error {
	return func(cmd *exec.Cmd) error {
		if err := start(cmd); err != nil {
			return err
		}
		path := filepath.Join(dataDir, "Config", "Knowledge.xml")
		if err := os.WriteFile(path, []byte("stale"), 0o644); err != nil {
			panic(err)
		}
		old := time.Now().Add(-time.Hour)
		if err := os.Chtimes(path, old, old); err != nil {
			panic(err)
		}
		return nil
	}
}

// TestRule20UntilExit: a run whose Mod does its work at the main menu ends when the game
// quits by itself, not at the menu; a watcher's word stops a game that no longer goes on,
// and the run plays in the language it was given (20 §2).
func TestRule20UntilExit(t *testing.T) {
	t.Parallel()
	o := testOptions(t, "menu-quit", true)
	o.UntilExit, o.Timeout, o.Language = true, 30*time.Second, "ChineseSimplified"
	r, err := Run(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	assertResult(t, o, r, "exited")
	if *r.ExitCode != 0 || r.LoadSeconds <= 0 || r.TotalSeconds <= r.LoadSeconds {
		t.Fatalf("result %+v", r)
	}
	if b, err := os.ReadFile(filepath.Join(o.DataDir, "Config", "Prefs.xml")); err != nil || !strings.Contains(string(b), "<langFolderName>ChineseSimplified<") {
		t.Fatalf("language: %v %s", err, b)
	}

	o = testOptions(t, "menu", true)
	o.UntilExit, o.Timeout = true, 30*time.Second
	seen := 0
	o.Watch = func() string {
		if seen++; seen < 3 {
			return ""
		}
		return "hung"
	}
	if r, err = Run(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	assertResult(t, o, r, "hung")

	o = testOptions(t, "menu", true)
	o.UntilExit, o.Map = true, true
	if _, err = Run(context.Background(), o); err == nil {
		t.Fatal("a map run that waits for the game to quit was accepted")
	}
}

func TestRunExited(t *testing.T) {
	t.Parallel()
	o := testOptions(t, "exit", true)
	r, err := Run(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	assertResult(t, o, r, "exited")
	if *r.ExitCode != 7 {
		t.Fatalf("exit code %d", *r.ExitCode)
	}
}

func TestRunMap(t *testing.T) {
	for _, waylith := range []bool{false, true} {
		t.Run(fmt.Sprint(waylith), func(t *testing.T) {
			t.Parallel()
			o := testOptions(t, "map", waylith)
			o.Map = true
			o.MapQuiet = 600 * time.Millisecond
			r, err := Run(context.Background(), o)
			if err != nil {
				t.Fatal(err)
			}
			assertResult(t, o, r, "map")
			// Waiting for the late line ends at the fourth 500 ms sample, 2 s after the
			// start; a Windows timer may fire up to a clock tick (15.6 ms) early, so 1.99 s
			// is that sample. Without the wait the run ends a sample or more sooner.
			if !strings.Contains(strings.Join(r.Args, " "), "quicktest") || r.LoadSeconds < 1.95 {
				t.Fatalf("map did not wait for late activity: %+v", r)
			}
		})
	}
}

// A save run copies the save in as autostart.rws, turns dev mode on and stops at the first
// autosave; a map run with ticks does the same on a test map without dev mode (20 §2).
func TestRunSaveAndTicks(t *testing.T) {
	for _, mode := range []string{"save", "ticks"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			o := testOptions(t, mode, false)
			o.Ticks = 3000
			o.MapQuiet = time.Hour // the autosave decides, not a quiet log
			writeTestFile(t, filepath.Join(o.DataDir, "Saves", "Autosave-3.rws"), "an earlier run's autosave")
			writeTestFile(t, filepath.Join(o.DataDir, "Saves", "keep.rws"), "other save")
			if mode == "save" {
				o.Save = filepath.Join(t.TempDir(), "Colony.rws")
				writeTestFile(t, o.Save, "<savegame>colony</savegame>")
			} else {
				o.Map = true
				writeTestFile(t, filepath.Join(o.DataDir, "Saves", "autostart.rws"), "stale")
			}
			r, err := Run(context.Background(), o)
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]string{"save": "save", "ticks": "map"}[mode]
			assertResult(t, o, r, want)
			phase := map[string]string{"save": "save", "ticks": "new"}[mode]
			// The map time runs from the marker to the stop, which comes after arrival: on a
			// loaded runner killing and reaping the game took longer than the first sample,
			// so map time can exceed loading time. It never exceeds the whole run.
			if r.TicksReached != 3000 || r.Phase != phase || r.MapSeconds < 0.5 || r.TotalSeconds < r.MapSeconds || r.TotalSeconds < r.LoadSeconds || r.LastLine != "" {
				t.Fatalf("result %+v", r)
			}
			if slices.Contains(r.Args, "quicktest") != (mode == "ticks") {
				t.Fatalf("args %q", r.Args)
			}
			prefs, _ := os.ReadFile(filepath.Join(o.DataDir, "Config", "Prefs.xml"))
			if !strings.Contains(string(prefs), "<autosaveIntervalDays>0.05</autosaveIntervalDays>") ||
				strings.Contains(string(prefs), "<devMode>True</devMode>") != (mode == "save") ||
				!strings.Contains(string(prefs), "<runInBackground>True</runInBackground>") {
				t.Fatalf("prefs %s", prefs)
			}
			autostart, err := os.ReadFile(filepath.Join(o.DataDir, "Saves", "autostart.rws"))
			if mode == "save" && string(autostart) != "<savegame>colony</savegame>" || mode == "ticks" && !os.IsNotExist(err) {
				t.Fatalf("autostart %q, %v", autostart, err)
			}
			if _, err := os.Stat(filepath.Join(o.DataDir, "Saves", "Autosave-3.rws")); !os.IsNotExist(err) {
				t.Fatalf("an earlier autosave stayed: %v", err)
			}
			if _, err := os.Stat(filepath.Join(o.DataDir, "Saves", "keep.rws")); err != nil {
				t.Fatal(err)
			}
		})
	}
	o := testOptions(t, "idle", false)
	o.Save, o.Map = "x.rws", true
	if _, err := Run(context.Background(), o); err == nil {
		t.Fatal("a save run with a test map accepted")
	}
}

// A run that does not arrive reports the furthest phase and the log's last line.
func TestRunTimeoutLastLine(t *testing.T) {
	t.Parallel()
	o := testOptions(t, "map", false)
	o.Map = true
	o.MapQuiet = time.Hour
	// Any limit times out (the map never goes quiet); it has to outlast the helper's second
	// line, written 700 ms after the marker, which a slow runner starts late.
	o.Timeout = 3 * time.Second
	r, err := Run(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	assertResult(t, o, r, "timeout")
	if r.Phase != "new" || r.LastLine != "03:36:13  INFO Map still loading" || r.MapSeconds <= 0 {
		t.Fatalf("result %+v", r)
	}
}

func TestRunProbe(t *testing.T) {
	if raceBuild {
		t.Skip("the helper child exits 1 instead of its own code in a race build (open, 17 §4 \"Concurrency\")")
	}
	for _, tc := range []struct {
		mode    string
		waylith bool
		status  string
		quit    bool // the game ends by itself (0, or 7 for the helper's early exit)
	}{
		{"probe-quit", false, "probe", true},
		{"probe-quit", true, "probe", true},
		{"probe-stay", false, "probe", false},
		{"probe-exception", true, "probe", false},
		{"exit", false, "exited", true},
	} {
		t.Run(fmt.Sprint(tc.mode, tc.waylith), func(t *testing.T) {
			t.Parallel()
			o := testOptions(t, tc.mode, tc.waylith)
			o.Probe = true
			o.Settle = 400 * time.Millisecond
			r, err := Run(context.Background(), o)
			if err != nil {
				t.Fatal(err)
			}
			assertResult(t, o, r, tc.status)
			if !strings.Contains(strings.Join(r.Args, " "), "quicktest "+ProbeQuit) {
				t.Fatalf("args %q", r.Args)
			}
			if tc.quit != (*r.ExitCode == 0 || *r.ExitCode == 7) {
				t.Fatalf("exit code %d, quit %v", *r.ExitCode, tc.quit)
			}
			if tc.status == "probe" && (r.LoadSeconds < 0.5 || r.TotalSeconds < r.LoadSeconds) {
				t.Fatalf("timing %+v", r)
			}
			if !tc.quit && r.TotalSeconds-r.LoadSeconds < 0.3 {
				t.Fatalf("did not wait for the probe to quit: %+v", r)
			}
		})
	}
	o := testOptions(t, "idle", false)
	o.ExtraArgs = []string{"-probequit"}
	if _, err := Run(context.Background(), o); err == nil || !strings.Contains(err.Error(), "managed option") {
		t.Fatalf("managed -probequit accepted: %v", err)
	}
}

func TestProbeLine(t *testing.T) {
	for _, tc := range []struct{ line, text, end string }{
		{"[Probe] RESULT smoke ok errors=[setup:0]\r", "RESULT smoke ok errors=[setup:0]", "result"},
		{"[Probe] RESULT", "RESULT", "result"},
		{"2026-11-05 03:36:12.000  INFO [Probe] EXCEPTION in Setup System.Exception: x", "EXCEPTION in Setup System.Exception: x", "exception"},
		{"2026-11-05 03:36:12.000  INFO [Probe] RESULTS later", "RESULTS later", ""},
		{"[Probe] t=250 a:Wait", "t=250 a:Wait", ""},
	} {
		text, ok := ProbeLine(tc.line)
		if !ok || text != tc.text || ProbeEnd(text) != tc.end {
			t.Errorf("%q: %q %v %q", tc.line, text, ok, ProbeEnd(text))
		}
	}
	for _, line := range []string{"Error: [Probe] RESULT inside", " [Probe] RESULT", "2026-11-05 03:36:12.000  INFO Mod [Probe] RESULT x"} {
		if _, ok := ProbeLine(line); ok {
			t.Errorf("%q read as a probe line", line)
		}
	}
}

// Invalid options return no result and start nothing.
func TestRunRejectsInvalidOptions(t *testing.T) {
	for name, tc := range map[string]struct {
		edit func(*Options)
		want string
	}{
		"negative timeout":  {func(o *Options) { o.Timeout = -1 }, "must not be negative"},
		"negative settle":   {func(o *Options) { o.Settle = -1 }, "must not be negative"},
		"negative quiet":    {func(o *Options) { o.MapQuiet = -1 }, "must not be negative"},
		"negative ticks":    {func(o *Options) { o.Ticks = -1 }, "must not be negative"},
		"save with probe":   {func(o *Options) { o.Save, o.Probe = "x.rws", true }, "not a test map"},
		"ticks with probe":  {func(o *Options) { o.Ticks, o.Probe = 10, true }, "not after ticks"},
		"managed logfile":   {func(o *Options) { o.ExtraArgs = []string{"/LogFile=x"} }, "managed option"},
		"managed quicktest": {func(o *Options) { o.ExtraArgs = []string{"--quicktest"} }, "managed option"},
	} {
		t.Run(name, func(t *testing.T) {
			o := testOptions(t, "idle", false)
			o.Start = func(*exec.Cmd) error { t.Fatal("started"); return nil }
			tc.edit(&o)
			r, err := Run(context.Background(), o)
			if r != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("result %+v, error %v, want %q", r, err, tc.want)
			}
		})
	}
	o := testOptions(t, "idle", false)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if r, err := Run(ctx, o); r != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled before start: %+v, %v", r, err)
	}
}

func TestRunCancel(t *testing.T) {
	t.Parallel()
	o := testOptions(t, "idle", true)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	start := o.Start
	o.Start = func(cmd *exec.Cmd) error {
		err := start(cmd)
		cancel()
		return err
	}
	r, err := Run(ctx, o)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel error %v", err)
	}
	assertResult(t, o, r, "timeout")
}

func TestRunStartFailed(t *testing.T) {
	o := testOptions(t, "idle", false)
	want := errors.New("fake start failure")
	o.Start = func(*exec.Cmd) error { return want }
	r, err := Run(context.Background(), o)
	if !errors.Is(err, want) || r == nil || r.Status != "start-failed" || r.ExitCode != nil {
		t.Fatalf("result %+v, error %v", r, err)
	}
	if _, err := os.Stat(filepath.Join(o.RunDir, "result.json")); err != nil {
		t.Fatal(err)
	}
}

func TestGameHelper(t *testing.T) {
	mode := os.Getenv("RIMARCHO_GAME_HELPER")
	if mode == "" {
		return
	}
	if mode == "offline-replacement" {
		time.Sleep(300 * time.Millisecond)
		publishHookFile(filepath.Join(os.Getenv("ARCHO_TESTRUN_DIR"), "hook-error.txt"), "InvalidOperationException: the game restarted itself\n")
		return
	}
	var log io.Writer = os.Stdout
	if os.Getenv("RIMARCHO_HELPER_WAYLITH") != "true" {
		f, err := os.OpenFile(os.Getenv("RIMARCHO_HELPER_LOG"), os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			os.Exit(99)
		}
		defer f.Close()
		log = f
	}
	if dir := os.Getenv("ARCHO_TESTRUN_DIR"); dir != "" && strings.HasPrefix(mode, "offline") {
		offlineHelper(mode, dir) // stands in for the test hook, which runs before any output
	}
	if path := os.Getenv("RIMARCHO_HELPER_DESKTOP"); path != "" {
		os.WriteFile(path, []byte(currentDesktop()), 0o644)
	}
	fmt.Fprintln(os.Stdout, "stdout captured")
	fmt.Fprintln(os.Stderr, "stderr captured")
	fmt.Fprint(log, "03:36:12  INFO Loading\r\n")
	switch mode {
	case "exit":
		os.Exit(7)
	case "pending":
		pendingHelper()
	case "menu", "menu-quit":
		time.Sleep(30 * time.Millisecond)
		path := filepath.Join(os.Getenv("RIMARCHO_HELPER_DATA"), "Config", "Knowledge.xml")
		if err := os.WriteFile(path, []byte("menu"), 0o644); err != nil {
			os.Exit(98)
		}
		time.Sleep(600 * time.Millisecond)
		fmt.Fprint(log, "03:36:13  ERROR Late error\r\n")
		if mode == "menu-quit" {
			time.Sleep(700 * time.Millisecond)
			os.Exit(0)
		}
	case "crash": // 1.7's crash: the report's path, the crash line, then a dialog nobody closes
		fmt.Fprint(log, "03:36:12  INFO Crash report written to: C:\\Crashes\\crash-1.txt\r\n")
		fmt.Fprint(log, "RimWorld by Ludeon Studios has crashed!: RimWorld by Ludeon Studios has encountered an unrecoverable error and must shut down.\r\n")
	case "offline-restart":
		fmt.Fprintf(log, "03:36:12  INFO %sRimWorld.exe -WaitForExitingPid=1\r\n", restartMarker)
		// The replacement, which the hook stops before Main, saying so.
		next := testhide.Cmd(exec.Command(os.Args[0], "-test.run=^TestGameHelper$"))
		next.Env = append(os.Environ(), "RIMARCHO_GAME_HELPER=offline-replacement")
		if next.Start() != nil {
			os.Exit(93)
		}
		os.Exit(0)
	case "map", "offline-map", "offline-nohook", "offline-asked-map":
		fmt.Fprintf(log, "03:36:12  INFO %s\r\n", mapMarker)
		time.Sleep(700 * time.Millisecond)
		fmt.Fprint(log, "03:36:13  INFO Map still loading\r\n")
	case "offline-playing": // 1.7 on a software renderer: the save loads, then the game plays quietly
		fmt.Fprint(log, "03:36:12  INFO GPU [0] 'llvmpipe (LLVM 20.1.2, 256 bits)' (Cpu, Vulkan 1.4.318, driver MESALlvmpipe) - usable\r\n")
		fmt.Fprint(log, "03:36:12  INFO Loading game from file autostart with mods:\r\n  - ludeon.rimworld\r\n")
	case "save", "ticks":
		// The game's load or new-game marker, then the first autosave after the ticks.
		if mode == "save" {
			fmt.Fprint(log, "03:36:12  INFO Loading game from file autostart with mods:\r\n  - ludeon.rimworld\r\n")
		} else {
			fmt.Fprintf(log, "03:36:12  INFO %s:\r\n  - ludeon.rimworld\r\n", mapMarker)
		}
		time.Sleep(700 * time.Millisecond)
		path := filepath.Join(os.Getenv("RIMARCHO_HELPER_DATA"), "Saves", "Autosave-1.rws")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			os.Exit(95)
		}
		if err := os.WriteFile(path, []byte("<savegame/>"), 0o644); err != nil {
			os.Exit(94)
		}
	case "probe-quit", "probe-stay", "probe-exception":
		// Unity writes the message alone; the 1.7 console writes time and level first.
		line := func(s string) {
			if os.Getenv("RIMARCHO_HELPER_WAYLITH") == "true" {
				fmt.Fprintf(log, "03:36:14  INFO %s\r\n", s)
			} else {
				fmt.Fprintf(log, "%s\r\n", s)
			}
		}
		fmt.Fprintf(log, "03:36:12  INFO %s\r\n", mapMarker)
		line("[Probe] startup scenario=Scenario")
		time.Sleep(700 * time.Millisecond)
		line("[Probe] RESULTS are not the end")
		if mode == "probe-exception" {
			line("[Probe] EXCEPTION in Setup System.Exception: boom")
		} else {
			line("[Probe] RESULT smoke ok")
		}
		if mode == "probe-quit" {
			os.Exit(0)
		}
	}
	time.Sleep(30 * time.Second)
}

// A game that quit by itself and was reaped before stop kills it is not an error, on
// Windows too, where Kill after Wait fails with EINVAL instead of ErrProcessDone. A
// probe quits right after its last line, so this order happens in real runs.
func TestStopAfterTheGameQuit(t *testing.T) {
	t.Parallel()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := testhide.Cmd(exec.Command(exe, "-test.run=^TestGameHelper$"))
	cmd.Env = append(os.Environ(), "RIMARCHO_GAME_HELPER=exit", "RIMARCHO_HELPER_WAYLITH=true")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	g := &gameRun{cmd: cmd, proc: cmdProcess{cmd}, result: &Result{}, done: make(chan error, 1)}
	g.done <- cmd.Wait()
	if err := g.stop(); err != nil {
		t.Fatal(err)
	}
	if g.result.ExitCode == nil {
		t.Fatal("no exit code")
	}
}
