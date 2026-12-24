package app_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.14 "Ignored warnings": an ignored finding the current problems still hold is said
// as Can it run said it, and the Mods' names in it are set apart (SettingItem.Emph) like a
// rule's (VM 2026-12-06 V3 bug 9: names not brighter than the words).
func TestIgnoredFindingNamesSetApart(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Lib"), testkit.Sample("tester.lib", "Lib"))
	e.WriteFile(filepath.Join(e.Game, "Mods", "Needy", "About", "About.xml"), `<ModMetaData><packageId>tester.needy</packageId><name>Needy</name>
<supportedVersions><li>1.6</li></supportedVersions><modDependencies><li><packageId>tester.lib</packageId><displayName>Lib</displayName></li></modDependencies></ModMetaData>`)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.needy")
	scanNow(t, e)
	p := byCode(problems(t, e).List, "dep.inactive")[0]
	e.MustRun("problems", "ignore", p.Ref)
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range view.IgnoredGroup(e.App, st).Items {
		if strings.HasPrefix(it.Key, "ignored.i:") {
			if it.Label != "Needy" || it.Value != "Missing dependency: Lib" || !slices.Contains(it.Emph, "Lib") {
				t.Fatalf("row %q: names set apart %q", it.Value, it.Emph)
			}
			return
		}
	}
	t.Fatal("no row for the ignored finding")
}

// An ignored order warning Can it run still reports reads in the interface language: by its
// two Mods, without the claim's English "but is at 9, before 10" (1.1.10 recheck R3).
func TestIgnoredOrderWarningInLanguage(t *testing.T) {
	e := setup(t, false)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Lib"), testkit.Sample("tester.lib", "Lib"))
	e.WriteFile(filepath.Join(e.Game, "Mods", "Late", "About", "About.xml"), `<ModMetaData><packageId>tester.late</packageId><name>Late</name>
<supportedVersions><li>1.6</li></supportedVersions><loadAfter><li>tester.lib</li></loadAfter></ModMetaData>`)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.late", "tester.lib")
	scanNow(t, e)
	ps := byCode(problems(t, e).List, "order.violated")
	if len(ps) == 0 {
		t.Fatal("no order warning")
	}
	e.MustRun("problems", "ignore", ps[0].Ref)
	view.SetLang("zh")
	t.Cleanup(func() { view.SetLang("en") })
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range view.IgnoredGroup(e.App, st).Items {
		if strings.HasPrefix(it.Key, "ignored.i:") {
			if strings.Contains(it.Value, "should load") || strings.Contains(it.Value, "but is at") || !strings.Contains(it.Value, "Late") || !strings.Contains(it.Value, "Lib") {
				t.Fatalf("row %q", it.Value)
			}
			if strings.Contains(it.ValueNote, view.T("no longer reported")) {
				t.Fatalf("still reported, note %q", it.ValueNote)
			}
			return
		}
	}
	t.Fatal("no row for the ignored warning")
}
