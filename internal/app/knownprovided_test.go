package app_test

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/known"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// Issue #38: with the full Dubs Bad Hygiene enabled, a player was told to install Lite,
// which conflicts with it. An observed prerequisite is not reported when the facts of the
// last check say enabled Mods provide everything the entry names.
func TestObservedPrereqProvidedByAnotherMod(t *testing.T) { // not parallel: it replaces the dataset
	pr := func(needs string, items ...string) *known.Prereq {
		return &known.Prereq{Mod: "tester.user", Needs: needs, Logs: 40, Players: 30, Without: 50, Items: items, Class: "xref-missing"}
	}
	research, sprinkler, mote := "def ResearchProjectDef Irrigation", "def ThingDef Sprinkler", "def SoundDef Splash"
	defer known.SetForTesting(&known.Data{Prereqs: []*known.Prereq{
		pr("tester.all", research, sprinkler),
		pr("tester.partly", research, mote),
		pr("tester.othertype", "def ThingDef Irrigation"), // a Def of that name, another type
		pr("tester.abstract", "abstract WaterBase"),
		pr("tester.conditional", "def ThingDef NeedsAbsent"), // MayRequire of a Mod that is not enabled
		pr("tester.condmet", "def ThingDef NeedsUser"),
		pr("tester.kind", "error patch-failed|x", research),
		pr("tester.none"),
		pr("tester.capped", research, sprinkler, "abstract WaterBase", "def ThingDef NeedsUser", "def ThingDef Pipe"), // the entry may know more
		pr("tester.type", "type ModA.Boot"),
		pr("tester.typeabsent", "type ModA.Nowhere"),
		pr("tester.disabled", "def ThingDef OnlyInDisabled"),
	}})()
	e := testkit.New(t)
	dll, err := os.ReadFile(filepath.Join(testkit.DotnetBin(), "ModA.dll"))
	if err != nil {
		t.Fatal(err)
	}
	defs := `<Defs><ResearchProjectDef><defName>Irrigation</defName></ResearchProjectDef>
<ThingDef><defName>Sprinkler</defName></ThingDef><ThingDef Name="WaterBase" Abstract="True"/><ThingDef><defName>Pipe</defName></ThingDef>
<ThingDef MayRequire="tester.absent"><defName>NeedsAbsent</defName></ThingDef><ThingDef MayRequire="Tester.User"><defName>NeedsUser</defName></ThingDef></Defs>`
	e.AddWorkshop("1001", testkit.Mod{PackageID: "tester.user", Name: "User"})
	full := e.AddWorkshop("1002", testkit.Mod{PackageID: "tester.full", Name: "Full", Files: map[string]string{"Defs/A.xml": defs, "Assemblies/ModA.dll": string(dll)}})
	e.AddWorkshop("1003", testkit.Mod{PackageID: "tester.off", Name: "Off", Files: map[string]string{"Defs/A.xml": "<Defs><ThingDef><defName>OnlyInDisabled</defName></ThingDef></Defs>"}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.full", "tester.user")
	e.AddEnv(false)
	e.MustRun("scan")
	reported := func() string {
		t.Helper()
		ps, err := e.App.Problems(false, nil)
		if err != nil {
			t.Fatal(err)
		}
		var l []string
		for _, p := range byCode(ps.List, "dep.observed-missing") {
			l = append(l, strings.TrimPrefix(p.Key, "tester."))
		}
		sort.Strings(l)
		return strings.Join(l, " ")
	}
	const every = "abstract all capped conditional condmet disabled kind none othertype partly type typeabsent"
	if got := reported(); got != every {
		t.Fatalf("with no facts, all are reported; got %s", got)
	}
	if _, err := e.App.Analyze(nil); err != nil {
		t.Fatal(err)
	}
	types, err := e.App.Store.TypeDefiners([]string{"ModA.Boot"})
	if err != nil {
		t.Fatal(err)
	}
	want := "capped conditional disabled kind none othertype partly typeabsent"
	if len(types) == 0 {
		t.Fatal("the fixture DLL has no type ModA.Boot")
	}
	if got := reported(); got != want {
		t.Fatalf("reported %s, want %s", got, want)
	}
	// partly provided: still reported, and the evidence says what is there
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range byCode(ps.List, "dep.observed-missing") {
		have := 0
		for _, ev := range p.Evidence {
			if strings.HasPrefix(ev.Text, "enabled already: ") {
				have++
				if p.Key == "tester.partly" && !strings.HasSuffix(ev.Text, " provides "+research) {
					t.Errorf("partly: %s", ev.Text)
				}
			}
		}
		if p.Key == "tester.partly" && have != 1 || p.Key == "tester.typeabsent" && have != 0 {
			t.Errorf("%s: %d provided items in the evidence", p.Key, have)
		}
	}
	// the provider changed and no check has read it since: its facts say nothing
	e.WriteFile(filepath.Join(full, "Defs", "A.xml"), "<Defs><ThingDef><defName>Changed</defName></ThingDef></Defs>")
	e.Advance(time.Hour)
	e.MustRun("scan")
	if got := reported(); got != every {
		t.Fatalf("with stale facts, all are reported; got %s", got)
	}
	// disabled, it provides nothing
	e.WriteFile(filepath.Join(full, "Defs", "A.xml"), defs)
	e.Advance(time.Hour)
	e.MustRun("scan")
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.user")
	if _, err := e.App.Analyze(nil); err != nil {
		t.Fatal(err)
	}
	if got := reported(); got != every {
		t.Fatalf("with the provider disabled, all are reported; got %s", got)
	}
}

// #38: a Mod that cannot be added to the list is never suggested: an enabled Mod declares
// it incompatible, or it declares an enabled Mod incompatible.
func TestObservedPrereqNeverSuggestsIncompatible(t *testing.T) { // not parallel: it replaces the dataset
	pr := func(needs string) *known.Prereq {
		return &known.Prereq{Mod: "tester.user", Needs: needs, Logs: 40, Players: 30, Without: 50, Items: []string{"def ThingDef X"}}
	}
	defer known.SetForTesting(&known.Data{Prereqs: []*known.Prereq{pr("tester.lite"), pr("tester.says"), pr("tester.fine"), pr("tester.old")}})()
	e := testkit.New(t)
	about := func(id, pkg, body string) {
		e.AddWorkshop(id, testkit.Mod{PackageID: pkg, Name: pkg, Files: map[string]string{"About/About.xml": "<ModMetaData><packageId>" + pkg +
			"</packageId><name>" + pkg + "</name><supportedVersions><li>1.6</li></supportedVersions>" + body + "</ModMetaData>"}})
	}
	about("1001", "tester.user", "")
	// for another game version only: tester.old can be added
	about("1002", "tester.full", "<incompatibleWith><li>Tester.Lite_steam</li></incompatibleWith><incompatibleWithByVersion><v1.5><li>tester.old</li></v1.5></incompatibleWithByVersion>")
	about("1003", "tester.says", "<incompatibleWith><li>tester.full</li></incompatibleWith>")
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.full", "tester.user")
	e.AddEnv(false)
	e.MustRun("scan")
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range byCode(ps.List, "dep.observed-missing") {
		got = append(got, p.Key)
	}
	sort.Strings(got)
	if strings.Join(got, " ") != "tester.fine tester.old" {
		t.Fatalf("reported %v", got)
	}
}

// The problems path pays for observed prerequisites by the few entries a list meets, not by
// its size: a few indexed queries against the facts of a large library.
func BenchmarkObservedPrereqProvided(b *testing.B) {
	var prs []*known.Prereq
	for i := 0; i < 20; i++ {
		prs = append(prs, &known.Prereq{Mod: "tester.m0000", Needs: fmt.Sprintf("absent.n%d", i), Logs: 40, Without: 50,
			Items: []string{fmt.Sprintf("def ThingDef D%04d_01", i), fmt.Sprintf("def ThingDef Shared%d", i)}})
	}
	defer known.SetForTesting(&known.Data{Prereqs: prs})()
	e := testkit.New(b)
	active := []string{"ludeon.rimworld"}
	for i := 0; i < 1300; i++ {
		pkg := fmt.Sprintf("tester.m%04d", i)
		var sb strings.Builder
		sb.WriteString("<Defs>")
		for k := 0; k < 40; k++ {
			fmt.Fprintf(&sb, "<ThingDef><defName>D%04d_%02d</defName></ThingDef>", i, k)
		}
		sb.WriteString("</Defs>")
		e.AddWorkshop(fmt.Sprint(3300000+i), testkit.Mod{PackageID: pkg, Name: pkg, Files: map[string]string{"Defs/A.xml": sb.String()}})
		if i < 450 {
			active = append(active, pkg)
		}
	}
	e.WriteModsConfig("1.6.4633 rev1261", active...)
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.Analyze(nil); err != nil {
		b.Fatal(err)
	}
	st, err := e.App.Loadout()
	if err != nil {
		b.Fatal(err)
	}
	for _, n := range []int{0, 1, 20} {
		b.Run(fmt.Sprintf("%d-entries", n), func(b *testing.B) {
			defer known.SetForTesting(&known.Data{Prereqs: prs[:n], Combos: []*known.Combo{{Mods: []string{"absent"}, Templates: []string{"x"}}}})()
			for i := 0; i < b.N; i++ {
				if _, err := e.App.DeclFindings(st); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// An enabled, loadable Mod that names both sides of a declared incompatibility makes them
// work together (05 §4.3): the other side may be suggested again.
func TestObservedPrereqBridgedIncompatible(t *testing.T) { // not parallel: it replaces the dataset
	defer known.SetForTesting(&known.Data{Prereqs: []*known.Prereq{{Mod: "tester.user", Needs: "tester.lite", Logs: 40, Players: 30, Without: 50, Items: []string{"def ThingDef X"}}}})()
	e := testkit.New(t)
	about := func(id, pkg, body string) {
		e.AddWorkshop(id, testkit.Mod{PackageID: pkg, Name: pkg, Files: map[string]string{"About/About.xml": "<ModMetaData><packageId>" + pkg +
			"</packageId><name>" + pkg + "</name><supportedVersions><li>1.6</li></supportedVersions>" + body + "</ModMetaData>"}})
	}
	about("1001", "tester.user", "")
	about("1002", "tester.full", "<incompatibleWith><li>tester.lite</li></incompatibleWith>")
	about("1003", "tester.lite", "")
	about("1004", "tester.bridge", "<loadAfter><li>tester.full</li><li>tester.lite</li></loadAfter>")
	reported := func() int {
		ps, err := e.App.Problems(false, nil)
		if err != nil {
			t.Fatal(err)
		}
		return len(byCode(ps.List, "dep.observed-missing"))
	}
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.full", "tester.user", "tester.bridge")
	e.AddEnv(false)
	e.MustRun("scan")
	if n := reported(); n != 1 {
		t.Fatalf("with the bridge enabled: %d", n)
	}
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.full", "tester.user")
	e.MustRun("scan")
	if n := reported(); n != 0 {
		t.Fatalf("without the bridge: %d", n)
	}
}
