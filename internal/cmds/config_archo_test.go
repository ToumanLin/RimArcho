package cmds_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

func TestArchoMotionSetting(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	choices := []string{"live", "still"}
	if !slices.Equal(cmds.SettingChoices("ui.archo.motion"), choices) || cmds.Setting(e.App, "ui.archo.motion") != "live" {
		t.Fatal("unexpected Archo motion choices/default")
	}
	if out := e.MustRun("config", "get"); !strings.Contains(out, "ui.archo.motion: live") {
		t.Fatal(out)
	}
	for _, value := range choices {
		e.MustRun("config", "set", "ui.archo.motion", value)
		e.Open()
		if got := cmds.Setting(e.App, "ui.archo.motion"); got != value {
			t.Fatalf("reopened motion: %q, want %q", got, value)
		}
	}
	for _, value := range []string{"", "Live", "animated", "on", "off", "invalid"} {
		if _, code := e.Run("config", "set", "ui.archo.motion", value); code != cmds.ExitUsage {
			t.Errorf("invalid motion %q: exit %d", value, code)
		}
		if got := cmds.Setting(e.App, "ui.archo.motion"); got != "still" {
			t.Fatalf("invalid motion overwrote saved value: %q", got)
		}
	}
}

// TestRule16ArchoShowSetting: ui.archo.show (on | off, on by default) says whether Archo is in
// the window at all (16 §7.1, §8.6). Before it, Archo animation "off" turned her off: such a
// stored value reads as ui.archo.show off until the player sets the switch, and as the default
// animation for her figures; "off" is no longer an animation value (16 §2.14).
func TestRule16ArchoShowSetting(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	if !slices.Equal(cmds.SettingChoices("ui.archo.show"), []string{"on", "off"}) || cmds.Setting(e.App, "ui.archo.show") != "on" {
		t.Fatal("ui.archo.show is on | off, on by default")
	}
	// the full list names it only when off, so it stays within 40 lines (13 I5)
	if out := e.MustRun("config", "get"); strings.Contains(out, "ui.archo.show") || !strings.Contains(e.MustRun("config", "get", "ui.archo.show"), "ui.archo.show: on") {
		t.Fatal("config get lists Show Archo at its default, or config get ui.archo.show does not show it")
	}
	e.MustRun("config", "set", "ui.archo.show", "off")
	if !strings.Contains(e.MustRun("config", "get"), "ui.archo.show: off") {
		t.Fatal("config get does not list Show Archo off")
	}
	e.Open()
	if got := cmds.Setting(e.App, "ui.archo.show"); got != "off" {
		t.Fatalf("reopened: %q", got)
	}
	if _, code := e.Run("config", "set", "ui.archo.show", "hidden"); code != cmds.ExitUsage {
		t.Fatal("an unknown value was taken")
	}
	// a home from before the switch, with Archo animation off
	old := testkit.New(t)
	if err := old.App.Store.SetMeta("cfg:ui.archo.motion", "off"); err != nil {
		t.Fatal(err)
	}
	if cmds.Setting(old.App, "ui.archo.show") != "off" || cmds.Setting(old.App, "ui.archo.motion") != "live" {
		t.Fatalf("old motion off: show %q, motion %q", cmds.Setting(old.App, "ui.archo.show"), cmds.Setting(old.App, "ui.archo.motion"))
	}
	old.MustRun("config", "set", "ui.archo.show", "on")
	if cmds.Setting(old.App, "ui.archo.show") != "on" {
		t.Fatal("the switch set on does not bring her back over the old motion off")
	}
}
