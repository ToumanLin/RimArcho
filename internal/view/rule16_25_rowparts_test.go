package view_test

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.5 "Row": Settings › Interface has two on/off switches for what a list row shows
// besides the name: "load order numbers" (ui.rowpos, off by default: the number before each
// enabled Mod; screen readers still hear each row's position) and "source and type icons"
// (ui.rowicons, on by default). Each keeps the player's choice and refuses other values.
func TestRule1625RowPartsSettings(t *testing.T) {
	e, _, _ := shellEnv(t)
	section := func() view.SettingGroup {
		return rule16214Section(t, view.SettingsPage(e.App, nil), view.GroupInterface)
	}
	for _, c := range []struct{ key, label, def, other string }{
		{"ui.rowpos", "load order numbers", "off", "on"},
		{"ui.rowicons", "source and type icons", "on", "off"},
	} {
		_, it := rule16214Item(t, section(), c.key)
		if it.Label != c.label || it.Edit != "choice" || it.Hover == "" || it.Value != c.def {
			t.Errorf("%s: %+v, want %q, a switch with a hover, %s by default", c.key, it, c.label, c.def)
		}
		e.MustRun("config", "set", c.key, c.other)
		if _, it := rule16214Item(t, section(), c.key); it.Value != c.other {
			t.Errorf("%s after set %s: %q", c.key, c.other, it.Value)
		}
		if _, code := e.Run("config", "set", c.key, "maybe"); code != cmds.ExitUsage {
			t.Errorf("%s: an unknown value: exit %d, want usage", c.key, code)
		}
		if got := cmds.Setting(e.App, c.key); got != c.other {
			t.Errorf("%s: a refused value changed the choice: %q", c.key, got)
		}
	}
}
