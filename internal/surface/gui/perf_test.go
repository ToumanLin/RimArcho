//go:build windows || cgo

package gui

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/logs"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// perfFile writes a comparison's data file, as another RimArcho exports it.
func perfFile(t *testing.T, name string) string {
	t.Helper()
	r := app.PerfReport{Format: app.PerfFormat, Kind: app.PerfCompare, Name: name, At: time.Date(2027, 1, len(name), 12, 0, 0, 0, time.UTC), Times: 3,
		Sides: []app.PerfSide{{Save: "Colony", Plan: "Main", Env: "main"}, {Save: "Colony", Plan: "Light", Env: "main"}}}
	for _, side := range app.PerfOrder(2, 3) {
		r.Runs = append(r.Runs, app.PerfRun{Side: side, At: r.At, Perf: &logs.PerfRecord{V: 4, Complete: true, Stages: []logs.PerfStage{{Speed: "Superfast", TPS: float64(100 * (side + 1)), FPS: 30, Target: 360}}}})
	}
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(t.TempDir(), "r"+app.PerfFileExt)
	if err := os.WriteFile(f, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return f
}

// perfDialogs picks open and save in the file dialogs.
type perfDialogs struct {
	selectionNative
	open, save string
	named      string
}

func (n *perfDialogs) openFile(string, [][2]string) (string, error) { return n.open, nil }
func (n *perfDialogs) saveFile(_, name string, _ [][2]string) (string, error) {
	n.named = name
	return n.save, nil
}

// TestRule16PerfReportsPage: 16 §2.4.1: the page opens a report file, lists it, shows it,
// puts two side by side, names, pins, deletes and brings reports back, and exports one to the
// file the player picks, with the format's ending.
func TestRule16PerfReportsPage(t *testing.T) {
	t.Parallel()
	_, api, _ := fixture(t)
	dlg := &perfDialogs{open: perfFile(t, "Mine"), save: filepath.Join(t.TempDir(), "out")}
	api.x.native = dlg
	id, err := api.PerfOpenFile()
	if err != nil || id == "" {
		t.Fatalf("open: %q, %v", id, err)
	}
	dlg.open = perfFile(t, "Yours")
	other, err := api.PerfOpenFile()
	if err != nil {
		t.Fatal(err)
	}
	names := func() (out []string) {
		l, err := api.PerfList()
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range l.Rows {
			out = append(out, r.Name)
		}
		return out
	}
	if err := api.PerfPin([]string{id}, true); err != nil {
		t.Fatal(err)
	}
	if n := names(); len(n) != 2 || n[0] != "Mine" {
		t.Fatalf("the pinned report is not first: %v", n)
	}
	p, err := api.PerfPage(id)
	if err != nil || p.Kind != app.PerfCompare || len(p.Compare.Speeds) != 1 || !p.Pinned {
		t.Fatalf("page %+v, %v", p, err)
	}
	if p, err = api.PerfPage(id + ":a+" + other + ":b"); err != nil || p.ID != "" || p.Compare == nil {
		t.Fatalf("side by side %+v, %v", p, err)
	}
	if err := api.PerfRename(id, "Renamed"); err != nil || names()[0] != "Renamed" {
		t.Fatalf("rename: %v, %v", err, names())
	}
	if err := api.PerfDelete([]string{id, other}); err != nil || len(names()) != 0 {
		t.Fatalf("delete: %v, %v", err, names())
	}
	if err := api.PerfRestore([]string{id, other}); err != nil || len(names()) != 2 {
		t.Fatalf("undo: %v, %v", err, names())
	}
	said, err := api.PerfExport(id, "html")
	if b, e := os.ReadFile(dlg.save + ".html"); err != nil || e != nil || !strings.Contains(string(b), "Renamed") || said == "" || !strings.HasPrefix(dlg.named, "RimArcho Renamed ") || !strings.HasSuffix(dlg.named, ".html") {
		t.Fatalf("export: %q as %q, %v, %v", said, dlg.named, err, e)
	}
	if text, err := api.PerfText(id); err != nil || !strings.Contains(text, "Renamed") {
		t.Fatalf("text: %q, %v", text, err)
	}
	dlg.save = ""
	if said, err := api.PerfExport(id, "data"); said != "" || err != nil {
		t.Fatalf("a cancelled dialog: %q, %v", said, err)
	}
}

// TestRule16PerfSetupPage: 16 §2.4.1: the setup offers the Game Configs with the profiler,
// every list and the saves, and starts with the current list and the newest save, also one
// that came into the folder since (Linux round 13, finding 16); settings are kept by name;
// before 1.7 it says why nothing can run.
func TestRule16PerfSetupPage(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	e.MustRun("scan")
	if s, err := api.PerfSetup(); err != nil || s.Why == "" || len(s.Envs) != 0 {
		t.Fatalf("before 1.7: %+v, %v", s, err)
	}
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5028 rev893")
	e.MustRun("scan")
	s, err := api.PerfSetup()
	if err != nil || s.Why == "" || len(s.Envs) != 1 || len(s.Saves) != 0 {
		t.Fatalf("without a save: %+v, %v", s, err)
	}
	e.WriteSave("Back.rws", testkit.SaveSpec{})
	s, err = api.PerfSetup()
	if err != nil || s.Why != "" || len(s.Saves) != 1 || s.Start.A.Save != s.Saves[0].Ref || s.Start.A.Plan == "" || s.Start.A.Env != "main" {
		t.Fatalf("after the save came back: %+v, %v", s, err)
	}
	if tm, err := api.PerfEstimate(s.Start); err != nil || tm.Text == "" || tm.Note == "" {
		t.Fatalf("estimate %+v, %v", tm, err)
	}
	if l, err := api.PerfSaveSetup("usual", s.Start); err != nil || len(l) != 1 {
		t.Fatalf("save the setup: %+v, %v", l, err)
	}
	if l, err := api.PerfDropSetup("usual"); err != nil || len(l) != 0 {
		t.Fatalf("drop it: %+v, %v", l, err)
	}
}

// TestRule19PerfRunning: 19 §10.1: a comparison runs as one task; the page hears its order,
// each finished run with its speed or why it failed, and the run under way; a stop keeps what
// is done, and its end names the kept report.
func TestRule19PerfRunning(t *testing.T) {
	t.Parallel()
	_, api, events := fixture(t)
	api.PerfChild = func(ctx context.Context, _, _ string, spec app.PerfSpec, tell func(app.PerfEvent)) error {
		tell(app.PerfEvent{State: "start", Run: 0, Of: 6, Side: 0})
		tell(app.PerfEvent{State: "done", Run: 0, Of: 6, Side: 0, TPS: 54, ID: "kept"})
		tell(app.PerfEvent{State: "failed", Run: 1, Of: 6, Side: 1, Error: "the game crashed", ID: "kept"})
		tell(app.PerfEvent{State: "start", Run: 2, Of: 6, Side: 1, ID: "kept"})
		tell(app.PerfEvent{State: "step", Run: 2, Of: 6, Side: 1, Step: app.LagRecord, ID: "kept"})
		<-ctx.Done()
		return nil
	}
	if p := api.PerfRunning(); p != nil {
		t.Fatalf("running before the start: %+v", p)
	}
	spec := app.PerfSpec{Kind: app.PerfCompare, A: app.PerfSideSpec{Save: "Colony"}, B: app.PerfSideSpec{Plan: "Light"}, Times: 3, Name: "lists"}
	if err := api.PerfStart(spec); err != nil {
		t.Fatal(err)
	}
	if err := api.PerfStart(spec); err == nil {
		t.Fatal("a second run started")
	}
	var p *view.PerfProgress
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if p = api.PerfRunning(); p != nil && len(p.Done) == 2 && p.At == 2 {
			break
		}
	}
	var order string
	for _, c := range p.Chips {
		order += c.Tag
	}
	if order != "ABBAAB" || p.Now != "B run 2" || p.Left != 3 || !strings.Contains(p.Done[0].Text, "54") || !p.Done[1].Failed || p.Done[1].Text != "the game crashed" || p.Name != "lists" {
		t.Fatalf("order %s, %+v", order, p)
	}
	if l, err := api.PerfList(); err != nil || l.Running == nil {
		t.Fatalf("the list does not show the run: %v", err)
	}
	if err := api.LagStop(); err != nil {
		t.Fatal(err)
	}
	for deadline := time.After(10 * time.Second); ; {
		select {
		case ev := <-events:
			if !strings.HasPrefix(ev, "lag ") {
				continue
			}
			if !strings.Contains(ev, `"stopped":true`) || !strings.Contains(ev, `"id":"kept"`) {
				t.Fatalf("event %s", ev)
			}
		case <-deadline:
			t.Fatal("no lag event")
		}
		break
	}
	if api.PerfRunning() != nil {
		t.Fatal("still running after the stop")
	}
	// a run that measured nothing says why
	api.PerfChild = func(context.Context, string, string, app.PerfSpec, func(app.PerfEvent)) error {
		return errors.New("no such plan")
	}
	if err := api.PerfStart(spec); err != nil {
		t.Fatal(err)
	}
	for deadline := time.After(10 * time.Second); ; {
		select {
		case ev := <-events:
			if strings.HasPrefix(ev, "lag ") {
				if !strings.Contains(ev, "no such plan") {
					t.Fatalf("event %s", ev)
				}
				return
			}
		case <-deadline:
			t.Fatal("no lag event after the failure")
		}
	}
}

// TestPerfPageSharesLoadout: a report's page and Diagnostics' rail read the open list under
// the page lock, as an automatic check's timer does (go test -race; CI 2026-12-28).
func TestPerfPageSharesLoadout(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	e.MustRun("scan")
	api.Needs()
	api.x.native = &perfDialogs{open: perfFile(t, "One")}
	id, err := api.PerfOpenFile()
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 20 {
			api.mu.Lock()
			_, err := api.a.LoadoutSnapshot()
			api.mu.Unlock()
			if err != nil {
				t.Error(err)
			}
		}
	}()
	for range 5 {
		if _, err := api.PerfPage(id); err != nil {
			t.Error(err)
		}
		api.NeedsRail()
	}
	<-done
}
