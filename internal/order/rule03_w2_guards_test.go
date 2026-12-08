package order

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/scan"
)

// 03 §2 item 6: a user rule applies only when both Mods are enabled (both are nodes of the
// list being sorted); a rule naming a Mod the list lacks constrains nothing.
func TestRule03UserRuleNeedsBothEnabled(t *testing.T) {
	t.Parallel()
	rules := []Rule{
		{ID: 1, Kind: RuleAfter, A: "L-a.mod", B: "L-b.mod"},
		{ID: 2, Kind: RuleBefore, A: "L-a.mod", B: "L-b.mod"},
		{ID: 3, Kind: RuleAttach, A: "L-a.mod", B: "L-b.mod"},
	}
	both := Input{Nodes: []Node{node("a.mod", scan.Decl{}), node("b.mod", scan.Decl{})}, GameMM: "1.6", Observed: ObservedSet{}, Rules: rules[:1]}
	if r := Sort(both); len(r.Edges) != 1 || r.Edges[0].C.Kind != KindUser {
		t.Fatalf("both enabled: edges %+v, want the user rule", r.Edges)
	}
	for _, nodes := range [][]Node{{node("a.mod", scan.Decl{})}, {node("b.mod", scan.Decl{})}} {
		in := Input{Nodes: nodes, GameMM: "1.6", Observed: ObservedSet{}, Rules: rules}
		r := Sort(in)
		if len(r.Edges) != 0 || len(r.Cycles) != 0 || len(r.Order) != 1 {
			t.Fatalf("one Mod enabled (%s): edges %+v cycles %+v", nodes[0].PackageID, r.Edges, r.Cycles)
		}
	}
}
