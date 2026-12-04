package view_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// stopKinds are the actions with which the player stops an item (16 §2.4 "Ignore and dismiss").
var stopKinds = []string{view.ActIgnore, view.ActDismiss, view.ActUndismiss, view.ActVersionMute, view.ActIgnoreRule,
	view.ActDismissConflict, view.ActKeepOutside, view.ActAnswer}

// requireChoice fails for a warning or error of Can it run the player cannot stop: every one
// has an ignore or a dismiss (or settles itself), whatever the last run showed. The run's
// errors (StatusLog) are the game log's. It returns the kinds it checked.
func requireChoice(t *testing.T, n *view.Needs) map[string]bool {
	t.Helper()
	seen := map[string]bool{}
	for _, it := range n.Items {
		if it.Status != view.StatusErr && it.Status != view.StatusWarn || it.Into != "" {
			continue
		}
		kind := it.Kind
		if kind == "" {
			kind = it.Title
		}
		seen[kind] = true
		if !slices.ContainsFunc(it.Actions, func(a view.Action) bool { return slices.Contains(stopKinds, a.Kind) }) {
			var ks []string
			for _, a := range it.Actions {
				ks = append(ks, a.Kind)
			}
			t.Errorf("%s %q: no ignore or dismiss (actions %v)", kind, it.Text, ks)
		}
	}
	return seen
}

