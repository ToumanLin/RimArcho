package app_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/gametest"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	testhide "github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// fakeHook answers the test hook's requests in every test folder under home, as a patched
// game would: a state machine of the main menu, a map and its ticks (gametest.Ask's files).
type fakeHook struct {
	mu     sync.Mutex
	cmds   []string
	inGame bool
	ticks  int
	stop   chan struct{}
}

func startFakeHook(t *testing.T, home string) *fakeHook {
	h := &fakeHook{stop: make(chan struct{})}
	go func() {
		for {
			select {
			case <-h.stop:
				return
			case <-time.After(20 * time.Millisecond):
			}
			reqs, _ := filepath.Glob(filepath.Join(home, "tests", "*", "*", "request.txt"))
			more, _ := filepath.Glob(filepath.Join(home, "tests", "*", "*", "*", "request.txt"))
			for _, req := range append(reqs, more...) {
				h.answer(req)
			}
		}
	}()
	t.Cleanup(func() { close(h.stop) })
	return h
}

func (h *fakeHook) commands() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.cmds)
}

func (h *fakeHook) answer(req string) {
	b, err := os.ReadFile(req)
	if err != nil {
		return
	}
	os.Remove(req)
	h.mu.Lock()
	defer h.mu.Unlock()
	resp := map[string]any{"steam_initialized": false, "program_state": "Entry"}
	var cmd, arg string
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		k, v, _ := strings.Cut(l, "=")
		switch k {
		case "id":
			resp["id"] = v
		case "cmd":
			cmd = v
		case "arg":
			arg = v
		case "shot":
			os.WriteFile(v, []byte("png"), 0o644)
			resp["shot"] = v
		case "check":
			resp["check"] = map[string]any{"issues": []any{}, "total": 0}
		}
	}
	if cmd != "" {
		h.cmds = append(h.cmds, strings.TrimSuffix(cmd+"="+arg, "="))
		var result any = map[string]any{"queued": true}
		switch cmd {
		case "state":
			st := map[string]any{"program_state": "Entry", "long_event": false, "game": h.inGame}
			if h.inGame {
				st["program_state"], st["ticks"], st["map"] = "Playing", h.ticks, map[string]any{"size": "250x250"}
			}
			result = st
		case "mods", "defs":
			result = map[string]any{"mods": []any{map[string]any{"order": 0, "package_id": "ludeon.rimworld"}}}
		case "menu":
			h.inGame = false
		case "quickmap", "load":
			h.inGame, h.ticks = true, 0
		case "speed":
			if arg == "4" {
				h.ticks += 100000
			}
		}
		resp["result"] = result
	}
	out, _ := json.Marshal(resp)
	path := filepath.Join(filepath.Dir(req), "response.json")
	os.WriteFile(path+".tmp", out, 0o644)
	os.Rename(path+".tmp", path)
}

// residentEnv is an offline 1.7 environment whose fake game logs a load error and stays at
// the menu; starts counts the games started.
func residentEnv(t *testing.T) (*testkit.Env, *fakeHook, *int) {
	e := offlineEnv(t, true)
	starts := new(int)
	var mu sync.Mutex
	game := fakeTestGame(t, "menu", "12:00:00 ERROR Could not resolve cross-reference: No Verse.ThingDef named ArchoSyntheticMissing found to give to Verse.ThingDefCountClass (Archo synthetic load error)\n")
	start := func(cmd *exec.Cmd) error {
		mu.Lock()
		*starts++
		mu.Unlock()
		for _, kv := range cmd.Environ() {
			if dir, ok := strings.CutPrefix(kv, "ARCHO_TESTRUN_DIR="); ok {
				os.WriteFile(filepath.Join(dir, "hook-ready.json"), []byte(`{"status":"patched"}`), 0o644)
				os.WriteFile(filepath.Join(dir, "steam-skipped.json"), []byte(`{}`), 0o644)
			}
		}
		return game(cmd)
	}
	e.App.TestGameStart = start
	e.App.TestGameStartHidden = func(cmd *exec.Cmd) (gametest.Process, string, error) {
		if err := start(cmd); err != nil {
			return nil, "", err
		}
		return gametest.CmdProcess(cmd), "ArchoTestRun-test", nil
	}
	return e, startFakeHook(t, e.App.Home), starts
}

// serveResident runs the supervisor in this process until it returns; ready waits for its game.
func serveResident(t *testing.T, e *testkit.Env, o app.ResidentOptions) (ready func() *app.ResidentSession, done chan error) {
	done = make(chan error, 1)
	go func() { done <- e.App.ResidentServe(context.Background(), o) }()
	ready = func() *app.ResidentSession {
		t.Helper()
		for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
			ss, err := e.App.ResidentSessions()
			if err == nil && len(ss) == 1 && ss[0].State != "starting" {
				if ss[0].State != "ready" {
					t.Fatalf("session %+v", ss[0])
				}
				return ss[0]
			}
		}
		t.Fatal("the session did not get ready")
		return nil
	}
	return ready, done
}

