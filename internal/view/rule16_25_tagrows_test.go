package view_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.5 "Row" (issue #66): Settings › Interface has "tag colour" right after the accent
// colour, a switch of only band (the default: the band at the row's left), background (the
// band and the row tinted in the tag's colour) and name (the band and the Mod's name in it).
// It is config set ui.tagrows band|background|title, which refuses any other value and keeps
// the player's choice; archo tag color says what the colour shows.
func TestRule1625TagRowsSetting(t *testing.T) {
	e, _, _ := shellEnv(t)
	e.MustRun("tag", "add", "tester.a", "weapons")
	shows := func(colour string) string { return e.MustRun("tag", "color", "weapons", colour) }
	if out := shows("orange"); !strings.Contains(out, "a band at the left of its mods' rows, where") {
		t.Errorf("band: tag color says\n%s", out)
	}
	section := func() view.SettingGroup {
		return rule16214Section(t, view.SettingsPage(e.App, nil), view.GroupInterface)
	}
	g := section()
	accent, _ := rule16214Item(t, g, "ui.accent")
	i, it := rule16214Item(t, g, "ui.tagrows")
	if i != accent+1 {
		t.Errorf("tag colour is row %d, want %d (right after the accent colour)", i, accent+1)
	}
	if it.Label != "tag colour" || it.Edit != "segments" || it.Hover == "" {
		t.Errorf("row %+v: want the labelled segments with a hover", it)
	}
	if it.Value != "band" || !slices.Equal(it.Choices, []string{"band", "background", "title"}) || !slices.Equal(it.ChoiceLabels, []string{"only band", "background", "name"}) {
		t.Errorf("value %q choices %q labels %q: want band of band|background|title (only band, background, name)", it.Value, it.Choices, it.ChoiceLabels)
	}
	// in order (a map's is random): the refused value below must leave the last one, title
	for _, c := range [][2]string{{"background", "their background"}, {"title", "their names"}} {
		value, says := c[0], c[1]
		e.MustRun("config", "set", "ui.tagrows", value)
		if _, it := rule16214Item(t, section(), "ui.tagrows"); it.Value != value {
			t.Errorf("after set %s: %q", value, it.Value)
		}
		if out := shows("teal"); !strings.Contains(out, says) {
			t.Errorf("%s: tag color says\n%s", value, out)
		}
	}
	if _, code := e.Run("config", "set", "ui.tagrows", "row"); code != cmds.ExitUsage {
		t.Errorf("an unknown value: exit %d, want usage", code)
	}
	if got := cmds.Setting(e.App, "ui.tagrows"); got != "title" {
		t.Errorf("a refused value changed the choice: %q", got)
	}
}
