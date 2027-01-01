package view_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// A Mod whose XML names what is not there is one Can it run warning among the possible
// errors, which are not counted, so the launch does not ask about it. It has one press to ignore
// it until the Mod's files change; when an installed Mod that is not enabled has some of it,
// the row offers to enable that one instead of disabling the first. `archo problems` lists
// it and its details name each thing with its file (05 §5.2 "Broken references", 16 §2.4).
func TestRule05BrokenReferencesItem(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	e := testkit.New(t)
	b, err := os.ReadFile(filepath.Join(testkit.DotnetBin(), "xml", "Assembly-CSharp.dll"))
	if err != nil {
		t.Fatal(err)
	}
	e.WriteFile(filepath.Join(e.Game, "RimWorldWin64_Data", "Managed", "Assembly-CSharp.dll"), string(b))
	mods := filepath.Join(e.Game, "Mods")
	add := func(name, xml string) string {
		dir := filepath.Join(mods, name)
		e.WriteMod(dir, testkit.Mod{PackageID: "tester." + strings.ToLower(name), Name: name, Author: "Tester", Files: map[string]string{"Defs/D.xml": "<Defs>\n" + xml + "\n</Defs>"}})
		return dir
	}
	alone := add("Alone", `<ThingDef><defName>A</defName><hediff>NoFlu</hediff><thingClass>Gone.Thing</thingClass><gone>1</gone></ThingDef>
<ThingDef><defName>A2</defName><comps><li Class="Gone.Comp"/></comps></ThingDef>`)
	add("Child", `<ThingDef><defName>C</defName><hediff>FromBase</hediff><filth>NoFilth</filth></ThingDef>`)
	add("Base", `<HediffDef><defName>FromBase</defName></HediffDef>`)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.alone", "tester.child")
	e.AddEnv(false)
	e.MustRun("scan")
	check := func() {
		t.Helper()
		if _, err := e.App.EnsureAnalysis(nil); err != nil {
			t.Fatal(err)
		}
	}
	needs := func() map[string]view.Need {
		t.Helper()
		ps, err := e.App.Problems(false, nil)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]view.Need{}
		for _, it := range checkedNeeds(t, e.App, ps.State, ps).Items {
			if it.Kind == "def.refs-missing" {
				out[it.Title] = it
			}
		}
		return out
	}
	check()
	got := needs()
	a, c := got["Alone refers to things that are not there"], got["Child refers to things that are not there"]
	if len(got) != 2 || a.Status != view.StatusWarn || c.Status != view.StatusWarn || a.Counted || c.Counted || a.Section != view.SectionErrors {
		t.Fatalf("items %+v", got)
	}
	if a.Actions[0].Kind == view.ActDisable || a.Actions[1].Kind != view.ActDisable || c.Actions[0].Kind != view.ActEnable || c.Actions[0].Label != "Enable Base" || c.Why != "Base has some of them, but is not enabled." {
		t.Errorf("actions\n%+v\n%+v %q", a.Actions, c.Actions, c.Why)
	}
	var ignore *view.Action
	for i := range a.Actions {
		if a.Actions[i].Kind == view.ActIgnore {
			ignore = &a.Actions[i]
		}
	}
	if ignore == nil || ignore.Confirm != "" || len(ignore.Refs) != 1 {
		t.Fatalf("no one-press ignore: %+v", a.Actions)
	}
	if out := e.MustRun("problems"); !strings.Contains(out, "def.refs-missing") || !strings.Contains(out, "HediffDef NoFlu, class Gone.Thing") {
		t.Errorf("problems:\n%s", out)
	}
	if show := e.MustRun("problems", "show", ignore.Refs[0]); !strings.Contains(show, "Defs/D.xml:2: HediffDef NoFlu is not there: ThingDef A, hediff") {
		t.Errorf("details:\n%s", show)
	}
	// the window's details, in the player's words: each thing, what it is for, its file
	panel := func(ref string) *view.ProblemPanel {
		t.Helper()
		ps, err := e.App.Problems(false, nil)
		if err != nil {
			t.Fatal(err)
		}
		p, err := view.BuildProblemPanel(e.App, ps, ref)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	if p := panel(a.Actions[0].Problem); p.Title != a.Title || !slices.Equal(p.Affected, []string{"HediffDef NoFlu, used by ThingDef A", "C# class Gone.Thing, used by ThingDef A", "field gone of ThingDef, used by ThingDef A", "C# class Gone.Comp, so ThingDef A2 does not load"}) ||
		!slices.Equal(p.Locations, []string{"Defs/D.xml:2", "Defs/D.xml:2", "Defs/D.xml:2", "Defs/D.xml:3"}) || p.Evidence != nil || p.Primary || p.Actions[0].Kind != view.ActOpenURL {
		t.Errorf("panel %+v", p)
	}
	if p := panel(c.Actions[1].Problem); !p.Primary || p.Actions[0].Kind != view.ActEnable || p.Evidence != nil || p.Meaning != "Base has some of them, but is not enabled." {
		t.Errorf("panel %+v", p)
	}
	if _, err := view.Do(e.App, *ignore, 0); err != nil {
		t.Fatal(err)
	}
	if got := needs(); len(got) != 1 {
		t.Fatalf("after the ignore: %+v", got)
	}
	// enabling the Mod that has it leaves the rest of Child's row
	if _, err := view.Do(e.App, c.Actions[0], 0); err != nil {
		t.Fatal(err)
	}
	check()
	got = needs()
	if c := got["Child refers to things that are not there"]; len(got) != 1 || len(c.Actions) < 2 || c.Actions[1].Kind != view.ActDisable {
		t.Fatalf("after enabling Base: %+v", got)
	}
	// other files of the Mod end the ignore
	e.WriteFile(filepath.Join(alone, "Defs", "D.xml"), `<Defs><ThingDef><defName>A</defName><hediff>NoFlu2</hediff></ThingDef></Defs>`)
	e.Advance(time.Hour)
	e.MustRun("scan")
	check()
	if got := needs(); len(got) != 2 {
		t.Fatalf("after the files changed: %+v", got)
	}
}
