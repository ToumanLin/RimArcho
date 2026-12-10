package view_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/langpack"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule05WorkshopPacksHint: a Japanese player (05 §5.8, 16 §3.7, §5). Enabled Mods that lack
// Japanese, with no pack installed and a pack the translation map knows on the Workshop, get
// one quiet Can it run hint (worth knowing, never counted) that folds them, subscribes to each
// one's pack through the Workshop subscription flow, and has I; lang:workshop finds them in
// the editor and in the Mod library (and lang:none still does). A Mod named after the language
// that translates nothing ("Erin's Japanese Cuisine": a maybe pack with no target) is an
// ordinary Mod and gets its pack too. Installing a Mod's pack takes it out.
func TestRule05WorkshopPacksHint(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	e := testkit.New(t)
	e.WriteFile(filepath.Join(e.UserData, "Config", "Prefs.xml"), "<PlayerPrefs><langFolderName>Japanese (\u65e5\u672c\u8a9e)</langFolderName></PlayerPrefs>")
	nihongo := "\u65e5\u672c\u8a9e\u7ffb\u8a33" // "Japanese translation"
	e.WriteFile(filepath.Join(e.App.Home, "cache", "steamDB.json"), `{"version":1,"database":{
		"1001":{"steamName":"Big Content","packageId":"tester.content"},
		"1004":{"steamName":"Plain","packageId":"tester.plain"},
		"1005":{"steamName":"Tester Japanese Cuisine","packageId":"tester.cuisine"},
		"1006":{"steamName":"Lonely","packageId":"tester.lonely"},
		"2001":{"steamName":"Big Content `+nihongo+`","dependencies":{"1001":["Big Content","u"]}},
		"2004":{"steamName":"Plain `+nihongo+`","dependencies":{"1004":["Plain","u"]}},
		"2005":{"steamName":"Tester Japanese Cuisine `+nihongo+`","dependencies":{"1005":["Tester Japanese Cuisine","u"]}}}}`)
	e.AddWorkshop("1001", testkit.Sample("tester.content", "Big Content"))
	e.AddWorkshop("1004", testkit.Sample("tester.plain", "Plain"))
	cuisine := testkit.Sample("tester.cuisine", "Tester Japanese Cuisine")
	cuisine.LoadAfter = []string{"tester.plain"} // a link, so the rules say maybe; the name matches no Mod
	e.AddWorkshop("1005", cuisine)
	e.AddWorkshop("1006", testkit.Sample("tester.lonely", "Lonely")) // the map knows no pack
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.content", "tester.plain", "tester.cuisine", "tester.lonely")
	e.AddEnv(false)
	e.MustRun("scan")
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	tr, err := e.App.Translations(ix)
	if err != nil {
		t.Fatal(err)
	}
	if m, _ := ix.ResolveOne("pkg:tester.cuisine"); m == nil || tr.Of(m.ID).Tier != langpack.Maybe || len(tr.Of(m.ID).Targets) != 0 {
		t.Fatalf("the cuisine Mod is not a maybe pack without a target: %+v", tr.Of(m.ID))
	}

	hint := func() *view.Need {
		t.Helper()
		st, err := e.App.Loadout()
		if err != nil {
			t.Fatal(err)
		}
		ps, err := e.App.Problems(false, nil)
		if err != nil {
			t.Fatal(err)
		}
		var out *view.Need
		for _, it := range view.BuildNeeds(e.App, st, ps).Items {
			if it.Kind == app.CodeTranslationWorkshop {
				if out != nil {
					t.Fatalf("two %s items", it.Kind)
				}
				out = &it
			}
		}
		return out
	}
	n := hint()
	if n == nil {
		t.Fatal("no Workshop translation pack hint")
	}
	if n.Counted || n.Status != view.StatusHint || n.Section != view.SectionHint || !n.Fold || len(n.Parts) != 3 || len(n.Mods) != 3 {
		t.Errorf("hint %q: counted %v status %d section %d fold %v parts %v; want one quiet folded hint for 3 Mods", n.Text, n.Counted, n.Status, n.Section, n.Fold, n.Parts)
	}
	var subscribe []string
	ignore := false
	for _, a := range n.Actions {
		if a.Kind == view.ActSubscribe {
			subscribe = slices.Sorted(slices.Values(a.Refs))
		}
		ignore = ignore || a.Kind == view.ActIgnore && a.Key == "I" && len(a.Refs) == 3
	}
	if !slices.Equal(subscribe, []string{"2001", "2004", "2005"}) || !ignore {
		t.Errorf("actions %+v; want subscribe to 2001, 2004, 2005 and I for all three", n.Actions)
	}

	b, err := view.BuildBoard(e.App)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"lang:workshop", "lang:none"} {
		var names []string
		for _, it := range b.Cols[view.Active] {
			if view.ParseQuery(q).Match(&it, view.MatchFacts{}) {
				names = append(names, it.Name)
			}
		}
		slices.Sort(names)
		want := []string{"Big Content", "Plain", "Tester Japanese Cuisine"}
		if q == "lang:none" {
			want = []string{"Big Content", "Lonely", "Plain", "Tester Japanese Cuisine"}
		}
		if !slices.Equal(names, want) {
			t.Errorf("editor %s: %v, want %v", q, names, want)
		}
	}
	lib, err := e.App.Library()
	if err != nil {
		t.Fatal(err)
	}
	r, err := lib.Filter(app.LibQuery{Include: []string{"lang:workshop"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Matches) != 3 {
		t.Errorf("library lang:workshop: %d Mods, want 3", len(r.Matches))
	}

	// a pack installed: its Mod leaves the hint, and with one Mod left the hint names it
	e.AddWorkshop("2001", testkit.Mod{PackageID: "tester.content.ja", Name: "Big Content " + nihongo, LoadAfter: []string{"tester.content"},
		Files: map[string]string{"Languages/Japanese/Keyed/a.xml": "<LanguageData/>"}})
	e.AddWorkshop("2004", testkit.Mod{PackageID: "tester.plain.ja", Name: "Plain " + nihongo, LoadAfter: []string{"tester.plain"},
		Files: map[string]string{"Languages/Japanese/Keyed/a.xml": "<LanguageData/>"}})
	e.MustRun("scan")
	n = hint()
	if n == nil || len(n.Mods) != 1 || n.Fold || n.Text != "Tester Japanese Cuisine has a translation pack on the Workshop" {
		t.Fatalf("after installing two packs: %+v", n)
	}
}
