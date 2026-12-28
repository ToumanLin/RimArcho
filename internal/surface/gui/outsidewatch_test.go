//go:build windows || cgo

package gui

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule04WindowWatchesOutsideChanges: while the window is open its watcher stats a
// handful of timestamps (04 §1.6, 16 §2.16.1 A16). A look that finds nothing moved sends no
// event, starts no task and no scan. A change is taken at the first look after it stopped
// moving: a Mod folder runs the focus path's automatic rescan (`--why window watch`), one at
// a time; a new save tells the saves page; ModsConfig.xml and Player.log are held while a
// game runs and taken after it exits, an outside list change making the page read the list
// again. Watching says how long ago it last looked (hovering the status bar's Pearl).
func TestRule04WindowWatchesOutsideChanges(t *testing.T) {
	t.Parallel()
	e, api, events := fixture(t)
	scans := make(chan []string, 4)
	api.ScanChild = func(_ context.Context, exe, home, env string, progress func(app.ScanProgress), flags ...string) (string, error) {
		scans <- slices.Clone(flags)
		return "", nil
	}
	api.SecurityChild = func(exe, home, env string, progress func(app.ScanProgress)) (string, error) { return "", nil }
	var running bool
	e.App.GameProbe = func(root string) *app.GameRun {
		if running && strings.EqualFold(filepath.Clean(root), filepath.Clean(e.Game)) {
			return &app.GameRun{PID: 4242, Started: time.Now()}
		}
		return nil
	}
	if api.Board() == nil { // the list read once: ModsConfig.xml is seen
		t.Fatal("no board")
	}
	// drain: the events sent meanwhile, but for the task rows' (a scan's rows end after it;
	// quiet counts the rows themselves)
	drain := func() []string {
		var out []string
		for {
			select {
			case ev := <-events:
				if !strings.HasPrefix(ev, "tasks ") {
					out = append(out, ev)
				}
			case <-time.After(150 * time.Millisecond):
				return out
			}
		}
	}
	drain()
	var w outsideWatch
	quiet := func(what string) {
		t.Helper()
		tasks := len(api.tasks.List())
		for range 3 {
			api.look(&w)
		}
		if evs := drain(); len(evs) > 0 {
			t.Fatalf("%s: looks sent %q", what, evs)
		}
		select {
		case f := <-scans:
			t.Fatalf("%s: a scan ran (%q)", what, f)
		default:
		}
		if n := len(api.tasks.List()); n != tasks {
			t.Fatalf("%s: %d tasks, was %d", what, n, tasks)
		}
	}
	quiet("nothing moved")

	// a Mod folder appears: nothing while it moves, the rescan at the next quiet look
	e.WriteMod(filepath.Join(e.Game, "Mods", "Outside"), testkit.Sample("tester.outside", "Outside"))
	api.look(&w)
	select {
	case f := <-scans:
		t.Fatalf("scanned while the folder still moved (%q)", f)
	default:
	}
	api.look(&w)
	select {
	case f := <-scans:
		if i := slices.Index(f, "--why"); i < 0 || f[i+1] != "window watch" || !slices.Contains(f, "--background") {
			t.Fatalf("the watcher's rescan ran with %q", f)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no rescan after an outside Mod folder")
	}
	for deadline := time.After(10 * time.Second); ; {
		api.mu.Lock()
		busy := api.busy["scan"]
		api.mu.Unlock()
		if !busy {
			break
		}
		select {
		case <-deadline:
			t.Fatal("the scan did not end")
		case <-time.After(20 * time.Millisecond):
		}
	}
	drain()

	// a save: the saves page reads again
	saves := filepath.Join(e.UserData, "Saves")
	if err := os.MkdirAll(saves, 0o755); err != nil {
		t.Fatal(err)
	}
	api.look(&w)
	if err := os.WriteFile(filepath.Join(saves, "Colony.rws"), []byte("<savegame/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	api.look(&w)
	api.look(&w)
	if evs := drain(); !slices.ContainsFunc(evs, func(ev string) bool { return strings.HasPrefix(ev, `outside {"saves":true}`) }) {
		t.Fatalf("a new save sent %q", evs)
	}
	quiet("after the save")
	// the game saves over it as RimWorld's SafeSaver does: a .new file, the old one set aside,
	// the new one renamed into place, the old one deleted (the folder's time moves)
	p := filepath.Join(saves, "Colony.rws")
	for _, step := range []func() error{
		func() error { return os.WriteFile(p+".new", []byte("<savegame>later</savegame>"), 0o644) },
		func() error { return os.Rename(p, p+".old") },
		func() error { return os.Rename(p+".new", p) },
		func() error { return os.Remove(p + ".old") },
	} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	api.look(&w)
	api.look(&w)
	if evs := drain(); !slices.ContainsFunc(evs, func(ev string) bool { return strings.HasPrefix(ev, `outside {"saves":true}`) }) {
		t.Fatalf("a save over an old one sent %q", evs)
	}
	quiet("after saving over it")
	if s := api.Watching(); s < 0 || s > 5 {
		t.Fatalf("Watching = %d after looks", s)
	}

	// the game runs and rewrites ModsConfig.xml: held until it exits, then the list reads again
	running = true
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "brrainz.harmony", "tester.a", "tester.b")
	for range 4 {
		api.look(&w)
	}
	if evs := drain(); len(evs) > 0 {
		t.Fatalf("while the game runs: %q", evs)
	}
	running = false
	for range watchHidden + 2 {
		api.look(&w)
	}
	if evs := drain(); !slices.ContainsFunc(evs, func(ev string) bool {
		return strings.HasPrefix(ev, "outside ") && strings.Contains(ev, `"config":true`)
	}) {
		t.Fatalf("after the game exited: %q", evs)
	}
	api.mu.Lock()
	dropped := api.board == nil
	api.mu.Unlock()
	if !dropped {
		t.Fatal("the board stayed after an outside list change")
	}
	if api.Board() == nil {
		t.Fatal("no board after the change")
	}
	quiet("after the list read again")
}
