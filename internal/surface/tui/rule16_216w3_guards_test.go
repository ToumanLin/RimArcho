package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.16 (TUI): work the TUI queues goes into the shared tasks.json with the GUI's kinds and
// queues; the status first says it is queued, then gives the result.
func TestRule16216TUIQueuedThenResult(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(false)
	m := direct(t, e, 120, 30)
	release := make(chan struct{})
	c := m.queueSelf(view.TaskSourceDecompile, "main", []string{"source", "decompile", "--active"}, func(*app.App, string) (string, error) {
		<-release
		return "12 assemblies decompiled", nil
	})
	if !strings.Contains(m.status, "queue") {
		t.Fatalf("status while queued: %q", m.status)
	}
	close(release)
	drain(m, c)
	if !strings.Contains(m.status, "12 assemblies decompiled") {
		t.Fatalf("status after the task: %q", m.status)
	}
	list := tasksOnRecord(t, e)
	if len(list) != 1 || list[0].Kind != view.TaskSourceDecompile || list[0].Lane != app.LaneSelf || list[0].State != app.TaskDone {
		t.Fatalf("record: %+v", list)
	}
}

// 16 §2.16 (TUI): a rescan, and a command line still running after a second, are tasks of
// the shared record as the window's own are: running in the TUI's Background tasks, then
// ended in tasks.json, where the window reads them. The screen says how they ended, once
// (Linux VM round 2026-12-10, bug 5).
func TestRule16216TUIScanAndSlowCommandAreTasks(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(false)
	release := make(chan struct{})
	m := New(Options{App: e.App, Scan: func(string) (string, error) { <-release; return "scan 7", nil }}).(*model)
	m.Init()
	m.update(tea.WindowSizeMsg{Width: 120, Height: 30})
	_, c := m.update(runes("R"))
	running := m.taskList().List()
	if len(running) != 1 || running[0].Kind != view.TaskScan || running[0].State != app.TaskRunning {
		t.Fatalf("while the scan runs: %+v", running)
	}
	m.showTasks()
	if text := strings.Join(m.panelText(), "\n"); !strings.Contains(text, view.TaskTitle(view.TaskScan)) {
		t.Fatalf("Background tasks while the scan runs:\n%s", text)
	}
	m.panel = nil
	close(release)
	drain(m, c)
	if !strings.Contains(m.status, T("scan complete")) {
		t.Fatalf("status after the scan: %q", m.status)
	}
	list := tasksOnRecord(t, e)
	if len(list) != 1 || list[0].Kind != view.TaskScan || list[0].State != app.TaskDone {
		t.Fatalf("record after the scan: %+v", list)
	}
	if len(m.tasks.ended) != 0 {
		t.Fatal("the scan's end was also queued for the status line")
	}

	// a command line: a quick one leaves no record, a slow one gets a row while it runs
	m.tasks.slowAfter = time.Hour
	key(m, runes(":"))
	typeIn(m, "status")
	key(m, tea.KeyMsg{Type: tea.KeyEnter})
	if n := len(tasksOnRecord(t, e)); n != 1 {
		t.Fatalf("a quick command made a task: %d on record", n)
	}
	hold := make(chan struct{})
	m.tasks.slowAfter = time.Millisecond
	m.tasks.execute = func(ctx context.Context, a *app.App, argv []string) (string, int) {
		<-hold
		return "done", 0
	}
	key(m, runes(":"))
	typeIn(m, "status")
	_, c = m.update(tea.KeyMsg{Type: tea.KeyEnter})
	msgs := make(chan tea.Msg, 1)
	go func() { msgs <- c() }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		l := m.taskList().List()
		if len(l) == 2 && l[0].Kind == "command" && l[0].State == app.TaskRunning {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no running command task: %+v", l)
		}
		time.Sleep(5 * time.Millisecond)
	}
	close(hold)
	msg := <-msgs
	if b, ok := msg.(tea.BatchMsg); ok { // the command's own result, beside the screen's ticks
		for _, x := range b {
			if x != nil {
				drain(m, x)
			}
		}
	} else {
		m.update(msg)
	}
	list = tasksOnRecord(t, e)
	if len(list) != 2 || list[0].Kind != "command" || list[0].Obj != "status" || list[0].State != app.TaskDone {
		t.Fatalf("record after a slow command: %+v", list)
	}

	// an automatic check is a task too, as in the window; a failed one carries no red mark
	m.tasks.automatic(m.taskList(), e.App, "tools", func() error { return errors.New("offline") })
	list = tasksOnRecord(t, e)
	if len(list) != 3 || list[0].Kind != view.TaskAutomatic || list[0].Target != "tools" || list[0].State != app.TaskFailed || !list[0].Seen {
		t.Fatalf("record after an automatic check: %+v", list)
	}
	if len(m.tasks.ended) != 0 {
		t.Fatal("a recorded end was also queued for the status line")
	}
}
