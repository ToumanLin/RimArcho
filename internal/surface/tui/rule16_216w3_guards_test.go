package tui

import (
	"strings"
	"testing"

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
