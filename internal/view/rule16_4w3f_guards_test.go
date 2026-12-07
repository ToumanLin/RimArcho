package view_test

import (
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §5 (translation.orphan / translation.available): a translation pack's item on Can it run
// is worth knowing (a quiet hint, never counted); Space enables the pack that is off, I hides
// it until the Mod changes, and nothing is enabled without the player.
func TestRule164W3FTranslationItemsAreWorthKnowing(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	e := testkit.New(t)
	e.AddEnv(false)
	e.WriteFile(filepath.Join(e.UserData, "Config", "Prefs.xml"),
		"<PlayerPrefs><langFolderName>ChineseSimplified (简体中文)</langFolderName></PlayerPrefs>")
	mods := filepath.Join(e.Game, "Mods")
	e.WriteMod(filepath.Join(mods, "Content"), testkit.Sample("tester.content", "Big Content"))
	e.WriteMod(filepath.Join(mods, "Pack"), testkit.Mod{PackageID: "tester.content.zh", Name: "Big Content 汉化",
		LoadAfter: []string{"tester.content"}, Files: map[string]string{"Languages/ChineseSimplified/DefInjected/ThingDef/a.xml": "<LanguageData/>"}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.content")
	e.MustRun("scan")
	rule164w3fCheck := func(code string) {
		t.Helper()
		st, err := e.App.Loadout()
		if err != nil {
			t.Fatal(err)
		}
		ps, err := e.App.Problems(false, nil)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, it := range view.BuildNeeds(e.App, st, ps).Items {
			if it.Kind != code {
				continue
			}
			found = true
			if it.Counted || it.Status != view.StatusHint || it.Section != view.SectionHint {
				t.Errorf("%s %q: counted %v status %d section %d; want a quiet uncounted hint", code, it.Text, it.Counted, it.Status, it.Section)
			}
			var enable, ignore bool
			for _, a := range it.Actions {
				enable = enable || a.Kind == view.ActEnable
				ignore = ignore || (a.Kind == view.ActIgnore && a.Key == "I")
			}
			if !enable || !ignore {
				t.Errorf("%s %q: actions %+v; want enable and I ignore", code, it.Text, it.Actions)
			}
		}
		if !found {
			t.Fatalf("no %s item", code)
		}
	}
	rule164w3fCheck(app.CodeTranslationAvailable)
	// nothing was enabled for the player
	if st, _ := e.App.Loadout(); len(st.List) != 2 {
		t.Fatalf("the list changed by itself: %+v", st.List)
	}
	e.MustRun("enable", "pkg:tester.content.zh")
	e.MustRun("disable", "pkg:tester.content")
	rule164w3fCheck(app.CodeTranslationOrphan)
}
