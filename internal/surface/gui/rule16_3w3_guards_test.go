//go:build windows || cgo

package gui

import (
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §3.1 rules 5, 8, 10; §3.5 (the panel's layers and keys); §3.7 (the search box's
// Enter / Esc); §3.8 (tag order chips, the tags popup's case); §3.10 (choice menus,
// unanswered switches, setting descriptions): testdata/rule16_3w3-guards.mjs.
func TestRule163W3FrontendGuards(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", "testdata/rule16_3w3-guards.mjs")).CombinedOutput(); err != nil {
		t.Fatalf("rule16_3w3-guards.mjs: %v\n%s", err, out)
	}
}

// TestRule16IntegrityImmediate shows a batch repair in Background tasks even
// when the synthetic copies fail lookup immediately (16 §3.5).
func TestRule16IntegrityImmediate(t *testing.T) {
	_, s, events := fixture(t)
	if _, err := s.RunCLI("workshop verify #absent #missing --repair"); err != nil {
		t.Fatal(err)
	}
	rows := s.Tasks().Rows
	if len(rows) != 1 || rows[0].Kind != view.TaskVerify {
		t.Fatalf("tasks: %+v", rows)
	}
	result := waitCommand(t, s)
	r := s.Tasks().Rows[0]
	ev := strings.Join(ruleAPIEvents(events, 50*time.Millisecond), "\n")
	if !strings.Contains(ev, `"id":"`+r.ID+`"`) || !strings.Contains(ev, `"ok":false`) || !strings.Contains(ev, "#absent") {
		t.Fatalf("missing verification failure notification: %s", ev)
	}
	if result.Code == 0 || !strings.Contains(r.Line, "#absent") || strings.Contains(r.Line, "#missing") ||
		r.Detail != strings.TrimSpace(result.Output) || !strings.Contains(r.Detail, "#missing") {
		t.Fatalf("failure: %+v", r)
	}
}

// rule163CommandTasks counts the command panel's rows in Background tasks.
func rule163CommandTasks(s *API) (n int, id string) {
	for _, tk := range s.tasks.List() {
		if tk.Kind == "command" {
			n, id = n+1, tk.ID
		}
	}
	return n, id
}

// 16 §3.5: a panel command that ends within a second leaves no Background tasks row; one
// still running after a second gets a row that stops it.
func TestRule163SlowCommandGetsTaskRow(t *testing.T) {
	t.Parallel()
	_, s, _ := fixture(t)
	s.setEmit(nil)
	if _, err := s.RunCLI("version"); err != nil {
		t.Fatal(err)
	}
	waitCommand(t, s)
	if n, _ := rule163CommandTasks(s); n != 0 {
		t.Fatalf("a quick command left %d task rows", n)
	}
	release := make(chan struct{})
	s.ScanRunner = func(string) (string, error) { <-release; return "done\n", nil }
	if _, err := s.RunCLI("scan"); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	id := ""
	for time.Since(start) < 5*time.Second {
		if _, id = rule163CommandTasks(s); id != "" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if id == "" {
		close(release)
		t.Fatal("a command running past a second got no task row")
	}
	if d := time.Since(start); d < 900*time.Millisecond {
		close(release)
		t.Fatalf("the row came after %v, before a second", d)
	}
	close(release)
	waitCommand(t, s)
}
