package view

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/known"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// itemsOf are Can it run's items whose code starts with prefix.
func itemsOf(t *testing.T, e *testkit.Env, prefix string) []Need {
	t.Helper()
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	var out []Need
	for _, it := range BuildNeeds(e.App, st, ps).Items {
		if strings.HasPrefix(it.code, prefix) {
			out = append(out, it)
		}
	}
	return out
}

func ignoreOf(it Need) (Action, bool) {
	for _, a := range it.Actions {
		if a.Kind == ActIgnore {
			return a, a.Key == "I" && a.Label == "ignore it" && len(a.Refs) > 0
		}
	}
	return Action{}, false
}

// #37: a security item can be ignored until its Mod changes, and the launch then asks
// nothing. A Mod on the known-bad list cannot.
func TestSecurityItemCanBeIgnored(t *testing.T) {
	t.Parallel()
	SetLang("en")
	e := testkit.New(t)
	b, err := os.ReadFile(filepath.Join(testkit.DotnetBin(), "sec", "SecDownloadrun.dll"))
	if err != nil {
		t.Fatal(err)
	}
	dir := e.AddWorkshop("1002", testkit.Mod{PackageID: "tester.fixer", Name: "Fixer", Files: map[string]string{"Assemblies/Fixer.dll": string(b)}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.fixer")
	e.AddEnv(false)
	e.MustRun("env", "set", "main", "--launch", "direct")
	scan := func() {
		t.Helper()
		e.MustRun("scan")
		if _, _, err := e.App.SecurityScanLibrary(time.Minute); err != nil {
			t.Fatal(err)
		}
	}
	asks := func() bool { return RunAsking(e.App, ListLaunch).Confirm != nil }
	scan()
	items := itemsOf(t, e, "security.")
	if len(items) != 1 {
		t.Fatalf("items %+v", items)
	}
	ignore, ok := ignoreOf(items[0])
	if !ok {
		t.Fatalf("no ignore action: %+v", items[0].Actions)
	}
	if !asks() {
		t.Fatal("the launch does not ask")
	}
	if done, err := Do(e.App, ignore, 0); err != nil || done != "ignored; shown again when Fixer changes" {
		t.Fatal(done, err)
	}
	if items := itemsOf(t, e, "security."); len(items) != 0 || asks() || len(e.Launched) != 1 {
		t.Fatalf("after ignore: items %+v, launched %v", items, e.Launched)
	}
	// it is listed, and undone, as other ignored problems
	if out := e.MustRun("problems", "--ignored"); !strings.Contains(out, "security.download-run") {
		t.Fatalf("ignored problems:\n%s", out)
	}
	e.MustRun("problems", "unignore", ignore.Refs[0])
	if len(itemsOf(t, e, "security.")) != 1 || !asks() {
		t.Fatal("unignore did not bring it back")
	}
	if _, err := Do(e.App, ignore, 0); err != nil {
		t.Fatal(err)
	}
	// an update of the Mod brings it back, and the question with it
	e.WriteFile(filepath.Join(dir, "Assemblies", "Fixer.dll"), string(b)+"v2")
	e.Advance(time.Hour)
	scan()
	if len(itemsOf(t, e, "security.")) != 1 || !asks() {
		t.Fatal("the Mod changed and its finding stayed ignored")
	}
	e.WriteFile(filepath.Join(e.Home, "known-bad.json"), `{"entries":[{"workshop":"1002","reason":"test","source":"manual"}]}`)
	e.Open()
	bad := itemsOf(t, e, "security.known-bad")
	if len(bad) != 1 {
		t.Fatalf("known-bad items %+v", bad)
	}
	if a, _ := ignoreOf(bad[0]); a.Kind != "" {
		t.Fatalf("a known-bad Mod can be ignored: %+v", a)
	}
}

// #37, #38: what shared logs say about a list can be ignored until the Mod changes: a
// prerequisite seen in them, installed or not, and a pair or a version they show failing.
func TestCorpusItemsCanBeIgnored(t *testing.T) { // not parallel: it replaces the dataset
	SetLang("en")
	defer known.SetForTesting(&known.Data{
		Prereqs: []*known.Prereq{
			{Mod: "tester.user", Needs: "tester.lib", Logs: 40, Players: 30, Without: 50, Items: []string{"type Lib.Comp"}, Class: "xml-load"},
			{Mod: "tester.user", Needs: "tester.absent", Logs: 40, Players: 30, Without: 50, Items: []string{"type Absent.Comp"}, Class: "xml-load"},
		},
		Combos: []*known.Combo{
			{Mods: []string{"tester.user", "tester.other"}, Class: "patch-failed", Templates: []string{"patch-failed|failed"}, Logs: 30, Players: 20, With: 40, Without: 100, WithoutErr: 2},
			{Mods: []string{"tester.other"}, Version: "2.0", Class: "exception", Templates: []string{"exception|failed"}, Logs: 9, Players: 6, With: 10, Without: 80},
		},
	})()
	e := testkit.New(t)
	user := e.AddWorkshop("1001", testkit.Mod{PackageID: "tester.user", Name: "User"})
	e.AddWorkshop("1002", testkit.Mod{PackageID: "tester.lib", Name: "Lib"})
	e.AddWorkshop("1003", testkit.Mod{PackageID: "tester.other", Name: "Other", Files: map[string]string{"About/Manifest.xml": "<Manifest><version>2.0</version></Manifest>"}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.other", "tester.user")
	e.AddEnv(false)
	e.MustRun("scan")
	count := func() int {
		return len(itemsOf(t, e, "dep.observed-missing")) + len(itemsOf(t, e, "combo.known-bad"))
	}
	items := append(itemsOf(t, e, "dep.observed-missing"), itemsOf(t, e, "combo.known-bad")...)
	if len(items) != 4 {
		t.Fatalf("items %+v", items)
	}
	var refs []string
	for i, it := range items {
		ignore, ok := ignoreOf(it)
		if !ok {
			t.Fatalf("%s: no ignore action: %+v", it.Title, it.Actions)
		}
		if ignore.Kind == it.Actions[0].Kind {
			t.Errorf("%s: ignore is the first action", it.Title)
		}
		if _, err := Do(e.App, ignore, 0); err != nil {
			t.Fatal(err)
		}
		refs = append(refs, ignore.Refs...)
		if n := count(); n != len(items)-i-1 {
			t.Fatalf("%d items after ignoring %s", n, it.Title)
		}
	}
	e.MustRun("problems", "unignore", refs[0])
	if n := count(); n != 1 {
		t.Fatalf("%d items after unignore", n)
	}
	// User changes: its two prerequisites and its pair come back, Other's version does not
	e.WriteFile(filepath.Join(user, "Defs", "New.xml"), "<Defs><ThingDef><defName>New</defName></ThingDef></Defs>")
	e.Advance(time.Hour)
	e.MustRun("scan")
	if n := count(); n != 3 {
		t.Fatalf("%d items after User changed", n)
	}
}

// #39: a pair or version whose only errors are missing sounds or textures is no item and
// no count; a weak pair with another error still is one.
func TestCosmeticCombosAreNoItems(t *testing.T) { // not parallel: it replaces the dataset
	SetLang("en")
	sound := "xref-missing|Could not resolve cross-reference: No Verse.SoundDef named … found to give to Verse.Tool …"
	combo := func(mods []string, version string, tpl ...string) *known.Combo {
		return &known.Combo{Mods: mods, Version: version, Class: "xref-missing", Templates: tpl, Logs: 16, Players: 10, With: 40, Without: 100}
	}
	defer known.SetForTesting(&known.Data{Combos: []*known.Combo{
		combo([]string{"tester.user", "tester.sound"}, "", sound),
		combo([]string{"tester.user"}, "2.0", sound),
		combo([]string{"tester.user", "tester.mixed"}, "", sound, "patch-failed|failed"),
	}})()
	e := testkit.New(t)
	for id, n := range map[string]string{"1001": "user", "1002": "sound", "1003": "mixed"} {
		e.AddWorkshop(id, testkit.Mod{PackageID: "tester." + n, Name: n, Files: map[string]string{"About/Manifest.xml": "<Manifest><version>2.0</version></Manifest>"}})
	}
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.user", "tester.sound", "tester.mixed")
	e.AddEnv(false)
	e.MustRun("scan")
	if items := itemsOf(t, e, "combo.known-bad"); len(items) != 1 || items[0].Title != "user and mixed often fail together" {
		t.Fatalf("items %+v", items)
	}
}

// The refusal to ignore a known-bad Mod reads in the player's language, its ref kept.
func TestNotIgnorableTranslated(t *testing.T) {
	defer SetLang("en")
	SetLang("zh")
	got := Text((&app.NotIgnorableError{Ref: "p:abc123", Code: app.CodeSecurityKnownBad}).Error())
	want := strings.Replace(T("%s cannot be ignored: the Mod is on the known-bad list (others confirmed it is harmful); disable it or remove it"), "%s", "p:abc123", 1)
	if got != want || strings.Contains(got, "cannot be ignored") {
		t.Fatal(got)
	}
}
