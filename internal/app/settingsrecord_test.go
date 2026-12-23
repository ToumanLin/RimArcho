package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/dotnet"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// recWindow is a settings window of the fake recording game.
type recWindow struct {
	Pkg, Class, Title, Code string
	Empty, Throws, Crashes  bool
	Hangs                   bool
}

const recSession = `{"timestamp":"%[1]s","level":"INFO","message":"","details":"","count":1,"context":{"session":"%[2]s","version":"0.19.0","game":"1.6.4633 rev1261"},"source":"archo-monitor","schema":1,"kind":"session"}`

// recLine is one Archo Monitor record.
func recLine(at time.Time, kind string, context any) string {
	b, _ := json.Marshal(map[string]any{"timestamp": at.Format("2006-01-02 15:04:05.000"), "level": "INFO", "message": "", "count": 1,
		"context": context, "source": "archo-monitor", "schema": 1, "kind": kind})
	return string(b)
}

// recWindowLine is a settings-window record as Monitor writes it.
func recWindowLine(at time.Time, w recWindow, folder, label string) string {
	controls := []any{map[string]any{"kind": "checkbox", "label": label, "value": "True", "r": []int{0, 0, 200, 24}}}
	if w.Empty {
		controls = []any{}
	}
	return recLine(at, "settings-window", map[string]any{"window": map[string]any{"packageId": w.Pkg, "folder": folder, "class": w.Class,
		"file": "Mod_" + folder + "_" + w.Class + ".xml", "title": w.Title, "full": true, "fileHash": "sha256:00", "code": w.Code, "size": []int{864, 600}, "controls": controls}})
}

// recordGame starts this test binary as a game whose Archo Monitor opens windows, and counts
// the starts.
func recordGame(t *testing.T, starts *int, windows ...recWindow) func(*exec.Cmd) error {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(windows)
	return func(cmd *exec.Cmd) error {
		*starts++
		data := ""
		asked := false
		for _, arg := range cmd.Args {
			if v, ok := strings.CutPrefix(arg, "-savedatafolder="); ok {
				data = v
			}
			asked = asked || arg == "-archosettings"
		}
		if !asked {
			return errors.New("the game was not asked to record")
		}
		cmd.Env = append(os.Environ(), "ARCHO_RECORD_DATA="+data, "ARCHO_RECORD_WINDOWS="+string(b), fmt.Sprintf("ARCHO_RECORD_START=%d", *starts))
		cmd.Path, cmd.Args = exe, []string{exe, "-test.run=^TestRecordGameHelper$"}
		return cmd.Start()
	}
}

func TestRecordGameHelper(t *testing.T) {
	t.Parallel()
	data := os.Getenv("ARCHO_RECORD_DATA")
	if data == "" {
		return
	}
	var windows, todo []recWindow
	_ = json.Unmarshal([]byte(os.Getenv("ARCHO_RECORD_WINDOWS")), &windows)
	skip, _ := os.ReadFile(filepath.Join(data, "ArchoMonitor-skip.txt"))
	var files []any
	for _, w := range windows {
		files = append(files, map[string]any{"packageId": w.Pkg, "folder": "1", "class": w.Class, "file": "x.xml", "title": w.Title, "stored": true})
		if !strings.Contains(string(skip), w.Pkg+"\t"+w.Class+"\n") {
			todo = append(todo, w)
		}
	}
	f, err := os.Create(filepath.Join(data, "ArchoMonitor.log"))
	if err != nil {
		os.Exit(97)
	}
	say := func(l string) { fmt.Fprintln(f, l) }
	now := time.Now()
	say(fmt.Sprintf(recSession, now.Format("2006-01-02 15:04:05.000"), "run"+os.Getenv("ARCHO_RECORD_START")))
	say(recLine(now, "settings", map[string]any{"settings": files}))
	step := func(s string, n int, w recWindow, text string) {
		say(recLine(time.Now(), "record-step", map[string]any{"recordStep": map[string]any{"step": s, "n": n, "of": len(todo), "packageId": w.Pkg, "class": w.Class, "title": w.Title, "text": text}}))
	}
	step("begin", 0, recWindow{}, "")
	for i, w := range todo {
		step("window", i+1, w, "")
		if w.Crashes {
			os.Exit(3)
		}
		if w.Hangs {
			time.Sleep(time.Minute)
		}
		if w.Throws {
			step("skip", i+1, w, "NullReferenceException: boom")
			continue
		}
		say(recWindowLine(time.Now(), w, "1", "from the recording"))
	}
	step("done", len(todo), recWindow{}, "")
	f.Close()
	os.Exit(0)
}

