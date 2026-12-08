package view_test

import (
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.16 (language of the record): text that is no interface string (Steam's or the system's
// own words, a path) stays as written, and a record from before, with no interface strings,
// keeps its text.
func TestRule16216RecordRawTextStaysAsWritten(t *testing.T) {
	t.Parallel()
	steam := `Steam: k_EResultAccessDenied (C:\Steam\steamapps\workshop\content\294100\1001)`
	if got := view.Render([]app.TaskText{{Raw: steam}}, "other"); got != steam {
		t.Fatalf("raw text rendered as %q", got)
	}
	if got := view.Render(nil, "14 Mods, from before"); got != "14 Mods, from before" {
		t.Fatalf("an old record rendered as %q", got)
	}
}

// 16 §2.16 (automatic checks): when the pending count changes and is not zero, one quiet
// notification is sent; the same count again, or zero, sends none.
func TestRule16216PendingNoticeOncePerCount(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"mods", "tools", "session"} {
		st := func(n int) app.AutomaticStatus { return app.AutomaticStatus{Kind: kind, Pending: n} }
		if view.AutomaticNotice(nil, st(0), st(2)) == "" {
			t.Errorf("%s: 0 -> 2 sent no notice", kind)
		}
		if got := view.AutomaticNotice(nil, st(2), st(2)); got != "" {
			t.Errorf("%s: the same count notified again: %q", kind, got)
		}
		if got := view.AutomaticNotice(nil, st(2), st(0)); got != "" {
			t.Errorf("%s: zero notified: %q", kind, got)
		}
	}
	if view.AutomaticNotice(nil, app.AutomaticStatus{Kind: "mods", Pending: 2}, app.AutomaticStatus{Kind: "mods", Pending: 3}) == "" {
		t.Error("mods: 2 -> 3 sent no notice")
	}
}

// 16 §2.16 (What RimArcho did): an empty log says "RimArcho has not changed any of your files
// yet"; can-it-run checks are rows, the newest 20.
func TestRule16216OperationsEmptyAndChecks(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	if p, err := view.Operations(e.App); err != nil || p.Empty != "RimArcho has not changed any of your files yet" {
		t.Fatalf("empty log: %+v %v", p, err)
	}
	for range 25 {
		e.App.Ops.Begin(oplog.Row{Op: oplog.Check, Subject: "default"}).End(oplog.OK, "")
	}
	p, err := view.Operations(e.App)
	if err != nil || p.Count != 20 {
		t.Fatalf("%d check rows, want the newest 20 (%v)", p.Count, err)
	}
}

// 16 §2.16 (network fallback): a finished task whose requests reached a host only on a later
// route ends its summary with "reached <host> through mirror <mirror>", one per host and route.
func TestRule16216NetFallbackInSummary(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	ms := now.Add(-time.Minute).UnixMilli()
	p := view.BuildTasks([]app.Task{{ID: "t1", Kind: view.TaskData, Lane: app.LaneSelf, State: app.TaskDone, Queued: ms, Start: ms, End: ms + 1000,
		Net: []string{"github.com mirror gh-proxy.com", "api.steampowered.com proxy http://127.0.0.1:7890"}}}, now)
	say := p.Rows[0].Say
	for _, want := range []string{"reached github.com through mirror gh-proxy.com", "reached api.steampowered.com through proxy http://127.0.0.1:7890"} {
		if !strings.Contains(say, want) {
			t.Errorf("summary %q lacks %q", say, want)
		}
	}
}

// 16 §2.16 (layout, Tasks): search covers the task's name, object, result and item names; the
// groups are Running, Queued, Today, Yesterday, Earlier; the newest come first, and queued
// tasks follow the execution order.
func TestRule16216SearchAndGroups(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.Local)
	at := func(d time.Duration) int64 { return now.Add(-d).UnixMilli() }
	list := []app.Task{
		{ID: "old", Kind: view.LibDelete, Lane: app.LaneFiles, State: app.TaskDone, Obj: "2 mods", Queued: at(72 * time.Hour), Start: at(72 * time.Hour), End: at(72 * time.Hour)},
		{ID: "today1", Kind: view.LibDelete, Lane: app.LaneFiles, State: app.TaskDone, Obj: "3 mods", Queued: at(3 * time.Hour), Start: at(3 * time.Hour), End: at(3 * time.Hour)},
		{ID: "q2", Kind: view.LibDelete, Lane: app.LaneFiles, State: app.TaskQueued, Obj: "5 mods", Queued: at(time.Minute)},
		{ID: "yest", Kind: view.LibDelete, Lane: app.LaneFiles, State: app.TaskFailed, Obj: "1 mod", Queued: at(24 * time.Hour), Start: at(24 * time.Hour), End: at(24 * time.Hour),
			Items: []app.TaskItem{{Ref: "a1", Name: "RocketMan", State: app.ItemFail, Why: "not trashable"}}},
		{ID: "run", Kind: view.LibDelete, Lane: app.LaneFiles, State: app.TaskRunning, Obj: "14 mods", Queued: at(30 * time.Minute), Start: at(time.Minute), Total: 14},
		{ID: "today2", Kind: view.LibDelete, Lane: app.LaneFiles, State: app.TaskDone, Obj: "4 mods", Queued: at(time.Hour), Start: at(time.Hour), End: at(time.Hour)},
		{ID: "q1", Kind: view.LibDelete, Lane: app.LaneFiles, State: app.TaskQueued, Obj: "6 mods", Queued: at(2 * time.Minute)},
	}
	p := view.BuildTasks(list, now)
	var order, groups []string
	for _, r := range p.Rows {
		order = append(order, r.ID)
		if len(groups) == 0 || groups[len(groups)-1] != r.Group {
			groups = append(groups, r.Group)
		}
	}
	if got := strings.Join(order, " "); got != "run q1 q2 today2 today1 yest old" {
		t.Errorf("order %s", got)
	}
	if got := strings.Join(groups, " "); got != "run queue today yesterday earlier" {
		t.Errorf("groups %s", got)
	}
	for _, r := range p.Rows {
		if r.ID != "yest" {
			continue
		}
		for _, want := range []string{strings.ToLower(r.Title), "1 mod", "rocketman", strings.ToLower(r.Line)} {
			if !strings.Contains(r.Search, want) {
				t.Errorf("search %q lacks %q", r.Search, want)
			}
		}
	}
}

