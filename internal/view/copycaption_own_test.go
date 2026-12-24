package view

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// A copy in Archo Monitor's own folder is called Archo Monitor, not by the folder's name
// (pre-release run of 2026-12-23: the copies card said "monitor"); a player's own folder keeps
// its name.
func TestCopyCaptionNamesTheMonitorFolder(t *testing.T) {
	caption := func(label, root string) string {
		s := &source.Source{Kind: source.Extra, Label: label, Root: root}
		return copyCaption(nil, &store.Mod{}, s, "other", []string{"other", "x"}, nil)
	}
	if got := caption(app.MonitorLabel, "/data/monitor"); got != "Archo Monitor" {
		t.Errorf("Archo Monitor's folder: %q", got)
	}
	if got := caption("mine", "/data/my mods"); got != "my mods" {
		t.Errorf("a player's folder: %q", got)
	}
}
