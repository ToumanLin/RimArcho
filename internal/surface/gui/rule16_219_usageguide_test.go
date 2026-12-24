//go:build windows || cgo

package gui

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule16219UsageGuideStartsNothing: 16 §2.19: while the usage guide shows the pages,
// Diagnostics starts no check of a list never checked and Saves no read of every save, both of
// which a player's own visit starts; once it has ended, or the page loaded again, they do.
func TestRule16219UsageGuideStartsNothing(t *testing.T) {
	e, api, events := fixture(t)
	var checks atomic.Int32
	e.App.AnalyzeRunner = func(*app.App, func(string)) error { checks.Add(1); return nil }
	lists, news := savesDrain(events)
	e.WriteSave("Landing.rws", testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "tester.a"}, World: "Ennawrin", Seed: "hollow", Faction: "New Arrivals", Ticks: 90000, ModTime: e.Now().Add(-time.Hour)})
	list := func(request uint64) {
		t.Helper()
		api.SavesRead(request, "")
		select {
		case <-lists:
		case <-time.After(30 * time.Second):
			t.Fatal("no saves listing")
		}
	}
	api.GuideShown(true)
	api.Needs()
	settle(api)
	if got := checks.Load(); got != 0 {
		t.Fatalf("the guide's visit started %d checks", got)
	}
	list(1)
	api.saves.mu.Lock()
	saves, visit := api.saves.list, api.saves.visit
	api.saves.mu.Unlock()
	api.startSavesIndex(saves, "", visit) // the listing's own start may come after its event
	if savesTask(api) != nil {
		t.Fatal("the guide's visit started a read of every save")
	}
	api.GuideShown(false)
	api.Needs()
	settle(api)
	if checks.Load() == 0 {
		t.Fatal("the player's own visit started no check")
	}
	list(2)
	awaitNews(t, news, "the player's own visit reads the saves", func(ev SavesReadEvent) bool { return ev.Done })
	api.GuideShown(true)
	api.Init()
	if api.guideShown.Load() {
		t.Fatal("a page loaded again still counts as the guide")
	}
}

// TestRule16219UsageGuideOffer: 16 §2.19: the launch page offers the usage guide in one "new"
// line (S.start.usageGuideNew) to every player, new or upgraded, until its cross
// (ui.gui.new.usageguide) removes it for good. A home
// without a Game Config has the flag too: the window reads it once, before the first-run guide
// ends in it (home-reads.mjs: the page shows the line once there is a game to launch).
func TestRule16219UsageGuideOffer(t *testing.T) {
	_, api, _ := fixture(t)
	if !api.Init().UsageGuideNew {
		t.Fatal("a home with a Game Config: the usage guide is not offered")
	}
	if err := api.SetSetting(RowLookSeen, "1"); err != nil {
		t.Fatal(err)
	}
	if !api.Init().UsageGuideNew {
		t.Fatal("a player who came through the first-run guide is not offered it")
	}
	if err := api.SetSetting(UsageGuideSeen, "1"); err != nil {
		t.Fatal(err)
	}
	if api.Init().UsageGuideNew {
		t.Fatal("dismissed: still offered")
	}

	fresh := testkit.New(t)
	api2 := NewAPI(fresh.App, func(string, any) {})
	t.Cleanup(api2.Close)
	if !api2.Init().UsageGuideNew {
		t.Fatal("a new player's window would not offer it after the first-run guide")
	}
}
