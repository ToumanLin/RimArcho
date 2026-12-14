package view

import (
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// 16 §2.16 (language of the record): a task row writes its object, result and each item's reason
// from the interface strings they were kept as, so after a language switch an older task reads in
// the new language.
func TestRule16216TaskRowFollowsLanguage(t *testing.T) {
	defer SetLang("en")
	SetLang("zh")
	obj, result, why := Tf("%d mods", 14), Tf("%d done · %d failed", 3, 1), Tf("No game executable in %s", `D:\Games\RimWorld`)
	task := app.Task{ID: "1", Kind: LibResub, Lane: app.LaneSteam, State: app.TaskFailed, Obj: obj, ObjText: Source(obj), Result: result, ResultText: Source(result),
		Items: []app.TaskItem{{Ref: "ws:1", Name: "One", State: app.ItemFail, Why: why, WhyText: Source(why)}}}
	SetLang("en")
	r := BuildTasks([]app.Task{task}, time.Now()).Rows[0]
	if !strings.EqualFold(r.Obj, "14 mods") || !strings.Contains(r.Line+" "+r.Say, "3 done · 1 failed") || r.Items[0].Why != `No game executable in D:\Games\RimWorld` {
		t.Fatalf("an older task did not follow the language: obj %q, line %q, say %q, why %q", r.Obj, r.Line, r.Say, r.Items[0].Why)
	}
}

func rule16s216Pct(task *app.Task) int {
	return BuildTasks([]app.Task{*task}, time.Now()).Rows[0].Pct
}

// 16 §2.16 (subscribe-all download task): one progress per action that only moves forward
// across batches and retries; items weigh their file_size and an unknown size the mean known
// size; while running it stops at 99%; a transient failure is not finished until its retries are
// used up.
func TestRule16216SubscribeAllProgress(t *testing.T) {
	t.Parallel()
	// mean for unknown: 100 + 200 (unknown: mean of 100 and 300) + 300; one done of 600
	task := &app.Task{Kind: TaskSubscribe, Lane: app.LaneSelf, State: app.TaskRunning}
	task.SetWorkshopProgress([]app.TaskItem{{Ref: "ws:1", State: app.ItemOK, Size: 100}, {Ref: "ws:2", State: app.ItemRun}, {Ref: "ws:3", State: app.ItemWait, Size: 300}})
	if got := rule16s216Pct(task); got != 16 {
		t.Fatalf("an unknown size should weigh the mean known size: %d%%, want 16%%", got)
	}
	// a retry round reports the item waiting again: the bar does not move back
	task.SetWorkshopProgress([]app.TaskItem{{Ref: "ws:1", State: app.ItemWait, Size: 100}, {Ref: "ws:2", State: app.ItemWait}, {Ref: "ws:3", State: app.ItemWait, Size: 300}})
	if got := rule16s216Pct(task); got != 16 {
		t.Fatalf("progress moved back: %d%%", got)
	}
	// a transient failure is not finished
	retry := &app.Task{Kind: TaskSubscribe, Lane: app.LaneSelf, State: app.TaskRunning}
	retry.SetWorkshopProgress([]app.TaskItem{{Ref: "ws:1", State: app.ItemOK, Size: 100}, {Ref: "ws:2", State: app.ItemFail, FailureKind: "network", Size: 100}})
	if got := rule16s216Pct(retry); retry.Done != 1 || got != 50 {
		t.Fatalf("a transient failure counted as finished: done %d, %d%%", retry.Done, got)
	}
	// everything finished but the task still running: 99%, 100% only on success
	all := &app.Task{Kind: TaskSubscribe, Lane: app.LaneSelf, State: app.TaskRunning}
	all.SetWorkshopProgress([]app.TaskItem{{Ref: "ws:1", State: app.ItemOK, Size: 100}})
	if got := rule16s216Pct(all); got != 99 {
		t.Fatalf("running: %d%%, want 99%%", got)
	}
	all.State = app.TaskDone
	if got := rule16s216Pct(all); got != 100 {
		t.Fatalf("done: %d%%, want 100%%", got)
	}
}
