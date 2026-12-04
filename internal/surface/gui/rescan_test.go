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
