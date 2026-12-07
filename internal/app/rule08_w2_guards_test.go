package app_test

// Wave-2 guards for 08 rules that were kept as text (docs/prune/rules/08.tsv).

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/order"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 08 §1.2: an order cycle (order.cycle) blocks neither saving to the game, a launch nor a
// pack build.
func TestRule08CycleBlocksNothing(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	for _, n := range []string{"X", "Y"} {
		other := map[string]string{"X": "tester.y", "Y": "tester.x"}[n]
		m := testkit.Sample("tester."+strings.ToLower(n), n)
		e.WriteMod(filepath.Join(e.Game, "Mods", n), m)
		e.WriteFile(filepath.Join(e.Game, "Mods", n, "About", "About.xml"),
			strings.Replace(m.AboutXML(), "</ModMetaData>", "<loadAfter><li>"+other+"</li></loadAfter></ModMetaData>", 1))
	}
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.x")
	scanNow(t, e)
	e.MustRun("enable", refOf(t, e, "Y", ""))
	if out := e.MustRun("problems", "--all"); !strings.Contains(out, "order.cycle") {
		t.Fatalf("no cycle reported:\n%s", out)
	}
	if out, code := e.Run("save"); code != 0 || !strings.Contains(out, "saved v2") {
		t.Fatalf("save with a cycle: exit %d\n%s", code, out)
	}
	e.WriteFile(filepath.Join(e.Steam, "steam.exe"), "")
	if out, code := e.Run("launch", "--dry-run"); code != 0 {
		t.Fatalf("launch with a cycle: exit %d\n%s", code, out)
	}
	if out, code := e.Run("pack", "build", "rule08cycle"); code != 0 {
		t.Fatalf("pack build with a cycle: exit %d\n%s", code, out)
	}
}

// 08 §2.2: ignore references official:<#instance> and official:<Lineage> name the same
// rule; community:<pkg>:<field>:<pkg> is stored as printed (lower-case packageId) and
// reads back the same.
func TestRule08OfficialAndCommunityIgnoreRefs(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	e.WriteMod(filepath.Join(e.Game, "Mods", "X"), testkit.Sample("tester.x", "X"))
	scanNow(t, e)
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	m := rule07Mods(t, e, "X")[0]
	byInst, err1 := ix.StoredConstraintRef("official:" + ix.Ref(m.ID))
	byLin, err2 := ix.StoredConstraintRef("official:" + ix.LRef(m.LineageID))
	if err1 != nil || err2 != nil || byInst != byLin || byInst != order.OfficialRef(m.LineageID) {
		t.Fatalf("official refs: %q %v / %q %v", byInst, err1, byLin, err2)
	}
	if got := ix.DisplayConstraintRef(byInst, func(l string) string { return ix.LRef(l) }); got != "official:"+ix.LRef(m.LineageID) {
		t.Fatalf("display: %q", got)
	}
	c, err := ix.StoredConstraintRef("community:Tester.X:loadAfter:tester.y")
	if err != nil || c != order.CommunityRef("tester.x", "loadAfter", "tester.y") {
		t.Fatalf("community ref: %q %v", c, err)
	}
	e.MustRun("rule", "add", "ignore", "community:Tester.X:loadAfter:tester.y")
	if out := e.MustRun("rule", "list"); !strings.Contains(out, c) {
		t.Fatalf("rule list lacks %s:\n%s", c, out)
	}
}

// 08 §1.5: archo sort marks a top or bottom Mod that is also pulled to the other end
// [also pulled to the other end].
func TestRule08SortMarksBothEnds(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	c := testkit.Sample("tester.c", "C")
	c.Deps = []string{"tester.perf"}
	e.WriteMod(filepath.Join(e.Game, "Mods", "C"), c)
	for _, m := range []string{"A", "Perf"} {
		e.WriteMod(filepath.Join(e.Game, "Mods", m), testkit.Sample("tester."+strings.ToLower(m), m))
	}
	e.WriteFile(filepath.Join(e.Home, "cache", "communityRules.json"), `{"rules": {"tester.perf": {"loadBottom": {"value": true}}}}`)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.a", "tester.perf", "tester.c")
	scanNow(t, e)
	e.MustRun("rule", "add", "top", refOf(t, e, "C", ""))
	out := e.MustRun("sort", "--dry-run")
	if strings.Count(out, "[also pulled to the other end]") != 2 {
		t.Fatalf("C (top, needs Perf) and Perf (bottom) should both be marked:\n%s", out)
	}
}

// 08 §1.6: a node three Mods patch stays reported while any of its pairs is not hidden by
// ignore contested:<#a>:<#b>; it goes once every pair is hidden.
func TestRule08ContestedNodeOfThreeMods(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	bare := func(pkg, name string) testkit.Mod {
		return testkit.Mod{PackageID: pkg, Name: name, Author: "Tester", Files: map[string]string{}}
	}
	replace := func(v string) string {
		return `<Patch><Operation Class="PatchOperationReplace"><xpath>Defs/ThingDef[defName="Lib_Gun"]/statBases/MarketValue</xpath><value><MarketValue>` + v + `</MarketValue></value></Operation></Patch>`
	}
	lib := bare("tester.lib", "Lib")
	lib.Files["Defs/Lib.xml"] = `<Defs><ThingDef><defName>Lib_Gun</defName><statBases><MarketValue>10</MarketValue></statBases></ThingDef></Defs>`
	mods := []testkit.Mod{lib}
	for i, n := range []string{"Alpha", "Beta", "Gamma"} {
		m := bare("tester."+strings.ToLower(n), n)
		m.Files["Patches/P.xml"] = replace(string(rune('2'+i)) + "0")
		mods = append(mods, m)
	}
	for _, m := range mods {
		e.WriteMod(filepath.Join(e.Game, "Mods", m.Name), m)
	}
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.lib", "tester.alpha", "tester.beta", "tester.gamma")
	scanNow(t, e)
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	a, b, g := refOf(t, e, "Alpha", ""), refOf(t, e, "Beta", ""), refOf(t, e, "Gamma", "")
	shown := func() bool {
		return strings.Contains(e.MustRun("problems", "--code", "patch.contested", "--all"), "Lib_Gun")
	}
	if !shown() {
		t.Fatal("no contest before any ignore")
	}
	for i, pair := range [][2]string{{a, b}, {b, g}, {g, a}} {
		e.MustRun("rule", "add", "ignore", "contested:"+pair[0]+":"+pair[1])
		if last := i == 2; shown() == last {
			t.Fatalf("after hiding %d pairs: shown %v", i+1, !last)
		}
	}
	if regexp.MustCompile(`Lib_Gun`).MatchString(e.MustRun("sort", "--dry-run")) {
		t.Fatal("sort preview still names the hidden node")
	}
}

// 08 §2.1: user rules are not list edits: adding or removing one leaves the plan's undo
// history alone.
func TestRule08RulesAreNotUndoSteps(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.MustRun("disable", "pkg:gone.mod")
	h, a := refOf(t, e, "Harmony", ""), refOf(t, e, "A", "")
	e.MustRun("rule", "add", "after", h, a)
	e.MustRun("undo")
	if out := e.MustRun("rule", "list"); !strings.Contains(out, "r:1") {
		t.Fatalf("undo removed the rule:\n%s", out)
	}
	if got := joined(active(t, e)); got != "Core, Harmony, A, ?gone.mod" {
		t.Fatalf("undo should undo the disable: %s", got)
	}
}
