package app_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/langpack"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// hanzi is "Chinese localisation", written as escapes (17 §4).
const hanzi = "\u6c49\u5316"

// translationHome writes a game set to Chinese with a content Mod, two sure packs for it, a
// maybe pack, a Mod shipping Chinese itself, one shipping it only for an old version, and a
// collection pack keeping each translation in a folder loaded with its Mod (05 §5.8).
func translationHome(t *testing.T) *testkit.Env {
	t.Helper()
	e := setup(t, false)
	e.WriteFile(filepath.Join(e.UserData, "Config", "Prefs.xml"),
		"<PlayerPrefs><langFolderName>ChineseSimplified (\u7b80\u4f53\u4e2d\u6587)</langFolderName></PlayerPrefs>")
	mods := filepath.Join(e.Game, "Mods")
	zh := func(rel string) map[string]string {
		return map[string]string{rel + "Languages/ChineseSimplified/DefInjected/ThingDef/a.xml": "<LanguageData/>"}
	}
	e.WriteMod(filepath.Join(mods, "Content"), testkit.Sample("tester.content", "Big Content"))
	p1 := testkit.Mod{PackageID: "tester.content.zh", Name: "Big Content " + hanzi, LoadAfter: []string{"tester.content"}, Files: zh("")}
	p1.Files["Textures/UI/a.png"] = "x"
	e.WriteMod(filepath.Join(mods, "PackOne"), p1)
	e.WriteMod(filepath.Join(mods, "PackTwo"), testkit.Mod{PackageID: "other.bigcontent.cn", Name: "Big Content Chinese", Deps: []string{"tester.content"}, Files: zh("1.6/")})
	maybe := testkit.Mod{PackageID: "tester.content.zhcode", Name: "Big Content " + hanzi + " (code)", LoadAfter: []string{"tester.content"}, Files: zh("")}
	maybe.Files["Assemblies/Strings.dll"] = "MZ"
	e.WriteMod(filepath.Join(mods, "Maybe"), maybe)
	own := testkit.Sample("tester.own", "Own Chinese")
	own.Files["1.6/Languages/ChineseSimplified (\u7b80\u4f53\u4e2d\u6587)/Keyed/a.xml"] = "<LanguageData/>"
	e.WriteMod(filepath.Join(mods, "Own"), own)
	old := testkit.Sample("tester.old", "Old Chinese")
	old.Files["1.4/Languages/ChineseSimplified/Keyed/a.xml"] = "<LanguageData/>"
	old.Files["1.6/Defs/a.xml"] = "<Defs/>"
	e.WriteMod(filepath.Join(mods, "Old"), old)
	coll := testkit.Mod{PackageID: "tester.collection", Name: "Everything " + hanzi, Files: map[string]string{
		"LoadFolders.xml": `<loadFolders><v1.6><li IfModActive="tester.old">Old</li><li IfModActive="tester.gone">Gone</li></v1.6></loadFolders>`,
		"Old/Languages/ChineseSimplified/Keyed/a.xml":  "<LanguageData/>",
		"Gone/Languages/ChineseSimplified/Keyed/a.xml": "<LanguageData/>",
	}}
	e.WriteMod(filepath.Join(mods, "Collection"), coll)
	// the pack first, as players often have it
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.content.zh", "tester.own", "tester.content", "tester.old")
	scanNow(t, e)
	return e
}

func langFacts(t *testing.T, e *testkit.Env) (map[string]*app.LangFacts, *app.Translations) {
	t.Helper()
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	tr, err := e.App.Translations(ix)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]*app.LangFacts{}
	for _, m := range ix.Mods {
		out[m.PackageID] = tr.Of(m.ID)
	}
	return out, tr
}

// TestTranslationFacts: detection from the stored file lists, for the game's language.
func TestTranslationFacts(t *testing.T) {
	t.Parallel()
	e := translationHome(t)
	f, tr := langFacts(t, e)
	if tr.Lang.Key != "chinesesimplified" || !tr.Lang.FromGame {
		t.Fatalf("language %+v", tr.Lang)
	}
	want := map[string]struct {
		tier    langpack.Tier
		own     bool
		targets []string
	}{
		"tester.content":        {langpack.None, false, nil},
		"tester.content.zh":     {langpack.Sure, true, []string{"tester.content"}},
		"other.bigcontent.cn":   {langpack.Sure, true, []string{"tester.content"}},
		"tester.content.zhcode": {langpack.Maybe, true, []string{"tester.content"}},
		"tester.own":            {langpack.None, true, nil},
		"tester.old":            {langpack.None, false, nil}, // Chinese only in an unloaded 1.4 folder
		"tester.collection":     {langpack.Sure, true, []string{"tester.old"}},
	}
	for pkg, w := range want {
		g := f[pkg]
		if g == nil {
			t.Fatalf("%s: no facts", pkg)
		}
		if g.Tier != w.tier || g.Own != w.own || !slices.Equal(g.Targets, w.targets) {
			t.Errorf("%s: tier %v own %v targets %v, want %v %v %v", pkg, g.Tier, g.Own, g.Targets, w.tier, w.own, w.targets)
		}
	}
	if got := tr.PacksFor("tester.content"); len(got) != 3 {
		t.Errorf("packs for content: %v", got)
	}
	// the setting overrides the game's language
	e.MustRun("config", "set", app.LangSetting, "Russian")
	if _, tr := langFacts(t, e); tr.Lang.Key != "russian" || tr.Lang.FromGame || tr.PacksFor("tester.content") != nil {
		t.Fatalf("setting: %+v %v", tr.Lang, tr.PacksFor("tester.content"))
	}
}