// 16 §2.16 (actions, o): o opens the page concerned: the Mod library for library actions, updates
// for subscriptions, can it run for an analysis, the pack (its page once built), texture
// optimisation for textures; ctrl+o (the folder) is offered for a Files task on one copy.
func TestRule16216GotoOpensThePageConcerned(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	ms := now.Add(-time.Minute).UnixMilli()
	cases := []struct {
		task app.Task
		want string
	}{
		{app.Task{Kind: view.LibDelete, Lane: app.LaneFiles}, view.PageLibrary},
		{app.Task{Kind: view.TaskSubscribe, Lane: app.LaneSelf}, view.PageChanges},
		{app.Task{Kind: view.TaskAnalyze, Lane: app.LaneSelf}, view.PageNeeds},
		{app.Task{Kind: view.TaskPack, Lane: app.LaneSelf, Target: "Main colony"}, "pack:Main colony"},
		{app.Task{Kind: view.TaskPack, Lane: app.LaneSelf, State: app.TaskFailed}, view.PagePacks},
		{app.Task{Kind: view.TaskTextures, Lane: app.LaneSelf}, view.PageTextures},
	}
	for _, c := range cases {
		c.task.ID, c.task.Queued, c.task.Start, c.task.End = "t", ms, ms, ms
		if c.task.State == "" {
			c.task.State = app.TaskDone
		}
		r := view.BuildTasks([]app.Task{c.task}, now).Rows[0]
		if r.Target != c.want {
			t.Errorf("%s: o opens %q, want %q", c.task.Kind, r.Target, c.want)
		}
		hasGoto := false
		for _, a := range r.Acts {
			hasGoto = hasGoto || a.ID == "goto" && a.Key == "o"
		}
		if !hasGoto {
			t.Errorf("%s: no o action", c.task.Kind)
		}
	}
	one := app.Task{ID: "t", Kind: view.LibDelete, Lane: app.LaneFiles, State: app.TaskDone, Queued: ms, Start: ms, End: ms,
		Items: []app.TaskItem{{Ref: "a1", Name: "A", State: app.ItemOK}}}
	folder := false
	for _, a := range view.BuildTasks([]app.Task{one}, now).Rows[0].Acts {
		folder = folder || a.ID == "folder" && a.Key == "ctrl+o"
	}
	if !folder {
		t.Error("a Files task on one copy offers no ctrl+o folder action")
	}
}
