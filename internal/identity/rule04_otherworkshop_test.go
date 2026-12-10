package identity

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// TestRule04OtherWorkshopItemIsAnotherMod: 04 §2.1 matching declarations. Two different
// valid Workshop IDs never match, even with the same packageId and identical content: two
// Workshop items are two Mods, never copies in one Lineage (R3 does not call it a move, R4
// does not infer a copy). A local copy that declares one of the IDs still joins that one.
func TestRule04OtherWorkshopItemIsAnotherMod(t *testing.T) {
	t.Parallel()
	set := rule04Set(10)
	old := rule04Obs("w", source.Workshop, "3491552121", "tester.legoff", set)
	old.WorkshopID = "3491552121"
	repl := rule04Obs("w", source.Workshop, "3852896621", "tester.legoff", set)
	repl.WorkshopID = "3852896621"
	local := rule04Obs("l", source.Local, "LegOff", "tester.legoff", set)
	local.WorkshopID = "3852896621"
	res := Reconcile(Input{Obs: []*scan.Observation{old, repl, local}, NewID: rule04IDs()})
	a, b, c := res.Assignments[0], res.Assignments[1], res.Assignments[2]
	if a.LineageID == b.LineageID || b.Rule != "R7" {
		t.Fatalf("the second Workshop item joined %s by %s; want a Lineage of its own", b.LineageID, b.Rule)
	}
	if c.Rule != "R4" || c.LineageID != b.LineageID {
		t.Fatalf("the local copy joined %s by %s; want the Lineage of Workshop 3852896621 by R4", c.LineageID, c.Rule)
	}
	// R3: the old item vanishes and the new one appears; not a move.
	known := []*Known{{ID: "old", LineageID: "Lold", SourceID: "w", Kind: source.Workshop, Rel: "3491552121", Status: Live,
		Snap: &Snap{Decl: scan.Decl{PackageID: "tester.legoff"}, WorkshopID: "3491552121"}}}
	res = Reconcile(Input{Obs: []*scan.Observation{repl}, Known: known, NewID: rule04IDs(),
		Semantic: func(*Known) scan.SemanticSet { return set }})
	if a := res.Assignments[0]; a.InstanceID == "old" || a.LineageID == "Lold" {
		t.Fatalf("Workshop 3852896621 took over %s (%s) by %s", a.InstanceID, a.LineageID, a.Rule)
	}
	if SameDecl("tester.legoff", "1", "tester.legoff", "2") || !SameDecl("tester.legoff", "1", "tester.legoff", "") || !SameDecl("tester.legoff", "1", "tester.legoff", "0") {
		t.Error("SameDecl: different valid Workshop IDs must not match; a blank or placeholder ID still matches by packageId")
	}
}
