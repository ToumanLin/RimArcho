//go:build windows || cgo

package gui

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule16215RowLookNew: 16 §2.15: the list appearance switches (tag colour, row cover
// pictures, load order numbers, source and type icons) came with 1.2.0. A player who
// upgraded never met them in the first-run guide, so the launch page announces them as new
// (S.start.rowLookNew) until the player dismisses it (ui.gui.new.rowlook, which the guide's
// "List appearance" card also sets), or once they changed any of the four. Not while the
// first-run guide is under way (no Game Config yet).
func TestRule16215RowLookNew(t *testing.T) {
	e, api, _ := fixture(t)
	if !api.Init().RowLookNew {
		t.Fatal("an upgraded home with none of the switches changed: no hint")
	}
	for _, kv := range [][2]string{{"ui.tagrows", "background"}, {"ui.thumbs", "on"}, {"ui.rowpos", "on"}, {"ui.rowicons", "off"}} {
		e.MustRun("config", "set", kv[0], kv[1])
		if api.Init().RowLookNew {
			t.Fatalf("%s changed: still announced", kv[0])
		}
		if err := e.App.Store.SetMeta("cfg:"+kv[0], ""); err != nil {
			t.Fatal(err)
		}
	}
	if !api.Init().RowLookNew {
		t.Fatal("all four back to their defaults: no hint")
	}
	if err := api.SetSetting(RowLookSeen, "1"); err != nil {
		t.Fatal(err)
	}
	if api.Init().RowLookNew {
		t.Fatal("dismissed (or seen in the guide): still announced")
	}

	fresh := testkit.New(t) // no Game Config: the first-run guide shows the switches itself
	api2 := NewAPI(fresh.App, func(string, any) {})
	t.Cleanup(api2.Close)
	if api2.Init().RowLookNew {
		t.Fatal("announced before any Game Config, while the first-run guide is under way")
	}
}
