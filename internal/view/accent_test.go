package view_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

func TestAccentSettingsRow(t *testing.T) {
	t.Setenv("ARCHO_LANG", "")
	t.Cleanup(func() { view.SetLang("en") })
	e := testkit.New(t)
	choices := cmds.SettingChoices("ui.accent")
	// The colour names read as labels, in Sentence case (#78).
	enLabels := []string{"Default", "Indigo", "Blue", "Cyan", "Teal", "Green", "Grass", "Orange", "Amber", "Red", "Crimson", "Pink", "Plum", "Purple", "Violet", "Iris"}
	zhLabels := []string{"默认", "靛蓝", "蓝", "青", "水鸭", "绿", "草绿", "橙", "琥珀", "红", "绯红", "粉", "梅", "紫", "紫罗兰", "鸢尾"}
	for _, lang := range []string{"en", "zh"} {
		view.SetLang(lang)
		for _, value := range []string{"default", "amber"} {
			e.MustRun("config", "set", "ui.accent", value)
			found := 0
			for _, group := range view.SettingSections(view.SettingsPage(e.App, nil)) {
				for _, item := range group.Items {
					if strings.Join(item.Argv, " ") != "config set ui.accent {}" {
						continue
					}
					found++
					label, labels := "Accent colour", enLabels
					if lang == "zh" {
						label, labels = "强调色", zhLabels
					}
					if group.Title != view.T("Interface") || item.Label != label || item.Edit != "swatches" || item.Value != value ||
						!slices.Equal(item.Choices, choices) || !slices.Equal(item.ChoiceLabels, labels) || view.SettingCommand(item.Argv) != nil {
						t.Fatalf("%s accent row: %+v in %s", lang, item, group.Title)
					}
				}
			}
			if found != 1 {
				t.Fatalf("%s: found %d accent rows", lang, found)
			}
		}
	}
}

func TestAppearanceThemeRow(t *testing.T) {
	e := testkit.New(t)
	defer view.SetLang("en")
	for _, lang := range []string{"en", "zh"} {
		view.SetLang(lang)
		// About's sections (RimArcho, author, changelog), then Interface
		groups := view.SettingSections(view.SettingsPage(e.App, nil))
		if groups[0].Key != view.GroupAbout || groups[3].Title != view.T("Interface") {
			t.Fatalf("first group: %s", groups[0].Title)
		}
		found := 0
		for _, item := range groups[3].Items {
			if strings.Join(item.Argv, " ") != "config set ui.theme {}" {
				continue
			}
			found++
			labels := []string{"Follow system", "Light", "Dark"}
			if lang == "zh" {
				labels = []string{"跟随系统", "浅色", "深色"}
			}
			if item.Edit != "segments" || item.Value != "auto" || !slices.Equal(item.Choices, cmds.SettingChoices("ui.theme")) || !slices.Equal(item.ChoiceLabels, labels) || view.SettingCommand(item.Argv) != nil {
				t.Fatalf("theme row: %+v", item)
			}
		}
		if found != 1 {
			t.Fatalf("found %d theme rows", found)
		}
	}
}
