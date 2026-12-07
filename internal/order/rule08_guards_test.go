package order

// Guards for 08 §1 rules that had no test of their own (docs/prune/rules/08.tsv).

import (
	"slices"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/scan"
)

// rule08Input is a sort input with no corpus judgments, so only the constraint kinds decide.
func rule08Input(nodes ...Node) Input {
	return Input{Nodes: nodes, GameMM: "1.6", Observed: ObservedSet{}}
}

// 08 §1.1: official order is Core, Royalty, Ideology, Biotech, Anomaly, Odyssey; an unknown
// ludeon.rimworld.* package follows the known DLC; every other Mod follows all official content.
func TestRule08OfficialOrderAndUnknownDLC(t *testing.T) {
	in := rule08Input(
		node("a.mod", scan.Decl{}),
		node("ludeon.rimworld.odyssey", scan.Decl{}),
		node("ludeon.rimworld.zfuture", scan.Decl{}),
		node("ludeon.rimworld.anomaly", scan.Decl{}),
		node("ludeon.rimworld", scan.Decl{}),
		node("ludeon.rimworld.ideology", scan.Decl{}),
		node("ludeon.rimworld.royalty", scan.Decl{}),
		node("ludeon.rimworld.biotech", scan.Decl{}),
	)
	want := []string{"ludeon.rimworld", "ludeon.rimworld.royalty", "ludeon.rimworld.ideology", "ludeon.rimworld.biotech",
		"ludeon.rimworld.anomaly", "ludeon.rimworld.odyssey", "ludeon.rimworld.zfuture", "a.mod"}
	if got := pkgs(in, Sort(in)); !slices.Equal(got, want) {
		t.Fatalf("order %v, want %v", got, want)
	}
}

// 08 §1.1: ByVersion declarations count only for the current game's major.minor.
func TestRule08ByVersionSelectsCurrentGame(t *testing.T) {
	in := rule08Input(
		node("ludeon.rimworld", scan.Decl{}),
		node("x.mod", scan.Decl{
			LoadAfterByVersion:    map[string][]string{"v1.6": {"y.mod"}, "v1.5": {"z.mod"}},
			DependenciesByVersion: map[string][]scan.Dependency{"v1.6": {{PackageID: "w.mod"}}, "v1.5": {{PackageID: "z.mod"}}},
		}),
		node("w.mod", scan.Decl{}),
		node("y.mod", scan.Decl{}),
		node("z.mod", scan.Decl{}),
	)
	want := []string{"ludeon.rimworld", "w.mod", "y.mod", "x.mod", "z.mod"}
	if got := pkgs(in, Sort(in)); !slices.Equal(got, want) {
		t.Fatalf("1.6: %v, want %v", got, want)
	}
	in.GameMM = "1.5"
	want = []string{"ludeon.rimworld", "w.mod", "y.mod", "z.mod", "x.mod"}
	if got := pkgs(in, Sort(in)); !slices.Equal(got, want) {
		t.Fatalf("1.5: %v, want %v", got, want)
	}
}

// 08 §1.1 exemption: a Mod that declares forceLoadBefore (or loadBefore by version) an
// official package is exempt from "official first" and keeps its place before Core.
func TestRule08ExemptFromOfficialFirst(t *testing.T) {
	for _, d := range []scan.Decl{
		{ForceLoadBefore: []string{"Ludeon.RimWorld"}},
		{LoadBeforeByVersion: map[string][]string{"v1.6": {"Ludeon.RimWorld"}}},
	} {
		in := rule08Input(node("early.mod", d), node("ludeon.rimworld", scan.Decl{}), node("a.mod", scan.Decl{}))
		r := Sort(in)
		if got := pkgs(in, r); !slices.Equal(got, []string{"early.mod", "ludeon.rimworld", "a.mod"}) || len(r.Dropped) != 0 || len(r.Cycles) != 0 {
			t.Fatalf("%+v: order %v dropped %+v cycles %+v", d, got, r.Dropped, r.Cycles)
		}
	}
}

// 08 §1.1: missing entries are nodes: other Mods' declarations naming them, and official
// first, still apply.
func TestRule08MissingEntriesAreNodes(t *testing.T) {
	in := rule08Input(
		Node{PackageID: "gone.mod"}, // a missing entry: no Instance, no declarations
		node("ludeon.rimworld", scan.Decl{}),
		node("a.mod", scan.Decl{}),
		node("x.mod", scan.Decl{LoadBefore: []string{"gone.mod"}}),
	)
	if got := pkgs(in, Sort(in)); !slices.Equal(got, []string{"ludeon.rimworld", "a.mod", "x.mod", "gone.mod"}) {
		t.Fatalf("order %v", got)
	}
}

