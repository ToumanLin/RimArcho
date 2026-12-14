package view_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// One mod out of order, a cycle, a weak preference and an old log (16 §5): the order item
// is the host, the cycle is its line, and nothing else merges (the weak preference is a
// card of its own, GitHub #82).
// Items made after the problem loop once took the last problem's code (the cycle's), so
// the order item merged into itself and vanished from the page.
func TestNeedsSortMergeEndToEnd(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("2009463077", testkit.Mod{PackageID: "brrainz.harmony", Name: "Harmony"})
	gamma := testkit.Sample("tester.gamma", "Gamma")
	gamma.Deps = []string{"brrainz.harmony"}
	e.AddWorkshop("1001", gamma)
	e.AddWorkshop("1002", testkit.Sample("tester.user", "User"))
	after := func(pkg, name, other string) testkit.Mod {
		m := testkit.Sample(pkg, name)
		m.Files = map[string]string{"About/About.xml": strings.Replace(m.AboutXML(), "</ModMetaData>",
			"  <loadAfter><li>"+other+"</li></loadAfter>\n</ModMetaData>", 1)}
		return m
	}
	e.AddWorkshop("1003", after("tester.other", "Other", "tester.user"))
	e.AddWorkshop("1004", after("tester.cyca", "Cycle A", "tester.cycb"))
	e.AddWorkshop("1005", after("tester.cycb", "Cycle B", "tester.cyca"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.gamma", "brrainz.harmony", "tester.other", "tester.user", "tester.cyca", "tester.cycb")
	e.WriteFile(filepath.Join(e.UserData, "Player.log"), "Mono path[0] = 'x'\nRimWorld 1.6.4633 rev1261\n\n"+
		"Could not resolve cross-reference: No Verse.ThingDef named Lib_Gun found to give to Verse.ThingDefCountClass Verse.ThingDefCountClass\n")
	e.AddEnv(false)
	e.MustRun("scan")
	b, err := view.BuildBoard(e.App)
	if err != nil {
		t.Fatal(err)
	}
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	n := checkedNeeds(t, e.App, b.St, ps)
	var host *view.Need
	for i := range n.Items {
		it := &n.Items[i]
		if it.Kind == "order.violated" && it.Counted {
			if host != nil {
				t.Fatalf("two order items: %+v %+v", host, it)
			}
			host = it
		}
	}
	if host == nil || host.Into != "" || !strings.Contains(host.Text, "Gamma") || host.Section > view.SectionBefore {
		t.Fatalf("order item: %+v in %+v", host, n.Items)
	}
	if len(host.Also) != 1 || !strings.Contains(host.Also[0], "Cycle of 2 mods") {
		t.Fatalf("also: %q", host.Also)
	}
	merged := 0
	for _, it := range n.Items {
		if it.Into == "" {
			continue
		}
		merged++
		if it.Into != host.ID || (it.Kind != "order.violated" && it.Kind != "order.cycle") {
			t.Errorf("merged by mistake: %+v", it)
		}
	}
	if merged != 1 {
		t.Errorf("merged %d items, want the cycle (the weak preferences are a card of their own, GitHub #82): %+v", merged, n.Items)
	}
}

// GitHub #82 (16 §5, 08 §1.3): the weaker order preferences are a card of their own on Can it
// run, never a line of the sort item, and its Details (as a weak-only sort's "show which")
// takes each one: "X should load after Y" with its Mods linked, who asks for it, why it is
// weaker, whether the sort meets it, and what making it the player's rule would make the
// sort give up; that button adds it as an "after" rule, after which it is strong (warned).
func TestRule16WeakOrderPreferencesCanBeRaised(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("2009463077", testkit.Mod{PackageID: "brrainz.harmony", Name: "Harmony"})
	gamma := testkit.Sample("tester.gamma", "Gamma")
	gamma.Deps = []string{"brrainz.harmony"}
	e.AddWorkshop("1001", gamma)
	e.AddWorkshop("1002", testkit.Sample("tester.user", "User"))
	loadAfter := func(m testkit.Mod, other string) testkit.Mod {
		m.Files = map[string]string{"About/About.xml": strings.Replace(m.AboutXML(), "</ModMetaData>",
			"  <loadAfter><li>"+other+"</li></loadAfter>\n</ModMetaData>", 1)}
		return m
	}
	e.AddWorkshop("1003", loadAfter(testkit.Sample("tester.other", "Other"), "tester.user"))
	// Loop asks to load after Base, which depends on it: the sort gives the loadAfter up
	base := testkit.Sample("tester.base", "Base")
	base.Deps = []string{"tester.loop"}
	e.AddWorkshop("1004", base)
	e.AddWorkshop("1005", loadAfter(testkit.Sample("tester.loop", "Loop"), "tester.base"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.gamma", "brrainz.harmony", "tester.other", "tester.user", "tester.loop", "tester.base")
	e.AddEnv(false)
	e.MustRun("scan")
	b, err := view.BuildBoard(e.App)
	if err != nil {
		t.Fatal(err)
	}
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	var weak *view.Need
	n := checkedNeeds(t, e.App, b.St, ps)
	for i, it := range n.Items {
		if it.Kind == "order.violated" && it.Counted && strings.Contains(strings.Join(it.Also, "|"), "weaker") {
			t.Fatalf("the weak ones are a line of the sort item: %+v", it.Also)
		}
		if it.Kind == "order.violated" && !it.Counted {
			weak = &n.Items[i]
		}
	}
	if weak == nil || weak.Into != "" || weak.Section != view.SectionHint {
		t.Fatalf("weak card: %+v", weak)
	}
	i := slices.IndexFunc(weak.Actions, func(a view.Action) bool { return a.Kind == view.ActWeakRules })
	if i < 0 || !slices.Contains(weak.Actions[i].Refs, "tester.user>tester.other") {
		t.Fatalf("details: %+v", weak.Actions)
	}
	p, err := view.WeakRules(e.App, []string{"tester.user>tester.other", "tester.base>tester.loop"})
	if err != nil || len(p.Rules) != 2 {
		t.Fatalf("rules: %+v %v", p, err)
	}
	plain, loop := p.Rules[0], p.Rules[1]
	names := map[string]string{}
	for _, c := range plain.Content {
		if c.ID != "" {
			names[c.Text] = c.ID
		}
	}
	if plain.Text != "Other should load after User" || names["Other"] == "" || names["User"] == "" ||
		!strings.Contains(plain.Source, "Other") || !strings.Contains(plain.Source, "loadAfter") || plain.Why == "" ||
		!plain.Met || len(plain.Breaks) != 0 || plain.Raise == nil || plain.Raise.Kind != view.ActRaiseRule {
		t.Fatalf("plain: %+v", plain)
	}
	if loop.Met || len(loop.Breaks) != 1 || !strings.Contains(loop.Breaks[0], "Base should load after Loop") ||
		!strings.Contains(loop.Breaks[0], "dependency") || len(loop.BreaksContent) != 1 {
		t.Fatalf("loop: %+v", loop)
	}

	// Making it the player's rule: stored as "after", then strong (counted, warned)
	if _, err := view.Do(e.App, *plain.Raise, 0); err != nil {
		t.Fatal(err)
	}
	if out := e.MustRun("rule", "list"); !strings.Contains(out, "after") {
		t.Fatalf("rule list: %s", out)
	}
	if p, _ = view.WeakRules(e.App, []string{"tester.user>tester.other"}); len(p.Rules) != 1 || !p.Rules[0].Raised || p.Rules[0].Raise != nil {
		t.Fatalf("the panel after raising: %+v", p.Rules)
	}
	ps, err = e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	warned := false
	for _, q := range ps.List {
		if q.Code == "order.violated" && q.Key == "tester.user>tester.other" && q.Severity == finding.Warning {
			warned = true
		}
	}
	if !warned {
		t.Error("the raised rule is not warned about")
	}
	b, _ = view.BuildBoard(e.App)
	for _, it := range checkedNeeds(t, e.App, b.St, ps).Items {
		if it.Kind == "order.violated" && !it.Counted && strings.Contains(strings.Join(it.Parts, "|"), "Other should load after User") {
			t.Errorf("the raised pair is still counted as weaker: %+v", it.Parts)
		}
	}

	// a weak-only sort names its keys for the same panel
	e.MustRun("rule", "remove", "r:1")
	e.MustRun("sort")
	e.MustRun("move", "pkg:tester.other", "--to", "3")
	o := view.Run(e.App, view.ListSort)
	if o.Refused != nil || o.Weak == nil || !slices.Contains(o.Weak.Keys, "tester.user>tester.other") || o.Weak.Line != o.Text {
		t.Fatalf("weak sort: %+v", o)
	}
	if p, _ = view.WeakRules(e.App, o.Weak.Keys); len(p.Rules) == 0 || p.Rules[0].Text != "Other should load after User" || !p.Rules[0].Met {
		t.Fatalf("after the sort: %+v", p)
	}
}
