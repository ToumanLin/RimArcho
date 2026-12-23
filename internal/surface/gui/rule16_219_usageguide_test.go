//go:build windows || cgo

package gui

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule16219UsageGuideOffer: 16 §2.19: the launch page offers the usage guide in one "new"
// line (S.start.usageGuideNew) to every player, new or upgraded, until its cross
// (ui.gui.new.usageguide) removes it for good. Not before there is a Game Config: the
// first-run guide is under way.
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
	if api2.Init().UsageGuideNew {
		t.Fatal("offered before any Game Config, while the first-run guide is under way")
	}
}
