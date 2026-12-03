package view_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

func failedAct(r view.TaskRow) *view.TaskAct {
	for i := range r.Acts {
		if r.Acts[i].ID == "failed" {
			return &r.Acts[i]
		}
	}
	return nil
}

// "see the N failed in the mod library" (16 §2.16, GitHub #44): a finished Files or Steam task
// with failures offers it, counting only the failures no retry took over; running tasks,
// tasks without failures and tasks whose items are not library copies do not.
func TestTaskFailedActApplies(t *testing.T) {
	items := func() []app.TaskItem {
		return []app.TaskItem{
			{Ref: "#a1", Name: "A", State: app.ItemOK},
			{Ref: "#b2", Name: "B", State: app.ItemFail, Why: "steam refused"},
			{Ref: "#c3", Name: "C", State: app.ItemFail, Why: "removed", Permanent: true},
			{Ref: "#d4", Name: "D", State: app.ItemFail, Again: "t9"},
		}
	}
	row := func(task app.Task) view.TaskRow { return view.BuildTasks([]app.Task{task}, time.Now()).Rows[0] }
	resub := app.Task{ID: "t1", Kind: view.LibResub, Lane: app.LaneSteam, State: app.TaskPartial, Items: items()}
	a := failedAct(row(resub))
	if a == nil || a.Key != "O" || !strings.Contains(a.Label, "2") || a.Query != "id:#b2 id:#c3" {
		t.Fatalf("resubscribe partial: %+v", a)
	}
	del := app.Task{ID: "t2", Kind: view.LibDelete, Lane: app.LaneFiles, State: app.TaskFailed, Items: items()[1:2]}
	if a := failedAct(row(del)); a == nil || a.Query != "id:#b2" {
		t.Fatalf("recycle failed: %+v", a)
	}
	for name, task := range map[string]app.Task{
		"running":      {ID: "t3", Kind: view.LibResub, Lane: app.LaneSteam, State: app.TaskRunning, Items: items()},
		"all done":     {ID: "t4", Kind: view.LibDelete, Lane: app.LaneFiles, State: app.TaskDone, Items: items()[:1]},
		"handed over":  {ID: "t5", Kind: view.LibDelete, Lane: app.LaneFiles, State: app.TaskFailed, Items: items()[3:]},
		"subscription": {ID: "t6", Kind: view.TaskSubscribe, Lane: app.LaneSteam, State: app.TaskPartial, Items: items()},
		"self":         {ID: "t7", Kind: view.TaskScan, Lane: app.LaneSelf, State: app.TaskFailed},
	} {
		if a := failedAct(row(task)); a != nil {
			t.Errorf("%s offers %+v", name, a)
		}
	}
}

// The query opens the Mod library on exactly the failed copies: another copy of the same Mod
// and the copies that went well are not shown.
func TestTaskFailedQueryFiltersLibrary(t *testing.T) {
	e := libEnv(t)
	all := libPage(t, e, "")
	var lockWS, lockLocal, idle string
	for _, r := range all.Rows {
		for _, i := range r.Insts {
			switch {
			case r.Name == "Lockable" && i.Source == "workshop":
				lockWS = i.Ref
			case r.Name == "Lockable":
				lockLocal = i.Ref
			case r.Name == "Idle":
				idle = i.Ref
			}
		}
	}
	if lockWS == "" || lockLocal == "" || idle == "" {
		t.Fatalf("copies: %q %q %q in %+v", lockWS, lockLocal, idle, all.Rows)
	}
	task := app.Task{ID: "t1", Kind: view.LibResub, Lane: app.LaneSteam, State: app.TaskPartial, Items: []app.TaskItem{
		{Ref: lockWS, Name: "Lockable", State: app.ItemFail},
		{Ref: lockLocal, Name: "Lockable", State: app.ItemOK},
		{Ref: idle, Name: "Idle", State: app.ItemFail},
	}}
	a := failedAct(view.BuildTasks([]app.Task{task}, time.Now()).Rows[0])
	if a == nil {
		t.Fatal("no failed action")
	}
	p := libPage(t, e, a.Query)
	var got []string
	for _, r := range p.Rows {
		for _, i := range r.Insts {
			got = append(got, i.Ref)
		}
	}
	slices.Sort(got)
	want := []string{lockWS, idle}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("query %q shows %v, want %v", a.Query, got, want)
	}
}
