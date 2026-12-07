package app_test

// Wave-3 guards for 07 rules whose named guard did not fail under a mutation
// (docs/prune/wave3/w3-07-08.tsv).

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 07 §7.6: a followed collection's mods that are not installed are counted, each with its
// Workshop link to subscribe, in the check and in the sync.
func TestRule07CollectionNotInstalledLinks(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	e.AddWorkshop("1002", testkit.Sample("tester.d", "D"))
	scanNow(t, e)
	items := []string{"2009463077", "1001"}
	fakeCollection(t, e, &items)
	e.MustRun("plan", "follow", "default", "3000000009")
	items = []string{"2009463077", "1002", "5550001"} // Far Mod (5550001) is not installed
	link := "Far Mod  https://steamcommunity.com/sharedfiles/filedetails/?id=5550001"
	for _, args := range [][]string{{"plan", "sync", "default", "--check"}, {"plan", "sync", "default"}} {
		out := e.MustRun(args...)
		if !strings.Contains(out, "not installed: 1 (subscribe in the Workshop)") || !strings.Contains(out, link) {
			t.Fatalf("%v lacks the count or the link:\n%s", args, out)
		}
	}
}

// 07 §4.1: save --dry-run previews the changes since the newest version and the count of
// missing entries kept, and writes nothing.
func TestRule07SaveDryRunShowsDiffAndMissing(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t) // the list keeps gone.mod, which is not installed
	scanNow(t, e)
	e.MustRun("enable", refOf(t, e, "B", ""))
	orig := e.ReadModsConfig()
	out := e.MustRun("save", "--dry-run")
	for _, want := range []string{"(1 missing entries kept)", "changes: 1 since v1", "added  ", "  B  at "} {
		if !strings.Contains(out, want) {
			t.Fatalf("dry run lacks %q:\n%s", want, out)
		}
	}
	if e.ReadModsConfig() != orig {
		t.Fatal("save --dry-run wrote ModsConfig.xml")
	}
}

// 07 §5.1: the hidden Workshop copy of a locked Mod says "backup version: the game uses
// <copy>", not that the game cannot load it.
func TestRule07PinnedWorkshopCopyNamesTheBackup(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	ws := e.AddWorkshop("4100", testkit.Sample("tester.pin", "Pinned"))
	e.CopyTree(ws, filepath.Join(e.Game, "Mods", "_4100_"))
	hide(e, ws)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.pin")
	scanNow(t, e)
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	mod := st.Ix.ByID[refID(t, e, "Pinned", source.Workshop)]
	if got := view.UnloadableWhy(st, mod); !strings.HasPrefix(got, "backup version: the game uses ") {
		t.Fatalf("hidden Workshop copy: %q", got)
	}
}

// 07 §1.6: the default game versions leave out official content and Mods that declare no
// supportedVersions: Core listing only 1.6 and an undeclared Mod change neither the count
// nor the range.
func TestRule07DefaultVersionsSkipOfficialAndUndeclared(t *testing.T) {
	t.Parallel()
	e := versionsEnv(t) // Harmony 1.4–1.6, A 1.4 1.5, B 1.3–1.5; made on 1.6
	e.WriteFile(filepath.Join(e.Game, "Data", "Core", "About", "About.xml"),
		`<ModMetaData><name>Core</name><author>Ludeon Studios</author><packageId>Ludeon.RimWorld</packageId><supportedVersions><li>1.6</li></supportedVersions></ModMetaData>`)
	e.WriteFile(filepath.Join(e.Game, "Mods", "Bare", "About", "About.xml"),
		`<ModMetaData><name>Bare</name><author>Tester</author><packageId>tester.bare</packageId></ModMetaData>`)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "brrainz.harmony", "tester.a", "tester.b", "tester.bare")
	scanNow(t, e)
	pv := gameVersions(t, e)
	if got := app.FormatVersions(pv.Allowed); got != "1.4–1.6" || pv.Counted != 3 {
		t.Fatalf("default %s from %d mods (common %v)", got, pv.Counted, pv.Common)
	}
}
