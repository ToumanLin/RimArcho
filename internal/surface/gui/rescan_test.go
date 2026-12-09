package gui

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 04 §1.6, 16 §10 (#49): the window's automatic rescan runs as background work that reads
// only what changed (`scan --background --why window focus`); a scan the player starts runs
// without those flags.
func TestAutomaticRescanFlags(t *testing.T) {
	t.Parallel()
	e, api, events := fixture(t)
	got := make(chan []string, 4)
	api.ScanChild = func(exe, home, env string, progress func(app.ScanProgress), flags ...string) (string, error) {
		got <- slices.Clone(flags)
		return "", nil
	}
	wait := func(what string) []string {
		t.Helper()
		select {
		case f := <-got:
			for deadline := time.After(10 * time.Second); ; {
				select {
				case ev := <-events:
					if strings.HasPrefix(ev, "scan ") {
						return f
					}
				case <-deadline:
					t.Fatalf("%s: no scan event", what)
				}
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: no scan started", what)
		}
		return nil
	}

	if !api.Scan() {
		t.Fatal("the player's scan did not start")
	}
	if f := wait("player's scan"); slices.Contains(f, "--background") || slices.Contains(f, "--why") {
		t.Errorf("the player's scan ran with %q", f)
	}

	if api.RescanIfChanged() {
		t.Fatal("rescan with nothing changed")
	}
	e.WriteMod(filepath.Join(e.Game, "Mods", "Outside"), testkit.Sample("tester.outside", "Outside"))
	if !api.RescanIfChanged() {
		t.Fatal("no rescan after an outside folder")
	}
	f := wait("automatic rescan")
	if !slices.Contains(f, "--background") || !slices.Contains(f, "--why") || f[slices.Index(f, "--why")+1] != "window focus" {
		t.Errorf("the automatic rescan ran with %q", f)
	}
}

// 05 §5.7, 16 §10: the window's scan leaves reading new Mods for what they can do to its
// own background task (`scan --no-security`, then `security --scan --library`): the scan
// ends, says so and frees the files lock while that read still runs; the read's row says
// how many Mods of how many are read, and when it read any the page reads the lists
// again quietly.
func TestScanEndsBeforeTheSecurityRead(t *testing.T) {
	t.Parallel()
	_, api, events := fixture(t)
	flags := make(chan []string, 1)
	api.ScanChild = func(exe, home, env string, progress func(app.ScanProgress), f ...string) (string, error) {
		progress(app.ScanProgress{Listing: true})
		progress(app.ScanProgress{Done: 2, Total: 2})
		flags <- slices.Clone(f)
		return "", nil
	}
	started, release := make(chan struct{}), make(chan struct{})
	api.SecurityChild = func(exe, home, env string, progress func(app.ScanProgress)) (string, error) {
		progress(app.ScanProgress{Security: true, Done: 0, Total: 5})
		progress(app.ScanProgress{Security: true, Done: 2, Total: 5})
		close(started)
		<-release
		progress(app.ScanProgress{Security: true, Done: 5, Total: 5})
		return "", nil
	}
	next := func(what string) string {
		t.Helper()
		for deadline := time.After(10 * time.Second); ; {
			select {
			case ev := <-events:
				if strings.HasPrefix(ev, "scan ") {
					return ev
				}
			case <-deadline:
				t.Fatalf("%s: no scan event", what)
			}
		}
	}
	if !api.Scan() {
		t.Fatal("the scan did not start")
	}
	if f := <-flags; !slices.Contains(f, "--no-security") {
		t.Errorf("the window's scan ran with %q", f)
	}
	if ev := next("the scan"); strings.Contains(ev, "quiet") {
		t.Fatalf("first event %s", ev)
	}
	select {
	case <-started:
	case <-time.After(10 * time.Second):
		t.Fatal("no security read after the scan")
	}
	if !api.filesMu.TryLock() {
		t.Error("the security read holds the files lock")
	} else {
		api.filesMu.Unlock()
	}
	row := func() *app.Task {
		for _, k := range api.tasks.List() {
			if k.Kind == "security-read" {
				return &k
			}
		}
		return nil
	}
	if r := row(); r == nil || r.Phase != "2 of 5 Mods" || r.Frac != 0.4 {
		t.Fatalf("security row while reading: %+v", r)
	}
	close(release)
	if ev := next("the read"); !strings.Contains(ev, `"quiet":true`) {
		t.Fatalf("after the read: %s", ev)
	}
	if r := row(); r == nil || r.State != app.TaskDone {
		t.Fatalf("security row after: %+v", r)
	}
}
