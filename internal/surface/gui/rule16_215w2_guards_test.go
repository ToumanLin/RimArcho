//go:build windows || cgo

package gui

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.15 step 2: "share public Mod facts" and "improve network stability" are Off for a
// new player; the facts switch shows On only for one who already opted in.
func TestRule16215GuideFactsOffUnlessOptedIn(t *testing.T) {
	e := testkit.New(t)
	api := newAPI(e.App)
	t.Cleanup(api.Close)
	if c := api.GuideChoices(); c.ModFacts || c.Research {
		t.Fatalf("new player: %+v", c)
	}
	e.MustRun("config", "set", "facts.share", "on")
	if c := api.GuideChoices(); !c.ModFacts || c.Research {
		t.Fatalf("opted in: %+v", c)
	}
}

// 16 §2.15 "Read the mods": the game's row says "Listing the mod folders of <game>…",
// "Reading mods of <game> · n of total", "Saving N mods read from <game>…", then,
// in the rescan after Archo Monitor is installed, "Adding Archo Monitor to <game>: n of
// total".
func TestRule16215ScanMeterLines(t *testing.T) {
	view.SetLang("en")
	var m scanMeter
	var got []string
	for _, p := range []app.ScanProgress{{Listing: true}, {Done: 3, Total: 10}, {Saving: true, Done: 10, Total: 10}, {Done: 0, Total: 11}, {Done: 4, Total: 11}} {
		_, text := m.step(p, "1.6")
		got = append(got, text)
	}
	want := []string{"Listing the mod folders of 1.6…", "Reading mods of 1.6 · 3 of 10", "Saving 10 mods read from 1.6…", "Adding Archo Monitor to 1.6: 0 of 11", "Adding Archo Monitor to 1.6: 4 of 11"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("lines %q, want %q", got, want)
		}
	}
}
