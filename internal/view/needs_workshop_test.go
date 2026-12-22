package view_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/l10ndata"

	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// Diagnostics warns once only when an empty Installed block contradicts a
// subscribed mod on disk, not for pending downloads or unrelated folders.
func TestWorkshopEmptyInstalledNeed(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("1001", testkit.Sample("tester.one", "One"))
	e.AddWorkshop("1002", testkit.Sample("tester.two", "Two"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	b, err := view.BuildBoard(e.App)
	if err != nil {
		t.Fatal(err)
	}
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	check := func(want int) {
		t.Helper()
		got := 0
		for _, it := range checkedNeeds(t, e.App, b.St, ps).Items {
			if it.Kind == "workshop.emptyInstalled" {
				got++
				if len(it.Actions) == 0 {
					t.Fatal("missing recovery")
				}
				act := it.Actions[0]
				if act.Kind != view.TaskRecovery || act.Warn == "" || act.Confirm == "" || len(act.Refs) != 1 || act.Refs[0] != e.App.WorkshopRecoverySource() {
					t.Fatalf("missing confirmed recovery: %+v", act)
				}
				for _, lang := range []string{"zh", "zh-TW", "ja", "ko", "ru"} {
					for _, key := range []string{act.Label, act.Warn} {
						if text := l10ndata.Locales[lang]().Text[key]; text == "" || text == key {
							t.Errorf("%s lacks %q", lang, key)
						}
					}
				}
				if !it.Counted || it.Status != view.StatusWarn || it.Why == "" {
					t.Errorf("unexpected warning: %+v", it)
				}
			}
		}
		if got != want {
			t.Fatalf("warnings = %d, want %d", got, want)
		}
	}
	check(0)
	write := func(ids string) {
		e.WriteFile(scan.ACFPathFor(e.Workshop), `"AppWorkshop" { "appid" "294100" "WorkshopItemsInstalled" {} "WorkshopItemDetails" { `+ids+` } }`)
	}
	e.MkdirAll(filepath.Join(e.Workshop, "3001"))
	write(`"3001" {} "3002" {}`)
	check(0)
	write(`"1001" {} "1002" {} "3001" {}`)
	check(1)
	e.WriteFile(scan.ACFPathFor(e.Workshop), `"AppWorkshop" { "appid" "294100" "WorkshopItemDetails" { "1001" {} } }`)
	check(0)
}

// Recovery shows the current Workshop ID, verified fraction and stop action.
func TestWorkshopRecoveryProgress(t *testing.T) {
	task := app.Task{Kind: view.TaskRecovery, Lane: app.LaneSelf, State: app.TaskRunning, Done: 1, Total: 4, Phase: "1002"}
	r := view.BuildTasks([]app.Task{task}, time.Now()).Rows[0]
	if r.Pct != 25 || !r.Bar || r.Line != "Verifying Workshop item 1002" || len(r.Acts) == 0 || r.Acts[0].ID != "stop" {
		t.Fatalf("%+v", r)
	}
}

// Cancellation cannot resume a partially written list: the ACF is committed once.
func TestWorkshopRecoveryStop(t *testing.T) {
	task := app.Task{Kind: view.TaskRecovery, Lane: app.LaneSelf, State: app.TaskStopped, Done: 1, Total: 4}
	r := view.BuildTasks([]app.Task{task}, time.Now()).Rows[0]
	if r.Target != view.PageNeeds {
		t.Fatal(r.Target)
	}
	for _, a := range r.Acts {
		if a.ID == "resume" {
			t.Fatal(a)
		}
	}
}
