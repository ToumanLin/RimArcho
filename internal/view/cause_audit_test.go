package view

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/analyze"
	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// GitHub #59 audit: a Can it run item whose finding can come from more than one cause says
// which one. Core missing from the list vs not installed; a rule set aside for the official
// order vs a cycle; code missing from another Mod vs from the game; a DLC vs a Workshop Mod
// (no Workshop action for a DLC); patches that need a Mod enabled for what they change vs
// that target it; a changed copy names the original; a known-bad entry gives the list's reason.
func TestItemsNameTheirCause(t *testing.T) {
	SetLang("en")
	e := testkit.New(t)
	e.AddWorkshop("5001", testkit.Mod{PackageID: "tester.a", Name: "Alpha"})
	e.AddWorkshop("5002", testkit.Mod{PackageID: "tester.b", Name: "Beta"})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.a", "tester.b")
	e.AddEnv(false)
	e.MustRun("scan")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	a, _ := st.Ix.ResolveOne("pkg:tester.a")
	b, _ := st.Ix.ResolveOne("pkg:tester.b")
	ia, ib := finding.Inst(a.ID), finding.Inst(b.ID)
	reason := func(r string) finding.Evidence {
		return finding.Evidence{Source: finding.Inferred, Text: "reason " + r}
	}
	prob := func(f *finding.Finding) *app.Problem { return &app.Problem{Finding: f, Ref: "p:" + f.Code + f.Key} }
	ps := &app.ProblemSet{List: []*app.Problem{
		prob(&finding.Finding{Code: app.CodeCoreMissing, Severity: finding.Error, Key: "ludeon.rimworld", Subjects: []string{"pkg:ludeon.rimworld"}}),
		prob(&finding.Finding{Code: "order.cycle", Severity: finding.Info, Key: "official:x", Subjects: []string{ia, ib}}),
		prob(&finding.Finding{Code: "dll.api-missing", Severity: finding.Warning, Key: "k1", Subjects: []string{ia, ib},
			Evidence: []finding.Evidence{{Source: finding.Inferred, Ref: ib, Text: "A.dll: type X is not in Assemblies of " + ib}}}),
		prob(&finding.Finding{Code: "dep.missing", Severity: finding.Error, Key: "ludeon.rimworld.royalty", Subjects: []string{ia, "pkg:ludeon.rimworld.royalty"},
			Claim: ia + " requires the Royalty DLC (pkg:ludeon.rimworld.royalty), which is not installed"}),
		prob(&finding.Finding{Code: "patch.no-match", Severity: finding.Warning, Key: "p1", Subjects: []string{ib, "pkg:tester.c"}, Evidence: []finding.Evidence{reason(analyze.ReasonFolderInactive)}}),
		prob(&finding.Finding{Code: "patch.no-match", Severity: finding.Warning, Key: "p2", Subjects: []string{ib, "pkg:tester.c"}, Evidence: []finding.Evidence{reason(analyze.ReasonFolderInactive)}}),
		prob(&finding.Finding{Code: "security.modified-copy", Severity: finding.Warning, Key: "modified-copy", Subjects: []string{ia, ib}}),
		prob(&finding.Finding{Code: "security.known-bad", Severity: finding.Error, Key: "known-bad", Subjects: []string{ib}, Claim: ib + " is on the known-bad list: steals Steam sessions"}),
	}}
	var texts []string
	for _, it := range BuildNeeds(e.App, st, ps).Items {
		texts = append(texts, it.Text+" | "+it.Title+" | "+it.Why)
		for _, act := range it.Actions {
			if strings.Contains(it.Text, "DLC") && (act.Kind == ActOpenURL || act.Kind == ActSubscribe) {
				t.Errorf("a DLC item offers the Workshop: %q %+v", it.Text, act)
			}
			if it.Text == "Core is not installed" && act.Kind == ActSort {
				t.Errorf("sorting cannot add a Core that is not installed")
			}
		}
	}
	all := strings.Join(texts, "\n")
	for _, want := range []string{
		"Core is not installed",
		"Sorting keeps Core and the DLCs first and sets aside a rule against that",
		"Alpha uses code that Beta does not have",
		"Alpha needs the Royalty DLC, which is not installed",
		"2 patches of Beta do not take effect without",
		"They change things that load only when",
		"Alpha is a changed copy of Beta",
		"(steals Steam sessions)",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in\n%s", want, all)
		}
	}
	for _, bad := range []string{"Core is not in the list", "Cycle of 2 mods", "2 mods in a cycle", "uses game code", "inactive · target"} {
		if strings.Contains(all, bad) {
			t.Errorf("%q: the other cause's words\n%s", bad, all)
		}
	}
}

// GitHub #59 audit: a list entry for a DLC that is not installed says DLC and offers no
// Workshop page, only taking it out of the list.
func TestMissingDLCEntryIsNoWorkshopMod(t *testing.T) {
	SetLang("en")
	e := testkit.New(t)
	e.AddWorkshop("5101", testkit.Mod{PackageID: "tester.a", Name: "Alpha"})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "ludeon.rimworld.royalty", "tester.a")
	e.AddEnv(false)
	e.MustRun("scan")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	var it *Need
	n := BuildNeeds(e.App, st, ps)
	for i := range n.Items {
		if n.Items[i].Kind == "entry.missing" {
			it = &n.Items[i]
		}
	}
	if it == nil || it.Text != "The list has the Royalty DLC, but it is not installed" || !strings.Contains(it.Why, "Steam, not the Workshop") {
		t.Fatalf("DLC entry: %+v", it)
	}
	for _, a := range it.Actions {
		if a.Kind == ActOpenURL || a.Kind == ActSubscribe {
			t.Errorf("a DLC entry offers the Workshop: %+v", a)
		}
	}
}