// TestTranslationPlayerWord: `translates` confirms or points a pack, `ignore translation:`
// unmarks one (08 §2.1, §2.2).
func TestTranslationPlayerWord(t *testing.T) {
	t.Parallel()
	e := translationHome(t)
	maybe, content, pack := refOf(t, e, "Big Content "+hanzi+" (code)", ""), refOf(t, e, "Big Content", ""), refOf(t, e, "Big Content "+hanzi, "")
	e.MustRun("rule", "add", "translates", maybe, content)
	e.MustRun("rule", "add", "ignore", "translation:"+pack)
	f, _ := langFacts(t, e)
	if g := f["tester.content.zhcode"]; g.Tier != langpack.Sure || g.Player != "yes" || g.Auto != langpack.Maybe {
		t.Errorf("confirmed maybe: %+v", g)
	}
	if g := f["tester.content.zh"]; g.Tier != langpack.None || g.Player != "no" {
		t.Errorf("dismissed pack: %+v", g)
	}
	if out := e.MustRun("rule", "list"); !strings.Contains(out, "translates") || !strings.Contains(out, "translation:") {
		t.Errorf("rule list:\n%s", out)
	}
}

// TestTranslationSort: a sure pack goes right after the last Mod it translates and links,
// and its order is never a warning (08 §1.7).
func TestTranslationSort(t *testing.T) {
	t.Parallel()
	e := translationHome(t)
	if out := e.MustRun("problems", "--all"); strings.Contains(out, "order.violated") {
		t.Fatalf("pack order reported:\n%s", out)
	}
	e.MustRun("sort")
	got := active(t, e)
	want := []string{"Core", "Own Chinese", "Big Content", "Big Content " + hanzi, "Old Chinese"}
	if !slices.Equal(got, want) {
		t.Fatalf("sorted %v, want %v", got, want)
	}
}

// TestTranslationLists: `archo translations` sorts the enabled Mods by where the language
// comes from, and the library's lang: key and order hang packs under their Mod (13 §4.2,
// 16 §2.9, §3.7).
func TestTranslationLists(t *testing.T) {
	t.Parallel()
	e := translationHome(t)
	out := e.MustRun("translations")
	for _, want := range []string{"(the game's language)", "from a pack", "pkg:tester.content", "Own Chinese", "packs (sure, maybe",
		"[sure] translates pkg:tester.content (on)", "missing", "Old Chinese"} {
		if !strings.Contains(out, want) {
			t.Errorf("translations lacks %q:\n%s", want, out)
		}
	}
	if out := e.MustRun("translations", "--missing"); strings.Contains(out, "Own Chinese") || strings.Contains(out, "Core") || !strings.Contains(out, "Old Chinese") {
		t.Errorf("--missing:\n%s", out)
	}
	// in the library an installed pack counts, enabled or not
	lib := e.MustRun("library", "--include", "lang:pack")
	if !strings.Contains(lib, "Old Chinese") || !strings.Contains(lib, "Big Content") || strings.Contains(lib, "Own Chinese") {
		t.Errorf("library lang:pack:\n%s", lib)
	}
	all := e.MustRun("library", "--all")
	if i, j := strings.Index(all, "Big Content  "), strings.Index(all, "Big Content Chinese"); i < 0 || j < i {
		t.Errorf("pack before its Mod in the library (%d, %d):\n%s", i, j, all)
	}
}

// TestTranslationFindings: an enabled Mod with an installed pack that is off, and a pack on
// while its Mod is off, are info findings that suggest enabling (05 §4.3).
func TestTranslationFindings(t *testing.T) {
	t.Parallel()
	e := translationHome(t)
	out := e.MustRun("problems", "--min-severity", "info", "--all")
	if !strings.Contains(out, "translation.available") || strings.Contains(out, "translation.orphan") {
		t.Fatalf("problems:\n%s", out)
	}
	e.MustRun("disable", "pkg:tester.content")
	if out := e.MustRun("problems", "--min-severity", "info", "--all"); !strings.Contains(out, "translation.orphan") {
		t.Fatalf("after disabling the Mod:\n%s", out)
	}
}
