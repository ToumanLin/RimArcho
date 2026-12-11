package view_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.5 "Row" (issue #66): Settings › Interface has "tag colour on rows" right after the
// accent colour, a switch of band (the default: the band at the row's left only) and whole
// row (the band and the row tinted in the tag's colour). It is config set ui.tagrows, which
// refuses any other value and keeps the player's choice; archo tag color says which it shows.
func TestRule1625TagRowsSetting(t *testing.T) {
	e, _, _ := shellEnv(t)
	e.MustRun("tag", "add", "tester.a", "weapons")
	if out := e.MustRun("tag", "color", "weapons", "orange"); !strings.Contains(out, "a band at the left") || strings.Contains(out, "whole rows") {
		t.Errorf("band: tag color says\n%s", out)
	}
	section := func() view.SettingGroup {
		return rule16214Section(t, view.SettingsPage(e.App, nil), view.GroupInterface)
	}
	g := section()
	accent, _ := rule16214Item(t, g, "ui.accent")
	i, it := rule16214Item(t, g, "ui.tagrows")
	if i != accent+1 {
		t.Errorf("tag colour on rows is row %d, want %d (right after the accent colour)", i, accent+1)
	}
	if it.Label != "tag colour on rows" || it.Edit != "segments" || it.Hover == "" {
		t.Errorf("row %+v: want the labelled segments with a hover", it)
	}
	if it.Value != "band" || !slices.Equal(it.Choices, []string{"band", "row"}) || !slices.Equal(it.ChoiceLabels, []string{"band", "whole row"}) {
		t.Errorf("value %q choices %q labels %q: want band of band|row (band, whole row)", it.Value, it.Choices, it.ChoiceLabels)
	}
	e.MustRun("config", "set", "ui.tagrows", "row")
	if _, it := rule16214Item(t, section(), "ui.tagrows"); it.Value != "row" {
		t.Errorf("after set row: %q", it.Value)
	}
	if _, code := e.Run("config", "set", "ui.tagrows", "stripe"); code != cmds.ExitUsage {
		t.Errorf("an unknown value: exit %d, want usage", code)
	}
	if got := cmds.Setting(e.App, "ui.tagrows"); got != "row" {
		t.Errorf("a refused value changed the choice: %q", got)
	}
	if out := e.MustRun("tag", "color", "weapons", "teal"); !strings.Contains(out, "whole rows") {
		t.Errorf("row: tag color says\n%s", out)
	}
}
