package app

import "testing"

// 16 §2.16: the task record keeps up to 200 finished tasks (TaskLimit), and the newest 50
// (TaskKeepNewest) always stay (TestTasksFullRecordKeepsTheNewestComplete checks the order
// in terms of these two).
func TestRule16216FBTaskRecordLimits(t *testing.T) {
	if TaskLimit != 200 || TaskKeepNewest != 50 {
		t.Fatalf("TaskLimit %d, TaskKeepNewest %d; want 200 and 50", TaskLimit, TaskKeepNewest)
	}
}

// 16 §2.16: r retries only the retryable failures (not a permanent one) in a new task with
// only those items; on a stopped task it takes the items left.
func TestRule16216FBRetryTakesOnlyRetryableFailures(t *testing.T) {
	t.Parallel()
	ts := OpenTasks("")
	block := make(chan struct{})
	ts.Do = func(kind, ref string) error { <-block; return nil }
	ts.mu.Lock()
	ts.list = []*Task{{ID: "old", Kind: "delete", Lane: LaneFiles, State: TaskPartial, Total: 5, Items: []TaskItem{
		{Ref: "ok", State: ItemOK}, {Ref: "soft", State: ItemFail}, {Ref: "hard", State: ItemFail, Permanent: true},
		{Ref: "left", State: ItemSkip}, {Ref: "left2", State: ItemSkip},
	}}}
	ts.mu.Unlock()
	defer close(block)
	refs := func(task *Task) (out []string) {
		for _, it := range task.Items {
			out = append(out, it.Ref)
		}
		return out
	}
	retry, err := ts.Again("old", ItemFail, "", "1 mod")
	if err != nil || len(retry.Items) != 1 || retry.Items[0].Ref != "soft" {
		t.Fatalf("retry took %v (%v), want only the retryable failure", refs(retry), err)
	}
	rest, err := ts.Again("old", ItemSkip, "", "2 mods")
	if err != nil || len(rest.Items) != 2 || rest.Items[0].Ref != "left" || rest.Items[1].Ref != "left2" {
		t.Fatalf("continue took %v (%v), want the two left", refs(rest), err)
	}
}

// 16 §2.16: closing the window marks queued and running tasks Stopped (window closed) and
// marks none of their steps failed: what was left is skipped, finished steps stay as they
// were; a detached pack build keeps its Detached mark.
func TestRule16216FBCloseMarksNoStepFailed(t *testing.T) {
	t.Parallel()
	ts := OpenTasks("")
	ts.mu.Lock()
	ts.list = []*Task{
		{ID: "run", Kind: "delete", Lane: LaneFiles, State: TaskRunning, Total: 3,
			Items: []TaskItem{{Ref: "a", State: ItemOK}, {Ref: "b", State: ItemRun}, {Ref: "c", State: ItemWait}}},
		{ID: "queued", Kind: "delete", Lane: LaneFiles, State: TaskQueued, Total: 1,
			Items: []TaskItem{{Ref: "d", State: ItemWait}}},
		{ID: "pack", Kind: "pack", Lane: LaneSelf, State: TaskRunning, Detached: true, Step: 3},
	}
	ts.mu.Unlock()
	ts.Close()
	want := map[string][]string{"run": {ItemOK, ItemSkip, ItemSkip}, "queued": {ItemSkip}, "pack": nil}
	for _, task := range ts.List() {
		if task.State != TaskStopped || !task.Closed {
			t.Fatalf("%s: state %s closed %v, want stopped by closing", task.ID, task.State, task.Closed)
		}
		if task.ID == "pack" && !task.Detached {
			t.Fatal("the pack build lost its Detached mark")
		}
		w := want[task.ID]
		if len(task.Items) != len(w) {
			t.Fatalf("%s: items %+v", task.ID, task.Items)
		}
		for i, it := range task.Items {
			if it.State != w[i] {
				t.Errorf("%s item %s: %s, want %s", task.ID, it.Ref, it.State, w[i])
			}
		}
	}
}
