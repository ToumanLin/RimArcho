//go:build windows || cgo

package gui

import (
	"context"
	"os/exec"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.16 (automatic checks): the player's queued or running GUI tasks go first; an automatic
// round that finds one runs no check.
func TestRule16216FPlayerTasksGoBeforeAutomaticChecks(t *testing.T) {
	t.Parallel()
	e := testkit.New(t) // offline
	api := NewAPI(e.App, nil)
	t.Cleanup(api.Close)
	id := api.tasks.Begin(view.TaskScan, "the player's task", nil)
	api.automaticCycle(context.Background())
	for _, task := range api.tasks.List() {
		if task.Kind == view.TaskAutomatic {
			t.Fatalf("automatic check %q ran while the player's task was running", task.Obj)
		}
	}
	api.tasks.Finish(id, app.TaskDone, "")
}

// 16 §2.16 (Steam credit prompt): a null prompt defers without answering any batch; there is no
// implicit dismiss: testdata/rule16_216f-guards.mjs, run on its own.
func TestRule16216FFrontendGuards(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", "testdata/rule16_216f-guards.mjs")).CombinedOutput(); err != nil {
		t.Fatalf("rule16_216f-guards.mjs: %v\n%s", err, out)
	}
}