// Every warning and error of Can it run can be stopped by the player (16 §2.4; the
// maintainer, 2026-12-04: respect the player's will): one synthetic home stages as many kinds as one list
// can hold at once, with the last run's log, and each of them has I. Then a dismiss: the
// item leaves the count and moves under worth knowing with "show it again", and shows again.
func TestEveryWarningCanBeStopped(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	mods := filepath.Join(e.Game, "Mods")
	about := func(pkg, name, extra string, versions ...string) string {
		if len(versions) == 0 {
			versions = []string{"1.6"}
		}
		return fmt.Sprintf("<ModMetaData><packageId>%s</packageId><name>%s</name><author>Tester</author><supportedVersions><li>%s</li></supportedVersions>%s</ModMetaData>",
			pkg, name, strings.Join(versions, "</li><li>"), extra)
	}
	mod := func(dir, pkg, name, extra string, files map[string]string, versions ...string) {
		if files == nil {
			files = map[string]string{}
		}
		files["About/About.xml"] = about(pkg, name, extra, versions...)
		e.WriteMod(filepath.Join(mods, dir), testkit.Mod{PackageID: pkg, Name: name, Author: "Tester", Files: files})
	}
	mod("Lib", "tester.lib", "Lib", "", map[string]string{"Defs/Lib.xml": "<Defs><ThingDef><defName>Lib_Station</defName></ThingDef></Defs>\n"})
	mod("Off", "tester.off", "Off", "", map[string]string{"Defs/Off.xml": "<Defs><ThingDef><defName>Off_Thing</defName></ThingDef></Defs>\n"})
	mod("Needy", "tester.needy", "Needy", "<modDependencies><li><packageId>tester.absent</packageId><displayName>Absent</displayName></li><li><packageId>tester.off</packageId><displayName>Off</displayName></li></modDependencies>", nil)
	mod("Hater", "tester.hater", "Hater", "<incompatibleWith><li>tester.lib</li></incompatibleWith>", nil)
	mod("Zed", "tester.zed", "Zed", "", nil)
	mod("Late", "tester.late", "Late", "<modDependencies><li><packageId>tester.zed</packageId><displayName>Zed</displayName></li></modDependencies>", nil)
	mod("Patcher", "tester.patcher", "Patcher", "", map[string]string{"Patches/P.xml": "<Patch>\n  <Operation Class=\"PatchOperationAdd\">\n    <xpath>Defs/ThingDef[defName=\"Off_Thing\"]</xpath>\n    <value><x/></value>\n  </Operation>\n</Patch>\n"})
	deco := filepath.Join(mods, "Deco", "1.6", "Patches", "LibPatch.xml")
	mod("Deco", "tester.deco", "Deco", "", map[string]string{"1.6/Patches/LibPatch.xml": "<Patch>\n  <Operation Class=\"PatchOperationFindMod\">\n    <mods><li>Lib</li></mods>\n    <match Class=\"PatchOperationAdd\">\n" +
		"      <xpath>Defs/ThingDef[defName=\"Lib_Station\"]/comps/li[@Class=\"CompProperties_Styling\"]/styles</xpath>\n      <value><li>x</li></value>\n    </match>\n  </Operation>\n</Patch>\n"})
	mod("Kid", "tester.kid", "Kid", "", map[string]string{"Defs/Kid.xml": "<Defs><ThingDef ParentName=\"NoSuchBase\"><defName>Kid_Thing</defName></ThingDef></Defs>\n"})
	mod("Old", "tester.old", "Old", "", nil, "1.5")
	e.AddWorkshop("3000000501", testkit.Mod{PackageID: "tester.bad", Name: "Bad"})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.lib", "tester.needy", "tester.hater", "tester.late", "tester.zed",
		"tester.patcher", "tester.deco", "tester.kid", "tester.old", "tester.bad", "tester.ghost")
	os.Chtimes(e.ModsConfig, e.Now().Add(-time.Hour), e.Now().Add(-time.Hour))
	e.AddEnv(false)
	e.WriteFile(filepath.Join(e.Home, app.KnownBadFile), `{"entries":[{"workshop":"3000000501","reason":"steals saves","source":"manual"}]}`)
	e.MustRun("scan")
	e.MustRun("plan", "versions", "default", "1.4-1.5")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	e.RecordLaunch(e.Now().Add(-30 * time.Minute))
	logPath := filepath.Join(e.UserData, "Player.log")
	e.WriteFile(logPath, fmt.Sprintf("Mono path[0] = 'x'\nRimWorld 1.6.4633 rev1261\n\n"+
		"[Deco] Patch operation Verse.PatchOperationFindMod(Lib) failed\nfile: %s\n\n", deco))
	os.Chtimes(logPath, e.Now(), e.Now())
	e.App.LazyLog, e.App.LogCacheOnly = false, false

	n := needsOf(t, e)
	seen := requireChoice(t, n)
	var missing []string
	for _, k := range []string{"dep.missing", "dep.inactive", "incompat.active", "order.violated", "entry.missing", "patch.no-match",
		"def.parent-missing", "version.unsupported", "security.known-bad"} {
		if !seen[k] {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		var got []string
		for k := range seen {
			got = append(got, k)
		}
		sort.Strings(got)
		t.Fatalf("not staged: %v (got %v)", missing, got)
	}

	// dismiss the list's game-version item (no problem behind it), then show it again
	find := func(n *view.Needs) *view.Need {
		for i := range n.Items {
			if strings.Contains(n.Items[i].Text, "allows 1.4–1.5") {
				return &n.Items[i]
			}
		}
		return nil
	}
	it := find(n)
	if it == nil || !it.Counted {
		t.Fatalf("no game-version item: %+v", it)
	}
	count := n.Count
	var dismiss view.Action
	for _, a := range it.Actions {
		if a.Kind == view.ActDismiss {
			dismiss = a
		}
	}
	if dismiss.Key != "I" || len(dismiss.Refs) != 1 || dismiss.Refs[0] != it.ID {
		t.Fatalf("dismiss: %+v", dismiss)
	}
	if _, err := view.Do(e.App, dismiss, 0); err != nil {
		t.Fatal(err)
	}
	n = needsOf(t, e)
	it = find(n)
	if it == nil || !it.Dismissed || it.Counted || it.Section != view.SectionHint || n.Count != count-1 {
		t.Fatalf("dismissed item (count %d → %d): %+v", count, n.Count, it)
	}
	var again view.Action
	for _, a := range it.Actions {
		if a.Kind == view.ActUndismiss {
			again = a
		}
	}
	if _, err := view.Do(e.App, again, 0); err != nil {
		t.Fatal(err)
	}
	if n = needsOf(t, e); find(n) == nil || find(n).Dismissed || n.Count != count {
		t.Fatalf("shown again: count %d, %+v", n.Count, find(n))
	}
}

// checkedNeeds is view.BuildNeeds with requireChoice: every Can it run the view tests build is
// checked for warnings the player cannot stop.
func checkedNeeds(t *testing.T, a *app.App, st *app.LoadoutState, ps *app.ProblemSet) *view.Needs {
	t.Helper()
	n := view.BuildNeeds(a, st, ps)
	requireChoice(t, n)
	return n
}