func windowsOf(t *testing.T, e *testkit.Env) (map[string]app.ModSettingsFile, *app.ModSettingsList) {
	t.Helper()
	l, err := e.App.ModSettings()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]app.ModSettingsFile{}
	for _, m := range l.Mods {
		for _, f := range m.Files {
			out[f.Class] = f
		}
	}
	return out, l
}

// TestRule16RecordSettings: one recording opens the settings windows the list has no current
// record of, in a game with its own data (16 §2.9). A window that ends the game is left out
// and the game starts again after it; one whose Mod throws is left out too. What was
// recorded reads as the player's own record, under the folder of the player's game and with
// the hash of the player's file; the player's data is not written. A record the player's own
// game made later wins, and one that drew nothing never replaces one that shows controls.
func TestRule16RecordSettings(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	e.App.MonitorBundle = monitorBundle(t, e, "0.19.0")
	scanNow(t, e)
	e.MustRun("monitor", "install")
	cfg := filepath.Join(e.UserData, "Config", "Mod_1001_AMod.xml")
	e.WriteFile(cfg, `<SettingsBlock><ModSettings Class="A.S"><on>True</on></ModSettings></SettingsBlock>`)
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(cfg, old, old); err != nil {
		t.Fatal(err)
	}
	starts := 0
	a, crash, throws := recWindow{Pkg: "tester.a", Class: "AMod", Title: "A settings"}, recWindow{Pkg: "tester.a", Class: "ACrash", Title: "Crash", Crashes: true}, recWindow{Pkg: "tester.a", Class: "AThrow", Title: "Throws", Throws: true}
	last := recWindow{Pkg: "tester.a", Class: "ALast", Title: "Last"}
	e.App.TestGameStart = recordGame(t, &starts, a, crash, throws, last)
	var steps []app.RecordStep
	res, err := e.App.RecordSettings(context.Background(), app.RecordOptions{Step: func(s app.RecordStep) { steps = append(steps, s) }})
	if err != nil {
		t.Fatal(err)
	}
	if starts != 2 || res.Starts != 2 || res.Windows != 2 || res.Left != 0 || len(res.Skipped) != 2 {
		t.Fatalf("starts %d, result %+v", starts, res)
	}
	if s := res.SkippedWindow("Tester.A", "ACrash"); s == nil || s.Why != app.SkipCrashed || s.Name != "A" {
		t.Fatalf("the window that ended the game: %+v", s)
	}
	if s := res.SkippedWindow("tester.a", "AThrow"); s == nil || s.Why != app.SkipError || !strings.Contains(s.Text, "boom") {
		t.Fatalf("the window that threw: %+v", s)
	}
	if n := len(steps); steps[0].Phase != app.RecordStart || steps[n-1] != (app.RecordStep{Phase: app.RecordWindow, N: 4, Of: 4, Name: "A"}) {
		t.Fatalf("steps: %+v", steps)
	}
	files, l := windowsOf(t, e)
	w := files["AMod"].Window
	if w == nil || w.Folder != "1001" || w.File != "Mod_1001_AMod.xml" || len(w.Controls) != 1 {
		t.Fatalf("recorded window: %+v", w)
	}
	if f := files["AMod"]; f.WindowOutdated() || f.WindowOld {
		t.Fatalf("a fresh record reads as out of date: %+v", w)
	}
	if missing, oldN := l.Unrecorded(); missing != 0 || oldN != 0 || l.Recorded == nil {
		t.Fatalf("still to record: %d %d %+v", missing, oldN, l.Recorded)
	}
	if _, err := os.Stat(filepath.Join(e.UserData, "ArchoMonitor.log")); !os.IsNotExist(err) {
		t.Fatalf("the player's data was written: %v", err)
	}

	// Nothing is left to record, so no game starts; all again starts one.
	if _, err := e.App.RecordSettings(context.Background(), app.RecordOptions{}); !errors.Is(err, app.ErrNothingToRecord) || starts != 2 {
		t.Fatalf("nothing to record: %v, %d starts", err, starts)
	}

	// The player opens the window later than the recording; a recording that draws nothing
	// leaves that record.
	at := time.Now().Add(time.Minute)
	mine := a
	e.WriteFile(filepath.Join(e.UserData, "ArchoMonitor.log"), fmt.Sprintf(recSession, at.Format("2006-01-02 15:04:05.000"), "mine")+"\n"+recWindowLine(at, mine, "1001", "from my game")+"\n")
	a.Empty = true
	late := last
	late.Empty = true
	e.App.TestGameStart = recordGame(t, &starts, a, late)
	if res, err = e.App.RecordSettings(context.Background(), app.RecordOptions{All: true}); err != nil || res.Windows != 0 || len(res.Skipped) != 2 || res.Skipped[0].Why != app.SkipNothing {
		t.Fatalf("all again, nothing drawn: %+v %v", res, err)
	}
	files, _ = windowsOf(t, e)
	if w := files["AMod"].Window; w == nil || w.Controls[0].Label != "from my game" {
		t.Fatalf("the player's newer record: %+v", w)
	}
	if w := files["ALast"].Window; w == nil || len(w.Controls) != 1 {
		t.Fatalf("an empty record replaced one with controls: %+v", w)
	}
}

