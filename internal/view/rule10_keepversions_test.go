package view_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 10 §2, 16 §2.6: the build page says every Mod stays in the pack. Its trim step names
// what leaving out other game versions' folders saves; with the player's choice to keep
// them it says each Mod is copied whole. A Mod that does not list the game's version is a
// warning that it stays in the pack.
func TestRule10BuildPageKeepVersions(t *testing.T) {
	view.SetLang("en")
	t.Cleanup(func() { view.SetLang("en") })
	e := testkit.New(t)
	e.AddEnv(false)
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5033 rev1153\n")
	m := testkit.Sample("tester.old", "Old16")
	m.Supported = []string{"1.5", "1.6"}
	m.Files["1.5/Defs/x.xml"] = "<Defs/>"
	m.Files["1.6/Defs/x.xml"] = "<Defs/>"
	e.WriteMod(filepath.Join(e.Game, "Mods", "Old16"), m)
	e.WriteModsConfig("1.7.5033 rev1153", "ludeon.rimworld", "tester.old")
	e.MustRun("scan")
	page := func(keep bool) *view.BuildPage {
		t.Helper()
		pl, err := e.App.PlanPack("p", keep)
		if err != nil {
			t.Fatal(err)
		}
		pl.Measure(e.App.PacksDir())
		return view.BuildPageOf(pl, "default", "", e.App.PacksDir(), 0)
	}
	step := func(p *view.BuildPage, key string) view.BuildStep {
		for _, s := range p.Steps {
			if s.Key == key {
				return s
			}
		}
		t.Fatalf("no step %s", key)
		return view.BuildStep{}
	}
	p := page(false)
	if s := step(p, "check"); !strings.Contains(s.Text, "1 mod does not list game version 1.7.") || !strings.Contains(s.Text, "stay in the pack") || len(s.More) != 1 {
		t.Errorf("check: %+v", s)
	}
	if s := step(p, "trim"); s.Title != "Leave out what is not used" || !strings.HasPrefix(s.Text, "Every mod stays; only what 1.7 loads is copied: 1 mod carries") {
		t.Errorf("trim: %+v", s)
	}
	if s := step(page(true), "trim"); s.Title != "Copy every mod whole" || !strings.HasPrefix(s.Text, "Every mod is copied whole") {
		t.Errorf("trim kept: %+v", s)
	}
}
