package app_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/langpack"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 08 \u00a71.1: a version's entry in modDependenciesByVersion or loadAfterByVersion replaces the
// general list, even when it is empty, as the game's ModMetaDataInternal.InitVersionedData
// does; a Mod that does not list the game's version reads the entry of the newest older
// version it lists. GitHub #76: a Mod that dropped its library for 1.7 (general list names
// it, <v1.7></v1.7> is empty) was told it needs the library.
func TestRule08ByVersionReplacesGeneralList(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	mods := filepath.Join(e.Game, "Mods")
	e.WriteMod(filepath.Join(mods, "Lib"), testkit.Sample("tester.oldlib", "Old Library"))
	e.WriteMod(filepath.Join(mods, "Other"), testkit.Sample("tester.newlib", "New Library"))
	e.WriteFile(filepath.Join(mods, "Dropped", "About", "About.xml"), `<ModMetaData><packageId>tester.dropped</packageId><name>Dropped</name>
 <supportedVersions><li>1.5</li><li>1.6</li></supportedVersions>
 <modDependencies><li><packageId>tester.oldlib</packageId><displayName>Old Library</displayName></li></modDependencies>
 <modDependenciesByVersion><v1.5><li><packageId>tester.newlib</packageId></li></v1.5><v1.6></v1.6></modDependenciesByVersion>
 <loadAfter><li>tester.oldlib</li></loadAfter>
 <loadAfterByVersion><v1.6></v1.6></loadAfterByVersion></ModMetaData>`)
	// lists only 1.5: the game reads its 1.5 entry, which names the new library
	e.WriteFile(filepath.Join(mods, "Older", "About", "About.xml"), `<ModMetaData><packageId>tester.older</packageId><name>Older</name>
 <supportedVersions><li>1.4</li><li>1.5</li></supportedVersions>
 <modDependencies><li><packageId>tester.oldlib</packageId></li></modDependencies>
 <modDependenciesByVersion><v1.5><li><packageId>tester.newlib</packageId></li></v1.5></modDependenciesByVersion></ModMetaData>`)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.dropped", "tester.older")
	scanNow(t, e)
	var needs []string
	for _, p := range byCode(problems(t, e).List, "dep.inactive") {
		needs = append(needs, p.Claim)
	}
	if len(needs) != 1 || !slices.ContainsFunc(needs, func(c string) bool { return strings.Contains(c, "pkg:tester.newlib") }) {
		t.Fatalf("dep.inactive %v, want only the new library (for Older)", needs)
	}
}

// 05 \u00a75.8, 08 \u00a71.7: a Mod that ships only the language's folder and declares loadBefore a
// Mod is a sure pack of that Mod, and a pack's order next to its own Mod is never a warning,
// whichever side it is on. GitHub #77: a Chinese pack declaring loadBefore its Mod made
// "the Mod should load after its translation" a warning.
func TestRule08PackBeforeItsModIsNoWarning(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	e.WriteFile(filepath.Join(e.UserData, "Config", "Prefs.xml"),
		"<PlayerPrefs><langFolderName>ChineseSimplified (\u7b80\u4f53\u4e2d\u6587)</langFolderName></PlayerPrefs>")
	mods := filepath.Join(e.Game, "Mods")
	e.WriteMod(filepath.Join(mods, "Content"), testkit.Sample("tester.content", "Far Content"))
	e.WriteFile(filepath.Join(mods, "Pack", "About", "About.xml"), `<ModMetaData><packageId>tester.content.zh_copy</packageId><name>Far Content `+hanzi+`</name>
 <supportedVersions><li>1.1</li></supportedVersions>
 <loadBefore><li>Tester.Content</li></loadBefore></ModMetaData>`)
	e.WriteFile(filepath.Join(mods, "Pack", "Languages", "ChineseSimplified", "Keyed", "a.xml"), "<LanguageData/>")
	// the pack after its Mod, as the player wants it
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.content", "tester.content.zh_copy")
	scanNow(t, e)
	f, _ := langFacts(t, e)
	if g := f["tester.content.zh_copy"]; g == nil || g.Tier != langpack.Sure || !slices.Equal(g.Targets, []string{"tester.content"}) {
		t.Fatalf("pack facts %+v", g)
	}
	if ps := byCode(problems(t, e).List, "order.violated"); len(ps) != 0 {
		t.Fatalf("pack order reported: %s", ps[0].Claim)
	}
}