// TestRule16RecordStopKeeps: a recording stopped halfway ends the game and keeps the windows
// recorded until then; the window that was open is not held against its Mod (16 §2.9).
func TestRule16RecordStopKeeps(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	e.App.MonitorBundle = monitorBundle(t, e, "0.19.0")
	scanNow(t, e)
	e.MustRun("monitor", "install")
	starts := 0
	e.App.TestGameStart = recordGame(t, &starts, recWindow{Pkg: "tester.a", Class: "AMod", Title: "A settings"}, recWindow{Pkg: "tester.a", Class: "ASlow", Title: "Slow", Hangs: true})
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	res, _ := e.App.RecordSettings(ctx, app.RecordOptions{Step: func(s app.RecordStep) {
		if s.Phase == app.RecordWindow && s.N == 2 {
			stop()
		}
	}})
	if res == nil || !res.Stopped || res.Windows != 1 || res.Left != 1 || len(res.Skipped) != 0 {
		t.Fatalf("stopped: %+v", res)
	}
	files, l := windowsOf(t, e)
	if w := files["AMod"].Window; w == nil || len(w.Controls) != 1 {
		t.Fatalf("the window recorded before the stop: %+v", w)
	}
	if l.Recorded == nil || !l.Recorded.Stopped {
		t.Fatalf("the stopped recording is not kept: %+v", l.Recorded)
	}
}

// TestRule16RecordEstimateSameSize: a recording's time comes from a run of a list about as
// long as this one, never from a much shorter one (16 §2.9).
func TestRule16RecordEstimateSameSize(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		was, now int
		alike    bool
	}{{16, 1156, false}, {1156, 16, false}, {700, 1156, true}, {3, 11, true}, {0, 0, true}} {
		if got := app.AlikeLists(c.was, c.now); got != c.alike {
			t.Errorf("%d and %d Mods alike: %v", c.was, c.now, got)
		}
	}
}

