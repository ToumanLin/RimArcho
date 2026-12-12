package view

import (
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// A task SteamCMD runs says, for its running item, what SteamCMD is doing and the share of
// the item's files written; after a minute without movement, how long and where it waits
// (GitHub #75). A subscription and an update read the same.
func TestSteamCMDStepLine(t *testing.T) {
	SetLang("en")
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	item := app.TaskItem{Ref: "ws:8100", Name: "Fixture A", State: app.ItemRun, Step: app.SteamCMDLogin, Moved: now.Add(-5 * time.Second).UnixMilli()}
	task := app.Task{Kind: TaskSubscribe, Lane: app.LaneSelf, State: app.TaskRunning, Total: 2, Phase: "Fixture A",
		Items: []app.TaskItem{item, {Ref: "ws:8101", Name: "Fixture B", State: app.ItemWait}}}
	r := BuildTasks([]app.Task{task}, now).Rows[0]
	if r.Line != "Fixture A: signing in to Steam" || r.Items[0].StateText != "signing in to Steam" || !r.Bar {
		t.Fatalf("login: %q %q", r.Line, r.Items[0].StateText)
	}
	task.Items[0].Step, task.Items[0].Got, task.Items[0].Size = app.SteamCMDDownload, 600000, 1500000
	r = BuildTasks([]app.Task{task}, now).Rows[0]
	if r.Line != "Fixture A: downloading 40%" || r.Items[0].StateText != "downloading 40%" {
		t.Fatalf("download: %q %q", r.Line, r.Items[0].StateText)
	}
	task.Items[0].Moved = now.Add(-150 * time.Second).UnixMilli()
	r = BuildTasks([]app.Task{task}, now).Rows[0]
	if r.Line != "Fixture A: downloading 40%, nothing has moved for 2 min 30 s" {
		t.Fatalf("stalled: %q", r.Line)
	}
	// an update of subscriptions runs in the files lane: the same line instead of "on <name>"
	task.Kind, task.Lane = OpSubUpdate, app.LaneFiles
	task.Items[0].Step, task.Items[0].Got, task.Items[0].Size, task.Items[0].Moved = app.SteamCMDQueued, 0, 0, now.UnixMilli()
	r = BuildTasks([]app.Task{task}, now).Rows[0]
	if r.Line != "Fixture A: waiting for another SteamCMD run" {
		t.Fatalf("update: %q", r.Line)
	}
	for step, want := range map[string]string{
		app.SteamCMDStart: "starting SteamCMD…", app.SteamCMDUpdate: "SteamCMD is updating itself", app.SteamCMDPrepare: "asking Steam for the files",
		app.SteamCMDDownload: "downloading", app.SteamCMDVerify: "checking the files already there", app.SteamCMDCommit: "moving the files into place", "": "",
	} {
		if got := steamCMDStepText(app.TaskItem{Step: step}); got != want {
			t.Errorf("%q: %q", step, got)
		}
	}
	// a finished task, or an item SteamCMD does not run, has no step line
	task.State = app.TaskDone
	if got := steamCMDLine(&task, now); got != "" {
		t.Fatalf("done task: %q", got)
	}
}
