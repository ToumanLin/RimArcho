package view_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/deps"
	"github.com/ToumanLin/RimArcho/internal/textures"
	"github.com/ToumanLin/RimArcho/internal/view"
)

func TestExternalToolsSettings(t *testing.T) {
	e, _, _ := shellEnv(t)
	e.App.SteamCMDNoPath = true
	path := filepath.Join(e.App.LocalDir(), deps.SteamCMD, deps.SteamCMDExecutable())
	e.WriteFile(path, "fake")
	for _, lang := range []string{"en", "zh"} {
		view.SetLang(lang)
		t.Cleanup(func() { view.SetLang("en") })
		groups := view.SettingSections(view.SettingsPage(e.App, nil))
		found := false
		for _, g := range groups {
			if g.Title == view.T("Texture optimisation") {
				t.Fatal("old todds group remains")
			}
			if g.Title == "SteamCMD" {
				if len(g.Items) != 1 || g.Items[0].Argv[2] != "steamcmd.account" {
					t.Fatalf("SteamCMD account group %+v", g)
				}
			}
			if g.Title != view.T("External tools") {
				continue
			}
			found = true
			if lang == "zh" && g.Title != "外部工具" {
				t.Fatal(g.Title)
			}
			if len(g.Items) != len(deps.Names) {
				t.Fatalf("rows %+v", g.Items)
			}
			for j, it := range g.Items {
				name := deps.Names[j]
				if name == deps.ImageText {
					// no path of the player's own: the models and the runtime fit only each other
					if it.Edit != "" || it.EditValue != nil {
						t.Fatalf("path editor %+v", it)
					}
				} else if it.Edit != "path" || it.EditValue == nil || !it.File || view.SettingCommand(it.Argv) != nil {
					t.Fatalf("path editor %+v", it)
				}
				if it.Value == "" || (len(it.Actions) == 0 && !(name == deps.Todds && textures.ToddsZipURL == "")) {
					t.Fatalf("tool status/actions %+v", it)
				}
				if name == deps.SteamCMD {
					if it.Value != view.T("Installed") || !strings.Contains(it.Note, path) || len(it.Actions) != 2 || *it.EditValue != "" {
						t.Fatalf("own SteamCMD %+v", it)
					}
				}
				for _, act := range it.Actions {
					if view.SettingCommand(act.Argv) != nil || act.Task == "" || act.Pending == "" || act.Confirm == "" || !view.IsSettingTask(act.Task) {
						t.Fatalf("action %+v", act)
					}
				}
			}
		}
		if !found {
			t.Fatal("missing external tools group")
		}
	}
}

func TestExternalToolConfiguredEditValue(t *testing.T) {
	t.Parallel()
	e, _, _ := shellEnv(t)
	external := filepath.Join(e.Root, "external", deps.SteamCMDExecutable())
	e.WriteFile(external, "external")
	e.MustRun("config", "set", "steamcmd.path", external)
	g := view.DependencyGroup(e.App)
	it := g.Items[1]
	if it.EditValue == nil || *it.EditValue != external || len(it.Actions) != 2 || !strings.Contains(it.Note, external) {
		t.Fatalf("configured row %+v", it)
	}
	reset := it.Actions[1]
	if reset.Label != view.T("Use default") || view.SettingCommand(reset.Argv) != nil {
		t.Fatal(reset)
	}
	e.MustRun(reset.Argv...)
	if next := view.DependencyGroup(e.App).Items[1]; next.EditValue == nil || *next.EditValue != "" {
		t.Fatal(next)
	}
}

func TestSteamCMDRemovalHiddenWhenItHoldsMods(t *testing.T) {
	t.Parallel()
	e, _, _ := shellEnv(t)
	e.App.SteamCMDNoPath = true
	dir := filepath.Join(e.App.LocalDir(), deps.SteamCMD)
	e.WriteFile(filepath.Join(dir, deps.SteamCMDExecutable()), "tool")
	e.WriteFile(filepath.Join(dir, "steamapps", "workshop", "content", "294100", "123", "keep.txt"), "mod")
	it := view.DependencyGroup(e.App).Items[1]
	if len(it.Actions) != 1 || it.Actions[0].Argv[1] != "install" {
		t.Fatalf("unsafe removal offered: %+v", it.Actions)
	}
}
