package view_test

import (
	"encoding/json"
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

// A folder the recycle bin refused says so in the interface's language, with its path as it
// is (pre-release run of 2026-12-23: the reason stood in English on a Chinese page).
func TestTaskRecycleRefusalInEveryLanguage(t *testing.T) {
	t.Cleanup(func() { view.SetLang("en") })
	why := `cannot move C:\Games\RimWorld\Mods\Mine to the recycle bin (shell error 0x7c)`
	task := app.Task{ID: "t1", Kind: view.LibDelete, Lane: app.LaneFiles, State: app.TaskFailed,
		Items: []app.TaskItem{{Ref: "#a1", Name: "Mine", State: app.ItemFail, Why: why}}}
	for _, lang := range []string{"en", "zh", "zh-TW", "ja", "ko", "ru"} {
		view.SetLang(lang)
		got := view.BuildTasks([]app.Task{task}, time.Now()).Rows[0].Items[0].Why
		if !strings.Contains(got, `C:\Games\RimWorld\Mods\Mine`) || !strings.Contains(got, "0x7c") || strings.Contains(got, "cannot move") != (lang == "en") {
			t.Errorf("%s: %q", lang, got)
		}
	}
}

// A task that needs Steam says in the interface's language that Steam is closed: in its item,
// its row and its detail (pre-release run of 2026-12-23: English on a Chinese page).
func TestTaskSteamClosedInEveryLanguage(t *testing.T) {
	t.Cleanup(func() { view.SetLang("en") })
	for _, why := range []string{"Steam API did not start; is Steam running and signed in?", "Steam API did not start (2 no user); is Steam running and signed in?"} {
		err := (&app.SteamUnavailable{Why: why}).Error()
		task := app.Task{ID: "t1", Kind: view.TaskVerify, Lane: app.LaneFiles, State: app.TaskFailed, Result: err,
			Items: []app.TaskItem{{Ref: "#a1", Name: "Mine", State: app.ItemFail, Why: err}}}
		for _, lang := range []string{"en", "zh", "zh-TW", "ja", "ko", "ru"} {
			view.SetLang(lang)
			row := view.BuildTasks([]app.Task{task}, time.Now()).Rows[0]
			shown, _ := json.Marshal(row)
			if strings.Contains(string(shown), "did not start") != (lang == "en") || strings.Contains(string(shown), "not available") != (lang == "en") {
				t.Errorf("%s: %s", lang, shown)
			}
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
			case r.Name == "Lockable" && i.Source == "Workshop":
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

// A task records each copy's full ID: the short ref it stored names whatever copy holds that
// prefix after later scans (a survivor's ref shrinks, or a new copy takes it on), so the
// filter goes by the full ID and still shows exactly the failed copy (main-session review).
func TestTaskFailedQueryUsesFullID(t *testing.T) {
	e := libEnv(t)
	all := libPage(t, e, "")
	var failed, other view.LibInstRow
	for _, r := range all.Rows {
		for _, i := range r.Insts {
			switch r.Name {
			case "Idle":
				failed = i
			case "Hid":
				other = i
			}
		}
	}
	if failed.ID == "" || other.Ref == "" {
		t.Fatalf("copies: %+v %+v", failed, other)
	}
	// stored short refs that now name another copy, or no copy at all (9 is not in the IDs' alphabet)
	for _, stale := range []string{other.Ref, "#" + failed.ID[:4] + "9"} {
		task := app.Task{ID: "t1", Kind: view.LibDelete, Lane: app.LaneFiles, State: app.TaskFailed, Items: []app.TaskItem{
			{Ref: stale, ID: failed.ID, Name: "Idle", State: app.ItemFail},
		}}
		a := failedAct(view.BuildTasks([]app.Task{task}, time.Now()).Rows[0])
		if a == nil || a.Query != "id:#"+failed.ID {
			t.Fatalf("stale %q: %+v", stale, a)
		}
		p := libPage(t, e, a.Query)
		if len(p.Rows) != 1 || len(p.Rows[0].Insts) != 1 || p.Rows[0].Insts[0].ID != failed.ID {
			t.Fatalf("stale %q: query %q shows %+v", stale, a.Query, p.Rows)
		}
	}
	// a record written before the full ID keeps its short ref
	old := app.Task{ID: "t2", Kind: view.LibDelete, Lane: app.LaneFiles, State: app.TaskFailed, Items: []app.TaskItem{
		{Ref: failed.Ref, Name: "Idle", State: app.ItemFail},
	}}
	if a := failedAct(view.BuildTasks([]app.Task{old}, time.Now()).Rows[0]); a == nil || a.Query != "id:"+failed.Ref {
		t.Fatalf("old record: %+v", a)
	}
}

// A resubscribe Steam never downloaded gives its reason in the player's language (main-session
// review: the zh task table showed it in English).
func TestResubscribeStallReasonTranslated(t *testing.T) {
	view.SetLang("zh")
	defer view.SetLang("en")
	for _, why := range []string{
		"Steam did not download it; check Steam (no download progress for 2 minutes)",
		"Steam did not finish the download within 6 hours; check Steam",
		"Steam did not download it (failed:2); check Steam",
	} {
		task := app.Task{ID: "t1", Kind: view.LibResub, Lane: app.LaneSteam, State: app.TaskFailed, Items: []app.TaskItem{{Ref: "#a1", Name: "A", State: app.ItemFail, Why: why}}}
		if got := view.BuildTasks([]app.Task{task}, time.Now()).Rows[0].Items[0].Why; strings.Contains(got, "did not") {
			t.Errorf("%q stays English: %q", why, got)
		}
	}
}
