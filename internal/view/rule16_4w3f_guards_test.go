package view_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §5 (T4): several broken requirements merge into one counted item naming the number of
// Mods out of order (a Mod with two broken requirements counts once), each requirement a part.
func TestRule164W3FOrderViolationsMergeIntoModsOutOfOrder(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	e := testkit.New(t)
	e.AddWorkshop("2009463077", testkit.Mod{PackageID: "brrainz.harmony", Name: "Harmony"})
	e.AddWorkshop("1002", testkit.Sample("tester.lib", "Lib"))
	gamma := testkit.Sample("tester.gamma", "Gamma")
	gamma.Deps = []string{"brrainz.harmony", "tester.lib"}
	e.AddWorkshop("1001", gamma)
	delta := testkit.Sample("tester.delta", "Delta")
	delta.Deps = []string{"brrainz.harmony"}
	e.AddWorkshop("1003", delta)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.gamma", "tester.delta", "brrainz.harmony", "tester.lib")
	e.AddEnv(false)
	e.MustRun("scan")
	b, err := view.BuildBoard(e.App)
	if err != nil {
		t.Fatal(err)
	}
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	parts := 0
	for _, it := range checkedNeeds(t, e.App, b.St, ps).Items {
		if it.Kind == "order.violated" && it.Counted {
			got, parts = append(got, it.Text), len(it.Parts)
		}
	}
	if len(got) != 1 || got[0] != "2 mods are out of order" || parts != 3 {
		t.Fatalf("order items %q, parts %d", got, parts)
	}
}

// 16 §5 (22): fix automatically (F) counts the dependency-enable items plus the items sort
// fixes, and is not offered (0) when no installed dependency waits to be enabled.
func TestRule164W3FAutoFixCountNeedsADependency(t *testing.T) {
	t.Parallel()
	sortOnly := view.Need{Counted: true, Actions: []view.Action{{Kind: view.ActSort, Key: "S"}}}
	enable := view.Need{Counted: true, Target: "tester.lib", Actions: []view.Action{{Kind: view.ActEnable, Key: "space"}}}
	merged := view.Need{Counted: true, Into: "need:host", Target: "tester.other", Actions: []view.Action{{Kind: view.ActEnable}}}
	if n := view.AutoFixCount([]view.Need{sortOnly, sortOnly, merged}); n != 0 {
		t.Fatalf("only sort items: F counts %d, want 0 (not offered)", n)
	}
	if n := view.AutoFixCount([]view.Need{sortOnly, enable, merged}); n != 2 {
		t.Fatalf("one enable and one sort item: F counts %d, want 2", n)
	}
}

// 16 §5 (24): an identity question offers same, copy and unrelated alike, and each answer's
// confirmation says that u cannot undo it.
func TestRule164W3FIdentityAnswersSayNoUndo(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	e := testkit.New(t)
	e.AddEnv(false)
	dir := filepath.Join(e.Game, "Mods", "Old")
	e.WriteMod(dir, testkit.Sample("tester.old", "Shared payload"))
	e.MustRun("scan")
	e.Remove(dir)
	e.MustRun("scan")
	e.WriteMod(filepath.Join(e.Game, "Mods", "New"), testkit.Sample("tester.new", "Shared payload"))
	e.MustRun("scan")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	var answers []view.Action
	for _, it := range view.BuildNeeds(e.App, st, &app.ProblemSet{}).Items {
		if it.Group != view.GroupConfirm {
			continue
		}
		for _, a := range it.Actions {
			if a.Kind == view.ActAnswer {
				answers = append(answers, a)
			}
		}
	}
	if len(answers) != 3 {
		t.Fatalf("answers: %+v", answers)
	}
	for _, a := range answers {
		if !strings.Contains(a.Warn, "this answer cannot be undone with u") || a.Confirm == "" {
			t.Errorf("%s: confirm %q, warn %q", a.Answer, a.Confirm, a.Warn)
		}
	}
}

// 16 §5 (10): the version aggregate appears only when some Mods stopped at the previous
// version; Mods that list only older versions are information and get no aggregate item.
func TestRule164W3FVersionAggregateOnlyForPreviousVersion(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	e := testkit.New(t)
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5000 rev1")
	e.AddWorkshop("1001", testkit.Mod{PackageID: "tester.old", Name: "Old", Supported: []string{"1.4"}})
	e.AddWorkshop("1002", testkit.Mod{PackageID: "tester.older", Name: "Older", Supported: []string{"1.3", "1.4"}})
	e.WriteModsConfig("1.7.5000 rev1", "ludeon.rimworld", "tester.old", "tester.older")
	e.AddEnv(false)
	e.MustRun("scan")
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range checkedNeeds(t, e.App, ps.State, ps).Items {
		if strings.Contains(it.Text, "do not list 1.7") || strings.Contains(it.Text, "does not list 1.7") {
			t.Fatalf("older-only Mods got a version item: %q", it.Text)
		}
	}
}

// 16 §5 (translation.orphan / translation.available): a translation pack's item on Can it run
// is worth knowing (a quiet hint, never counted); Space enables the pack that is off, I hides
// it until the Mod changes, and nothing is enabled without the player.
func TestRule164W3FTranslationItemsAreWorthKnowing(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	e := testkit.New(t)
	e.AddEnv(false)
	e.WriteFile(filepath.Join(e.UserData, "Config", "Prefs.xml"),
		"<PlayerPrefs><langFolderName>ChineseSimplified (\u7b80\u4f53\u4e2d\u6587)</langFolderName></PlayerPrefs>")
	mods := filepath.Join(e.Game, "Mods")
	e.WriteMod(filepath.Join(mods, "Content"), testkit.Sample("tester.content", "Big Content"))
	e.WriteMod(filepath.Join(mods, "Pack"), testkit.Mod{PackageID: "tester.content.zh", Name: "Big Content \u6c49\u5316",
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
