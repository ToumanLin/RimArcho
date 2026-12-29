package gui

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 04 §1.6, 16 §10 (#49): the window's automatic rescan runs as background work that reads
// only what changed (`scan --background --why window focus`); a scan the player starts runs
// without those flags.
func TestAutomaticRescanFlags(t *testing.T) {
	t.Parallel()
	e, api, events := fixture(t)
	got := make(chan []string, 4)
	api.ScanChild = func(_ context.Context, exe, home, env string, progress func(app.ScanProgress), flags ...string) (string, error) {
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
	api.ScanChild = func(_ context.Context, exe, home, env string, progress func(app.ScanProgress), f ...string) (string, error) {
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

// 16 §2.16: a running rescan has Stop in Background tasks. Stopped, its row says so, it is no
// failure, and coming back to the window does not start it again; R does.
func TestRescanStops(t *testing.T) {
	t.Parallel()
	e, api, events := fixture(t)
	started := make(chan struct{}, 4)
	api.ScanChild = func(ctx context.Context, exe, home, env string, progress func(app.ScanProgress), f ...string) (string, error) {
		started <- struct{}{}
		<-ctx.Done()
		return "", ctx.Err()
	}
	e.WriteMod(filepath.Join(e.Game, "Mods", "Outside"), testkit.Sample("tester.outside", "Outside"))
	if !api.RescanIfChanged() {
		t.Fatal("no rescan")
	}
	<-started
	row := func() view.TaskRow {
		for _, r := range api.Tasks().Rows {
			if r.Kind == view.TaskScan {
				return r
			}
		}
		t.Fatal("no scan row")
		return view.TaskRow{}
	}
	r := row()
	if len(r.Acts) == 0 || r.Acts[0].ID != "stop" || r.Acts[0].Label != "Stop" {
		t.Fatalf("no Stop on a running rescan: %+v", r.Acts)
	}
	if text, err := api.TaskAct("stop", []string{r.ID}, ""); err != nil || text != "Stopping the rescan…" {
		t.Fatalf("%q %v", text, err)
	}
	for deadline := time.After(10 * time.Second); ; {
		select {
		case ev := <-events:
			if !strings.HasPrefix(ev, "scan ") {
				continue
			}
			if !strings.Contains(ev, "Rescan stopped") || strings.Contains(ev, "error") {
				t.Fatal(ev)
			}
		case <-deadline:
			t.Fatal("no scan event")
		}
		break
	}
	if s := row().State; s != app.TaskStopped {
		t.Fatalf("state %q", s)
	}
	if api.RescanIfChanged() {
		t.Fatal("the focus started the stopped rescan again")
	}
	if !api.Scan() {
		t.Fatal("R does not rescan")
	}
	<-started
	if _, err := api.TaskAct("stop", []string{row().ID}, ""); err != nil {
		t.Fatal(err)
	}
}

// 04 §1.6: a rescan after RimArcho's own work on Mod folders (archo in a terminal, a
// subscription Steam carries out) does not call it a change outside RimArcho.
func TestRescanAfterOwnChange(t *testing.T) {
	t.Parallel()
	e, _, _ := fixture(t)
	if e.App.ChangedModFolders() {
		t.Fatal("nothing was done")
	}
	e.App.Ops.Add(oplog.Row{Op: oplog.Launch, Result: oplog.OK})
	if e.App.ChangedModFolders() {
		t.Fatal("a launch changes no Mod folder")
	}
	e.App.Ops.Add(oplog.Row{Op: oplog.Unsubscribe, Subject: "x", Result: oplog.OK})
	if !e.App.ChangedModFolders() {
		t.Fatal("an unsubscription is RimArcho's own change")
	}
}

// A child that failed to start still has a failed task and a retry.
func TestSecurityReadFailedBeforeProgress(t *testing.T) {
	_, api, _ := fixture(t)
	api.SecurityChild = func(string, string, string, func(app.ScanProgress)) (string, error) {
		return "", errors.New("helper unavailable")
	}
	api.readSecurity()
	for deadline := time.Now().Add(5 * time.Second); ; {
		api.mu.Lock()
		busy := api.busy["security"]
		api.mu.Unlock()
		if !busy {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("still busy")
		}
		time.Sleep(time.Millisecond)
	}
	for _, row := range api.Tasks().Rows {
		if row.Kind == view.TaskSecurityRead && row.State == app.TaskFailed && len(row.Acts) > 0 && row.Acts[0].ID == "retry" {
			return
		}
	}
	t.Fatalf("missing failed security task with retry: %+v", api.Tasks().Rows)
}

// A successful scan can have a failed Monitor install.
func TestScanMonitorWarning(t *testing.T) {
	_, api, events := fixture(t)
	api.ScanChild = func(context.Context, string, string, string, func(app.ScanProgress), ...string) (string, error) {
		return "scan:2  env:main\nmonitor: error: bundle locked\n", nil
	}
	if !api.Scan() {
		t.Fatal("scan did not start")
	}
	for deadline := time.After(5 * time.Second); ; {
		select {
		case ev := <-events:
			if !strings.HasPrefix(ev, "scan ") {
				continue
			}
			row := endedTask(t, api, view.TaskScan)
			if !strings.Contains(ev, `"ok":true`) || !strings.Contains(ev, "bundle locked") || row.State != app.TaskPartial || !strings.Contains(row.Line, "bundle locked") {
				t.Fatalf("%s / %s: %s", ev, row.State, row.Line)
			}
			return
		case <-deadline:
			t.Fatal("no scan event")
		}
	}
}
