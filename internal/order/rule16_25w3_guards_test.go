package order

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/scan"
)

// 16 §2.5 (08 §1.3): the sort preview's why section lists each requirement the current order
// breaks with its strength, strong requirements first (order.Broken).
func TestRule1625W3BrokenStrongFirst(t *testing.T) {
	in := Input{Nodes: []Node{node("a.lib", scan.Decl{}), node("b.mod", scan.Decl{}), node("c.mod", scan.Decl{})}, GameMM: "1.6"}
	r := Result{Edges: []Edge{
		{From: 2, To: 1, C: Constraint{Kind: KindLoadAfter}},  // weak, listed first
		{From: 2, To: 0, C: Constraint{Kind: KindDependency}}, // strong
		{From: 0, To: 1, C: Constraint{Kind: KindDependency}}, // kept: not broken
	}}
	got := Broken(in, r)
	if len(got) != 2 {
		t.Fatalf("broken %+v, want 2", got)
	}
	if got[0].Strength != Strong || got[0].C.Kind != KindDependency || got[1].Strength != Weak {
		t.Fatalf("order %v %v, %v %v: want strong first", got[0].Strength, got[0].C.Kind, got[1].Strength, got[1].C.Kind)
	}
}