// 08 §1.2 step 3, §2.1: user rules are the strongest constraint and are never suggested for
// an ignore; `incompatible` adds no sorting edge.
func TestRule08UserRulesHoldAndAreNeverSuggested(t *testing.T) {
	// a depends on b, the user wants a before b: the dependency gives way.
	in := rule08Input(
		node("b.mod", scan.Decl{}),
		node("a.mod", scan.Decl{Dependencies: []scan.Dependency{{PackageID: "b.mod"}}}),
	)
	in.Rules = []Rule{{ID: 1, Kind: RuleBefore, A: "L-a.mod", B: "L-b.mod"}}
	r := Sort(in)
	if got := pkgs(in, r); !slices.Equal(got, []string{"a.mod", "b.mod"}) || len(r.Cycles) != 1 {
		t.Fatalf("order %v cycles %+v", got, r.Cycles)
	}
	cy := r.Cycles[0]
	if len(cy.Broken) != 1 || cy.Edges[cy.Broken[0]].C.Kind != KindDependency || cy.Edges[cy.Suggest].C.Kind != KindDependency {
		t.Fatalf("broken %v suggest %d edges %+v", cy.Broken, cy.Suggest, cy.Edges)
	}
	// A cycle of user rules alone has nothing to suggest.
	in = rule08Input(node("a.mod", scan.Decl{}), node("b.mod", scan.Decl{}))
	in.Rules = []Rule{{ID: 1, Kind: RuleAfter, A: "L-a.mod", B: "L-b.mod"}, {ID: 2, Kind: RuleAfter, A: "L-b.mod", B: "L-a.mod"}}
	if r = Sort(in); len(r.Cycles) != 1 || r.Cycles[0].Suggest != -1 {
		t.Fatalf("user-only cycle: %+v", r.Cycles)
	}
	// incompatible: findings only.
	in = rule08Input(node("a.mod", scan.Decl{}), node("b.mod", scan.Decl{}))
	in.Rules = []Rule{{ID: 1, Kind: RuleIncompatible, A: "L-a.mod", B: "L-b.mod"}}
	if r = Sort(in); len(r.Edges) != 0 {
		t.Fatalf("incompatible made edges %+v", r.Edges)
	}
}

// 08 §1.2 step 3 abandonment order: within equal strength, `force*` gives way before a
// dependency, even when the current list keeps the force rule; force* is strong (§1.3).
func TestRule08ForceLoadGivesBeforeDependency(t *testing.T) {
	in := rule08Input(
		node("b.mod", scan.Decl{Dependencies: []scan.Dependency{{PackageID: "a.mod"}}}),
		node("a.mod", scan.Decl{ForceLoadAfter: []string{"b.mod"}}),
	)
	r := Sort(in)
	if len(r.Cycles) != 1 {
		t.Fatalf("cycles %+v", r.Cycles)
	}
	cy := r.Cycles[0]
	if len(cy.Broken) != 1 || cy.Edges[cy.Broken[0]].C.Kind != KindForceAft {
		t.Fatalf("broken %+v", cy.Broken)
	}
	if got := pkgs(in, r); !slices.Equal(got, []string{"a.mod", "b.mod"}) {
		t.Fatalf("order %v", got)
	}
	for _, e := range cy.Edges {
		if a := Assess(in, e); a.Strength != Strong {
			t.Fatalf("%s is %v, want strong", e.C.Kind, a.Strength)
		}
	}
}

// 08 §1.7: a translation pack goes right after the last Mod it translates; its edge is the
// weakest, left out when it would close a cycle, so it never moves a Mod against a
// declaration and is never a cycle.
func TestRule08TranslationPackAfterItsMods(t *testing.T) {
	in := rule08Input(
		node("ludeon.rimworld", scan.Decl{}),
		node("m.one", scan.Decl{}),
		node("other.mod", scan.Decl{}),
		node("m.two", scan.Decl{}),
		node("tail.mod", scan.Decl{}),
		node("pack.zh", scan.Decl{}),
	)
	in.Translations = map[int][]int{5: {1, 3}}
	if got := pkgs(in, Sort(in)); !slices.Equal(got, []string{"ludeon.rimworld", "m.one", "other.mod", "m.two", "pack.zh", "tail.mod"}) {
		t.Fatalf("order %v", got)
	}
	// The pack declares loadBefore its Mod: the translation edge is left out, no cycle.
	in.Nodes[5] = node("pack.zh", scan.Decl{LoadBefore: []string{"m.two"}})
	r := Sort(in)
	if len(r.Cycles) != 0 {
		t.Fatalf("translation made a cycle: %+v", r.Cycles)
	}
	got := pkgs(in, r)
	if slices.Index(got, "pack.zh") > slices.Index(got, "m.two") {
		t.Fatalf("translation moved the pack against its declaration: %v", got)
	}
	for _, e := range r.Edges {
		if e.C.Kind == KindTranslation && in.Nodes[e.From].PackageID == "m.two" {
			t.Fatalf("edge kept: %+v", e)
		}
	}
}
