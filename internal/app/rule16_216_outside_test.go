package app_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// TestRule16216TaskRecordChangedOutside: 16 §2.16: a task another program (the TUI, a CLI
// command) records reaches the window while its Background tasks page stays open: Outside says
// the record changed and takes the row in, once; the window's own writes are no news (VM
// 2026-12-10 recheck-r1: the TUI's row showed only after the page was opened again). The
// window checks every two seconds (API.watchTaskRecord).
func TestRule16216TaskRecordChangedOutside(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tasks.json")
	window, tui := app.OpenTasks(path), app.OpenTasks(path)
	defer window.Close()
	defer tui.Close()
	window.List()
	if window.Outside() {
		t.Fatal("nothing changed, yet Outside says so")
	}
	own := window.Begin("test", "window-own", nil)
	window.Finish(own, app.TaskDone, "")
	if window.Outside() {
		t.Error("the window's own write counted as another program's")
	}
	id := tui.Begin("rescan", "tui-rescan", nil)
	tui.Finish(id, app.TaskDone, "")
	if !window.Outside() {
		t.Fatal("the TUI's ended task did not count as a change")
	}
	if window.Outside() {
		t.Error("the same change counted twice")
	}
	var objs []string
	for _, task := range window.List() {
		objs = append(objs, task.Obj)
	}
	if !slices.Contains(objs, "tui-rescan") {
		t.Errorf("the TUI's task is not in the window's record: %v", objs)
	}
	src := mustRead(t, filepath.Join("..", "surface", "gui", "api.go"))
	if !strings.Contains(src, "go s.watchTaskRecord()") || !strings.Contains(src, "ts.Outside()") {
		t.Error("the window does not watch the task record")
	}
}