// TestRule16WindowOld: a settings window recorded by another build of the Mod's code is only
// marked, and counted among the windows a recording opens; a record without a stamp and one
// whose build is still there count as current (16 §2.9).
func TestRule16WindowOld(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	dll := func(name string) string {
		b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "dotnet", "bin", "api", name, "BaseLib.dll"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	e.WriteFile(filepath.Join(e.Workshop, "1001", "Assemblies", "A.dll"), dll("base"))
	scanNow(t, e)
	at := time.Now().Add(-time.Hour)
	w := recWindow{Pkg: "tester.a", Class: "AMod", Title: "A settings"}
	record := func(session, code string) {
		t.Helper()
		at = at.Add(time.Minute)
		w.Code = code
		e.WriteFile(filepath.Join(e.UserData, "ArchoMonitor.log"), fmt.Sprintf(recSession, at.Format("2006-01-02 15:04:05.000"), session)+"\n"+recWindowLine(at, w, "1001", "On")+"\n")
	}
	check := func(what string, want bool) {
		t.Helper()
		files, l := windowsOf(t, e)
		_, old := l.Unrecorded()
		if f := files["AMod"]; f.Window == nil || f.WindowOld != want || (old == 1) != want {
			t.Fatalf("%s: old %v, counted %d, want %v", what, f.WindowOld, old, want)
		}
	}
	record("s1", "")
	check("no stamp", false)
	record("s2", mvidOf(t, filepath.Join(e.Workshop, "1001", "Assemblies", "A.dll")))
	check("the build that is installed", false)
	e.WriteFile(filepath.Join(e.Workshop, "1001", "Textures", "new.png"), "x")
	check("a changed texture", false)
	e.WriteFile(filepath.Join(e.Workshop, "1001", "Assemblies", "A.dll"), dll("base-nohello"))
	check("another build", true)
	record("s3", mvidOf(t, filepath.Join(e.Workshop, "1001", "Assemblies", "A.dll")))
	check("opened again", false)
}

// TestRule16RecordWindowGone: a window the installed build of its Mod no longer has (the Mod
// dropped it, or another game version's build is loaded) keeps its record, but a finished
// recording that found no such window takes it off the count; another build counts it again.
func TestRule16RecordWindowGone(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	e.App.MonitorBundle = monitorBundle(t, e, "0.19.0")
	dll := filepath.Join(e.Workshop, "1001", "Assemblies", "A.dll")
	build := func(name string) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "dotnet", "bin", "api", name, "BaseLib.dll"))
		if err != nil {
			t.Fatal(err)
		}
		e.WriteFile(dll, string(b))
	}
	build("base")
	scanNow(t, e)
	e.MustRun("monitor", "install")
	starts, code := 0, mvidOf(t, dll)
	a := recWindow{Pkg: "tester.a", Class: "AMod", Title: "A settings", Code: code}
	b := recWindow{Pkg: "tester.a", Class: "BMod", Title: "B settings", Code: code}
	record := func(ws ...recWindow) *app.RecordResult {
		t.Helper()
		e.App.TestGameStart = recordGame(t, &starts, ws...)
		res, err := e.App.RecordSettings(context.Background(), app.RecordOptions{})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	counted := func(what string, want int) {
		t.Helper()
		files, l := windowsOf(t, e)
		if missing, old := l.Unrecorded(); missing != 0 || old != want || files["BMod"].Window == nil {
			t.Fatalf("%s: %d missing, %d old, want %d old; %+v", what, missing, old, want, l.Recorded)
		}
	}
	record(a, b)
	counted("both recorded", 0)

	build("base-nohello")
	counted("another build", 2)
	a.Code = mvidOf(t, dll)
	if res := record(a); len(res.Gone) != 1 || res.Gone[0].Class != "BMod" {
		t.Fatalf("the build without the second window: %+v", res)
	}
	counted("recorded without it", 0)
	if _, err := e.App.RecordSettings(context.Background(), app.RecordOptions{}); !errors.Is(err, app.ErrNothingToRecord) {
		t.Fatalf("nothing to record: %v", err)
	}
	build("base")
	counted("the first build again", 1) // AMod: BMod's record is this build's
}

// TestRule16RecordNeedsMonitor: a recording is refused, before any game starts, without an
// Archo Monitor in the list that can make it, and says what is missing.
func TestRule16RecordNeedsMonitor(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	e.App.MonitorBundle = app.MonitorNone
	scanNow(t, e)
	starts := 0
	e.App.TestGameStart = recordGame(t, &starts)
	check := func(want string) {
		t.Helper()
		if _, err := e.App.RecordSettings(context.Background(), app.RecordOptions{}); err == nil || !strings.Contains(err.Error(), want) || starts != 0 {
			t.Fatalf("%v (%d starts), want %q", err, starts, want)
		}
	}
	check("not installed")
	e.App.MonitorBundle = monitorBundle(t, e, "0.18.0")
	e.MustRun("monitor", "install")
	check("0.18.0 is too old")
	if _, err := e.App.DropMonitor(); err != nil {
		t.Fatal(err)
	}
	check("not enabled")
}

func mvidOf(t *testing.T, path string) string {
	t.Helper()
	id, err := dotnet.MVID(path)
	if err != nil {
		t.Fatal(err)
	}
	return id
}
