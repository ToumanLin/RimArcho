package view_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

func TestArchoMotionSettingsRow(t *testing.T) {
	t.Setenv("ARCHO_LANG", "")
	t.Cleanup(func() { view.SetLang("en") })
	e := testkit.New(t)
	for _, lang := range []string{"en", "zh"} {
		view.SetLang(lang)
		for _, value := range []string{"live", "still", "off"} {
			e.MustRun("config", "set", "ui.archo.motion", value)
			found := 0
			for _, group := range view.SettingSections(view.SettingsPage(e.App, nil)) {
				for i, item := range group.Items {
					if strings.Join(item.Argv, " ") != "config set ui.archo.motion {}" {
						continue
					}
					found++
					labels := []string{view.T("Off"), view.T("Still"), view.T("Animated")}
					hover := view.T("Off: no Archo in the window, and the window's icon becomes the bow without her; still shows one picture per expression")
					if group.Title != view.T("Interface") || item.Label != view.T("Archo") ||
						item.Value != value || item.Edit != "segments" || item.Hover != hover ||
						!slices.Equal(item.Choices, []string{"off", "still", "live"}) ||
						!slices.Equal(item.ChoiceLabels, labels) || view.SettingCommand(item.Argv) != nil {
						t.Fatalf("%s motion row: %+v in %s", lang, item, group.Title)
					}
					if i == 0 || strings.Join(group.Items[i-1].Argv, " ") != "config set ui.gpu {}" {
						t.Fatal("Archo must follow GPU acceleration")
					}
					if lang == "zh" {
						for _, key := range []string{"Off", "Still", "Animated", "Off: no Archo in the window, and the window's icon becomes the bow without her; still shows one picture per expression"} {
							if view.T(key) == key {
								t.Errorf("missing translation: %s", key)
							}
						}
					}
				}
			}
			if found != 1 {
				t.Fatalf("%s: found %d motion rows", lang, found)
			}
		}
	}
}

// Settings › motion (16 §2.14): follow system or reduced, after Archo animation, translated.
func TestMotionSettingsRow(t *testing.T) {
	t.Setenv("ARCHO_LANG", "")
	t.Cleanup(func() { view.SetLang("en") })
	e := testkit.New(t)
	for _, lang := range []string{"en", "zh"} {
		view.SetLang(lang)
		for _, value := range []string{"auto", "reduced"} {
			e.MustRun("config", "set", "ui.motion", value)
			found := 0
			for _, group := range view.SettingSections(view.SettingsPage(e.App, nil)) {
				for i, item := range group.Items {
					if strings.Join(item.Argv, " ") != "config set ui.motion {}" {
						continue
					}
					found++
					if group.Title != view.T("Interface") || item.Label != view.T("Motion") || item.Value != value || item.Edit != "segments" ||
						!slices.Equal(item.Choices, []string{"auto", "reduced"}) ||
						!slices.Equal(item.ChoiceLabels, []string{view.T("Follow system"), view.T("Reduced")}) || item.Hover == "" {
						t.Fatalf("%s motion row: %+v", lang, item)
					}
					if i == 0 || strings.Join(group.Items[i-1].Argv, " ") != "config set ui.archo.motion {}" {
						t.Fatal("motion must follow Archo animation")
					}
					if lang == "zh" {
						for _, key := range []string{"Motion", "reduced"} {
							if view.T(key) == key {
								t.Errorf("missing translation: %s", key)
							}
						}
						if strings.Contains(item.Hover, "keeps the window still") {
							t.Error("missing translation of the motion hover")
						}
					}
				}
			}
			if found != 1 {
				t.Fatalf("%s: found %d motion rows", lang, found)
			}
		}
	}
	if _, code := e.Run("config", "set", "ui.motion", "fast"); code == 0 {
		t.Fatal("ui.motion accepted an unknown value")
	}
}

// TestRule16ArchoOffSettingsRows: Settings › Interface has one Archo row (ui.archo.motion, off |
// still | animated); while she is off her other rows (in the sidebar, quick buttons) are left
// out, since they change nothing then (16 §2.14, §7.1).
func TestRule16ArchoOffSettingsRows(t *testing.T) {
	t.Setenv("ARCHO_LANG", "")
	t.Cleanup(func() { view.SetLang("en") })
	e := testkit.New(t)
	keys := func() []string {
		var out []string
		for _, group := range view.SettingSections(view.SettingsPage(e.App, nil)) {
			if group.Title != view.T("Interface") {
				continue
			}
			for _, item := range group.Items {
				if len(item.Argv) > 2 && strings.HasPrefix(item.Argv[2], "ui.archo.") {
					out = append(out, item.Argv[2])
					if item.Argv[2] == "ui.archo.motion" && item.Value != cmds.Setting(e.App, "ui.archo.motion") {
						t.Fatalf("Archo row: %+v", item)
					}
				}
			}
		}
		return out
	}
	if got := keys(); !slices.Equal(got, []string{"ui.archo.motion", "ui.archo.side", "ui.archo.quick"}) {
		t.Fatalf("Archo's rows with her on: %v", got)
	}
	e.MustRun("config", "set", "ui.archo.motion", "off")
	if got := keys(); !slices.Equal(got, []string{"ui.archo.motion"}) {
		t.Fatalf("Archo's rows with her off: %v", got)
	}
	for _, lang := range []string{"zh-TW", "ja", "ko", "ru"} {
		view.SetLang(lang)
		if key := "Off: no Archo in the window, and the window's icon becomes the bow without her; still shows one picture per expression"; view.T(key) == key {
			t.Errorf("%s: missing translation: %s", lang, key)
		}
	}
}
