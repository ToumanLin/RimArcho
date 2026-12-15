package tui

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §9.1: a running task recorded without a step (a rescan, a slow command line) reads its
// title and object alone, "rescan  main", not "rescan  main: " with nothing after the colon
// (666ea83e).
func TestRule169TasksPanelRunningWithoutStep(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	m := direct(t, e, 120, 30)
	m.taskList().Begin(view.TaskScan, "main", nil)
	m.showTasks()
	text := rule169w2Panel(t, m)
	var row string
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "main") {
			row = strings.TrimRight(line, " ")
		}
	}
	if !strings.Contains(row, T("Rescan")+"  main") || strings.Contains(row, "main:") {
		t.Fatalf("the running rescan's row is %q in:\n%s", row, text)
	}
}