// 20 §2 "Resident sessions": runs on a resident session reuse its game: no game is started
// for them, a map run asks the running game for a new map and the ticks, its report is a test
// run's report whose log starts with the session's Mod loading (so load errors are reported),
// and the game is left paused.
func TestRule20ResidentRunReusesTheGame(t *testing.T) {
	t.Parallel()
	e, hook, starts := residentEnv(t)
	ready, done := serveResident(t, e, app.ResidentOptions{Idle: time.Minute})
	s := ready()
	before := *starts
	for i, o := range []app.TestRunOptions{{Map: true, Resident: true}, {Map: true, Ticks: 500, Resident: true}, {Resident: true}} {
		r, err := e.App.TestRun(context.Background(), o)
		if err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
		want := map[int]string{0: "map", 1: "map", 2: "menu"}[i]
		if r.Status != want || r.Resident == nil || r.Resident.GamePID != s.GamePID {
			t.Fatalf("run %d: status %s, resident %+v", i, r.Status, r.Resident)
		}
		if b, _ := os.ReadFile(r.LogPath); !strings.Contains(string(b), "Archo synthetic load error") {
			t.Fatalf("run %d's log lacks the session's load error:\n%s", i, b)
		}
		if i == 1 && r.TicksReached != 500 {
			t.Fatalf("ticks reached %d", r.TicksReached)
		}
	}
	if *starts != before {
		t.Fatalf("%d games started for the runs", *starts-before)
	}
	cmds := hook.commands()
	if !slices.Contains(cmds, "quickmap") || !slices.Contains(cmds, "speed=4") || !slices.Contains(cmds, "speed=0") || !slices.Contains(cmds, "menu") {
		t.Fatalf("hook commands %v", cmds)
	}
	if _, err := e.App.ResidentStop(""); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if store.ProcessAlive(s.GamePID) {
		t.Fatalf("game %d still runs after the session stopped", s.GamePID)
	}
	if ss, _ := e.App.ResidentSessions(); len(ss) != 1 || ss[0].State != "ended" || ss[0].EndReason != "stopped" {
		t.Fatalf("sessions after stop: %+v", ss[0])
	}
}

// 20 §2 "Resident sessions": a resident game never tests a stale list: a run of a plan whose
// Mod list or order differs from the session's, or one of whose Mod folders changed since the
// session started, is refused, naming what differs.
func TestRule20ResidentRefusesAStaleList(t *testing.T) {
	t.Parallel()
	e, _, _ := residentEnv(t)
	ready, done := serveResident(t, e, app.ResidentOptions{Idle: time.Minute})
	ready()
	defer func() { e.App.ResidentStop(""); <-done }()
	about := filepath.Join(e.Workshop, "1001", "About", "About.xml")
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(about, later, later); err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.TestRun(context.Background(), app.TestRunOptions{Resident: true}); err == nil || !strings.Contains(err.Error(), "the files of tester.a changed") {
		t.Fatalf("a changed Mod folder: %v", err)
	}
	e.MustRun("disable", "pkg:tester.b")
	if _, err := e.App.TestRun(context.Background(), app.TestRunOptions{Resident: true}); err == nil || !strings.Contains(err.Error(), "the Mod list differs") {
		t.Fatalf("a changed list: %v", err)
	}
}

// 20 §2 "Resident sessions": queries only read: state, mods and defs send the hook's read-only
// commands and nothing else; errors reads the session log, grouped by Mod.
func TestRule20ResidentQueriesOnlyRead(t *testing.T) {
	t.Parallel()
	e, hook, _ := residentEnv(t)
	ready, done := serveResident(t, e, app.ResidentOptions{Idle: time.Minute})
	ready()
	defer func() { e.App.ResidentStop(""); <-done }()
	for _, what := range []string{"state", "mods", "defs"} {
		ans, err := e.App.ResidentQuery(context.Background(), "", what)
		if err != nil || len(ans.Game) == 0 {
			t.Fatalf("%s: %v %+v", what, err, ans)
		}
	}
	ans, err := e.App.ResidentQuery(context.Background(), "", "errors")
	if err != nil || ans.Errors == nil || ans.Errors.Total < 1 {
		t.Fatalf("errors: %v %+v", err, ans)
	}
	if got := hook.commands(); !slices.Equal(got, []string{"state", "mods", "defs"}) {
		t.Fatalf("hook commands of the queries: %v", got)
	}
	if _, err := e.App.ResidentQuery(context.Background(), "", "menu"); err == nil {
		t.Fatal("an action was taken as a query")
	}
}

// 20 §2 "Resident sessions": a session ends by itself when nobody used it for its idle time,
// and when the process that owns it (an archo mcp) has exited; its game goes with it.
func TestRule20ResidentEndsWhenIdleOrOrphaned(t *testing.T) {
	t.Parallel()
	e, _, _ := residentEnv(t)
	_, done := serveResident(t, e, app.ResidentOptions{Idle: 2 * time.Second})
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if ss, _ := e.App.ResidentSessions(); ss[0].EndReason != "idle for 2s" || ss[0].GamePID == 0 || store.ProcessAlive(ss[0].GamePID) {
		t.Fatalf("idle: %+v", ss[0])
	}
	owner := testhide.Cmd(exec.Command(os.Args[0], "-test.run=^$"))
	if err := owner.Run(); err != nil {
		t.Fatal(err)
	}
	_, done = serveResident(t, e, app.ResidentOptions{Idle: time.Minute, Owner: owner.Process.Pid})
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if ss, _ := e.App.ResidentSessions(); !strings.Contains(ss[0].EndReason, "owned it exited") {
		t.Fatalf("owner gone: %+v", ss[0])
	}
}
