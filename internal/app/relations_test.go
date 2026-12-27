package app_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 16 §2.5: the marks beside the lists show what a Mod's About.xml says it requires for the
// current game version (alternatives too) and what requires it, among all installed Mods,
// enabled or not; a load order wish (loadAfter) or a dependency not installed is none.
func TestRule16Relations(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	mod := func(name string, deps ...string) {
		m := testkit.Sample("tester."+name, name)
		m.Deps = deps
		e.WriteMod(filepath.Join(e.Game, "Mods", name), m)
	}
	mod("lib")
	mod("fork")
	mod("a", "Tester.LIB_steam", "tester.absent")
	mod("b", "tester.a")
	e.WriteFile(filepath.Join(e.Game, "Mods", "c", "About", "About.xml"), `<ModMetaData><packageId>tester.c</packageId><name>c</name>
 <modDependencies><li><packageId>tester.b</packageId></li></modDependencies>
 <modDependenciesByVersion><v1.6><li><packageId>tester.lib</packageId><alternativePackageIds><li>tester.fork</li></alternativePackageIds></li></v1.6></modDependenciesByVersion>
 <loadAfter><li>tester.a</li></loadAfter></ModMetaData>`)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.lib", "tester.a")
	scanNow(t, e)
	check := func(name, needs, by string) {
		t.Helper()
		st, err := e.App.Loadout()
		if err != nil {
			t.Fatal(err)
		}
		id := ""
		for _, m := range st.Ix.Mods {
			if m.PackageID == "tester."+name {
				id = m.ID
			}
		}
		r, err := e.App.Relations(st, id)
		if err != nil {
			t.Fatal(err)
		}
		names := func(ids []string) string {
			var out []string
			for _, id := range ids {
				out = append(out, strings.TrimPrefix(st.Ix.ByID[id].PackageID, "tester."))
			}
			slices.Sort(out)
			return strings.Join(out, " ")
		}
		if names(r.Needs) != needs || names(r.NeededBy) != by {
			t.Errorf("%s needs %q, needed by %q; want %q and %q", name, names(r.Needs), names(r.NeededBy), needs, by)
		}
	}
	check("lib", "", "a c")
	check("fork", "", "c")
	check("a", "lib", "b")
	check("b", "a", "")
	check("c", "fork lib", "")
	// a Mod whose About.xml changed is read again after a scan
	mod("b", "tester.lib")
	scanNow(t, e)
	check("lib", "", "a b c")
	check("a", "lib", "")
}
