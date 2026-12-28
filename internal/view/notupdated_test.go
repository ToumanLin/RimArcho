package view_test

import (
	"slices"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.9 "Filters": notupdated:half-year|year|two-years finds the Mods whose author last
// updated them at least that long ago, the same in Mod library and in the list editor. The
// date is the author's (the Workshop's timeupdated, or the newer one a subscription check
// found), never when the player's folder was written: a local copy of a Workshop Mod has its
// item's date, and a local Mod without one is never old, for updated:older either.
func TestRule1629NotUpdated(t *testing.T) {
	e := testkit.New(t)
	day := int64(24 * 3600)
	now := e.Now().Unix()
	for id, days := range map[string]int64{"5101": 10, "5102": 200, "5103": 400, "5104": 900} {
		e.AddWorkshop(id, testkit.Sample("tester.m"+id, "M"+id))
		e.SetTimeUpdated(id, now-days*day)
	}
	src := e.AddWorkshop("5105", testkit.Sample("tester.copied", "Copied"))
	e.SetTimeUpdated("5105", now-800*day)
	e.CopyTree(src, e.Game+"/Mods/Copied")
	e.WriteMod(e.Game+"/Mods/Mine", testkit.Sample("tester.mine", "Mine"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")

	library := func(filter string) []string {
		var out []string
		for _, r := range libPage(t, e, "", filter).Rows {
			out = append(out, r.Name)
		}
		slices.Sort(out)
		return out
	}
	editor := func(filter string) []string {
		b, err := view.BuildBoard(e.App)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, i := range view.FilterBoard(b, filter, nil, view.MatchFacts{Now: e.Now()}, true, "1.6").Rows[view.Inactive] {
			if n := b.Cols[view.Inactive][i].Name; !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
		slices.Sort(out)
		return out
	}
	for filter, want := range map[string][]string{
		"notupdated:half-year": {"Copied", "M5102", "M5103", "M5104"},
		"notupdated:year":      {"Copied", "M5103", "M5104"},
		"notupdated:two-years": {"Copied", "M5104"},
	} {
		if got := library(filter); !slices.Equal(got, want) {
			t.Errorf("library %s: %v, want %v", filter, got, want)
		}
		if got := editor(filter); !slices.Equal(got, want) {
			t.Errorf("editor %s: %v, want %v", filter, got, want)
		}
	}
	e.Advance(3 * 365 * 24 * time.Hour) // the folder of Mine is years old now, its author's date still unknown
	for _, filter := range []string{"notupdated:half-year", "updated:older"} {
		if got := library(filter); slices.Contains(got, "Mine") || !slices.Contains(got, "M5101") {
			t.Errorf("%s: %v", filter, got)
		}
	}
	if got := app.NotUpdatedValues(time.Time{}, e.Now()); got != nil {
		t.Errorf("unknown date: %v", got)
	}
}
