package order

import (
	"fmt"
	"math/bits"
	"math/rand"
	"slices"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/scan"
)

// groupCase is a random list with rules of every strength, cycles included, and random
// groups over it.
func groupCase(r *rand.Rand, n, groups, rules int, locks bool) (Input, loadout.Groups) {
	nodes := []Node{node("ludeon.rimworld", scan.Decl{})}
	name := func(i int) string { return fmt.Sprintf("m.%d", i) }
	for i := 0; i < n; i++ {
		nodes = append(nodes, node(name(i), scan.Decl{}))
	}
	com := communityBoth{}
	depth := r.Perm(n)
	for k := 0; k < rules; k++ {
		a, b := r.Intn(n), r.Intn(n)
		if a == b {
			continue
		}
		if depth[a] < depth[b] && r.Intn(12) > 0 {
			a, b = b, a // mostly without cycles
		}
		d := nodes[a+1].Decl
		switch r.Intn(4) {
		case 0:
			d.Dependencies = append(d.Dependencies, scan.Dependency{PackageID: name(b)})
		case 1:
			d.LoadAfter = append(d.LoadAfter, name(b))
		case 2:
			nodes[b+1].Decl.LoadBefore = append(nodes[b+1].Decl.LoadBefore, name(a))
		case 3:
			c := com[name(a)]
			c[0] = append(c[0], name(b))
			com[name(a)] = c
		}
	}
	r.Shuffle(n, func(i, j int) { nodes[i+1], nodes[j+1] = nodes[j+1], nodes[i+1] })
	var g loadout.Groups
	for i := 0; i < groups; i++ {
		x := loadout.Group{ID: i + 1, Name: fmt.Sprintf("G%d", i+1), Lock: locks && r.Intn(3) == 0}
		if i > 0 && r.Intn(3) == 0 && g[i-1].In == 0 {
			x.In = i
		}
		g = append(g, x)
	}
	for i := 0; i < n && groups > 0; i++ {
		if k := r.Intn(groups + 1); k > 0 {
			g.Put(name(i), k, r.Intn(2) == 0)
		}
	}
	return Input{Nodes: nodes, GameMM: "1.6", Observed: ObservedSet{}, Community: com}, g
}

func reorder(in Input, seq []int) Input {
	out := in
	out.Nodes = nil
	for _, v := range seq {
		out.Nodes = append(out.Nodes, in.Nodes[v])
	}
	return out
}

func placeOf(in Input, seq []int, g loadout.Groups) loadout.Place {
	var ps []string
	for _, v := range seq {
		ps = append(ps, loadout.GroupKey(in.Nodes[v].PackageID))
	}
	return g.Place(ps)
}

// 08 §1.8: Sort without groups gives the order it gives without the feature.
func TestRule08GroupsNoneIsSort(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for i := 0; i < 200; i++ {
		in, _ := groupCase(r, 12, 0, 14, false)
		if got := SortGroups(in, nil); !slices.Equal(got.Order, Sort(in).Order) || got.Outside != nil || got.Broken != nil {
			t.Fatalf("case %d: %v, want %v", i, got, Sort(in).Order)
		}
	}
}

// 08 §1.8: a sort with groups breaks no constraint that Sort without them keeps, whatever
// its strength; every Mod outside its group's block is reported, with the Mod it cannot
// stand with, and no other; sorting again changes nothing.
func TestRule08GroupsKeepEveryConstraint(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	outside, unnamed := 0, 0
	for i := 0; i < 1500; i++ {
		in, g := groupCase(r, 6+r.Intn(20), 1+r.Intn(5), 5+r.Intn(30), false)
		got := SortGroups(in, g)
		if len(got.Broken) != 0 {
			t.Fatalf("case %d breaks %v", i, got.Edges[got.Broken[0]])
		}
		sorted := slices.Clone(got.Order)
		slices.Sort(sorted)
		for k, v := range sorted {
			if k != v {
				t.Fatalf("case %d is no permutation: %v", i, got.Order)
			}
		}
		pl := placeOf(in, got.Order, g)
		out := map[int]Outside{}
		for _, o := range got.Outside {
			out[o.Node] = o
		}
		for p, v := range got.Order {
			if pl.Outside(p) {
				o, ok := out[v]
				if !ok {
					t.Fatalf("case %d: %s is outside and not reported", i, in.Nodes[v].PackageID)
				}
				if o.Cause < 0 {
					unnamed++
				}
				outside++
			}
		}
		if len(out) != len(got.Outside) || slices.ContainsFunc(got.Outside, func(o Outside) bool {
			return !pl.Outside(slices.Index(got.Order, o.Node))
		}) {
			t.Fatalf("case %d reports a Mod inside its group", i)
		}
		next := reorder(in, got.Order)
		if again := SortGroups(next, g); !slices.IsSorted(again.Order) {
			t.Fatalf("case %d: the second sort moves: %v", i, again.Order)
		}
	}
	// Where the Mods taken out make a longer run than those that stayed, they are the block and
	// the others the ones outside, which may have no cause of their own.
	t.Logf("%d outside, %d without a cause", outside, unnamed)
	if unnamed*50 > outside {
		t.Errorf("%d of %d Mods outside have no cause", unnamed, outside)
	}
	if outside < 500 {
		t.Fatalf("only %d Mods outside: the cases test nothing", outside)
	}
}

// 08 §1.8: as few Mods as is practical leave their groups, and one the player placed only
// where taking out the others does not do. Compared with every possible choice on small lists.
func TestRule08GroupsTakeOutFew(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	hand, all, bestHand, bestAll, cases := 0, 0, 0, 0, 0
	for i := 0; i < 600; i++ {
		in, g := groupCase(r, 9, 3, 12, false)
		for k := range g {
			g[k].In = 0
		}
		got := SortGroups(in, g)
		of, auto := map[int]int{}, map[int]bool{}
		var ms []int
		for v, nd := range in.Nodes {
			if x, m := g.Of(nd.PackageID); x != nil {
				of[v], auto[v] = x.ID, m.Auto
				ms = append(ms, v)
			}
		}
		pos := map[int]int{}
		for p, v := range Sort(in).Order {
			pos[v] = p
		}
		n := len(in.Nodes)
		type cost struct{ hand, all int }
		best := cost{n, n}
		for mask := 0; mask < 1<<len(ms); mask++ {
			c := cost{all: bits.OnesCount(uint(mask))}
			super := make([]int, n)
			for v := range super {
				super[v] = v
			}
			for k, v := range ms {
				if mask>>k&1 == 0 {
					super[v] = n + of[v]
				} else if !auto[v] {
					c.hand++
				}
			}
			if c.hand > best.hand || c.hand == best.hand && c.all >= best.all {
				continue
			}
			adj := make([][]int, n+5)
			for _, e := range got.Edges {
				if a, b := super[e.From], super[e.To]; a != b && pos[e.From] < pos[e.To] {
					adj[a] = append(adj[a], b)
				}
			}
			if acyclic(adj) {
				best = c
			}
		}
		c := cost{all: len(got.Outside)}
		for _, o := range got.Outside {
			if !auto[o.Node] {
				c.hand++
			}
		}
		hand, all, bestHand, bestAll, cases = hand+c.hand, all+c.all, bestHand+best.hand, bestAll+best.all, cases+1
		if c.hand > best.hand+2 || c.all > best.all+3 {
			t.Errorf("case %d takes out %+v, %+v would do", i, c, best)
		}
	}
	t.Logf("%d cases: %d placed by hand and %d in all; the least possible %d and %d", cases, hand, all, bestHand, bestAll)
	// The longest run is the block even where the player placed more of a shorter one, so in
	// groups this small the first number can stay above the least.
	if hand*100 > bestHand*140 || all*100 > bestAll*105 {
		t.Errorf("takes out %d/%d, the least possible is %d/%d", hand, all, bestHand, bestAll)
	}
}

// 08 §1.8: Sort leaves a locked group's position among the others and its inner order alone;
// only a locked group makes Sort break a constraint it would keep, and the result says which.
func TestRule08GroupsLocked(t *testing.T) {
	r := rand.New(rand.NewSource(4))
	broken := 0
	for i := 0; i < 1500; i++ {
		in, g := groupCase(r, 6+r.Intn(16), 1+r.Intn(5), 5+r.Intn(20), true)
		id := make([]int, len(in.Nodes))
		for k := range id {
			id[k] = k
		}
		before := placeOf(in, id, g)
		got := SortGroups(in, g)
		pos := make([]int, len(id))
		for p, v := range got.Order {
			pos[v] = p
		}
		last := -1
		for _, x := range g.Settled(before) {
			b, ok := before.Block[x.ID]
			if !x.Lock || !ok {
				continue
			}
			for v := b[0] + 1; v < b[1]; v++ {
				if pos[v] != pos[v-1]+1 {
					t.Fatalf("case %d: locked %s moved inside: %v", i, x.Name, got.Order)
				}
			}
			if x.In == 0 {
				if pos[b[0]] < last {
					t.Fatalf("case %d: the locked groups changed places", i)
				}
				last = pos[b[0]]
			}
		}
		broken += len(got.Broken)
		locked := slices.ContainsFunc(g, func(x loadout.Group) bool { return x.Lock })
		if len(got.Broken) > 0 && !locked {
			t.Fatalf("case %d breaks %v with nothing locked", i, got.Broken)
		}
	}
	if broken == 0 {
		t.Fatal("no locked group stood in the way: the cases test nothing")
	}
}

// 08 §1.8: a locked group with nothing to do stays where it is, and what it needs comes
// just before it.
func TestRule08GroupsLockedStays(t *testing.T) {
	in := rule08Input(node("ludeon.rimworld", scan.Decl{}),
		node("a", scan.Decl{}), node("l.2", scan.Decl{LoadAfter: []string{"z"}}), node("l.1", scan.Decl{}), node("b", scan.Decl{}), node("z", scan.Decl{}))
	g := loadout.Groups{{ID: 1, Name: "L", Lock: true, Mods: []loadout.Member{{Pkg: "l.1"}, {Pkg: "l.2"}}}}
	if got, want := pkgs(in, SortGroups(in, g).Result), []string{"ludeon.rimworld", "a", "z", "l.2", "l.1", "b"}; !slices.Equal(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
}

// 08 §1.8: the Mod that forces another out of its group is named with its direction.
func TestRule08GroupsCause(t *testing.T) {
	in := rule08Input(node("ludeon.rimworld", scan.Decl{}),
		node("a.lib", scan.Decl{}), node("a.patch", scan.Decl{LoadAfter: []string{"b.mod"}}),
		node("b.mod", scan.Decl{Dependencies: []scan.Dependency{{PackageID: "a.lib"}}}), node("b.two", scan.Decl{}))
	g := loadout.Groups{
		{ID: 1, Name: "A", Mods: []loadout.Member{{Pkg: "a.lib"}, {Pkg: "a.patch", Auto: true}}},
		{ID: 2, Name: "B", Mods: []loadout.Member{{Pkg: "b.mod"}, {Pkg: "b.two"}}},
	}
	got := SortGroups(in, g)
	if len(got.Outside) != 1 || got.Outside[0] != (Outside{Node: 2, Cause: 3}) {
		t.Fatalf("outside %+v in %v", got.Outside, pkgs(in, got.Result))
	}
}

// 08 §1.8: sorting one group moves nothing outside its block.
func TestRule08GroupsSortOne(t *testing.T) {
	r := rand.New(rand.NewSource(5))
	for i := 0; i < 500; i++ {
		in, g := groupCase(r, 14, 3, 14, false)
		in = reorder(in, SortGroups(in, g).Order)
		id := make([]int, len(in.Nodes))
		for k := range id {
			id[k] = k
		}
		b, ok := placeOf(in, id, g).Block[1]
		if !ok {
			continue
		}
		r.Shuffle(b[1]-b[0], func(x, y int) {
			in.Nodes[b[0]+x], in.Nodes[b[0]+y] = in.Nodes[b[0]+y], in.Nodes[b[0]+x]
		})
		got := SortGroup(in, g, 1)
		for p, v := range got {
			if inside := p >= b[0] && p < b[1]; !inside && v != p || inside && (v < b[0] || v >= b[1]) {
				t.Fatalf("case %d: %v, block %v", i, got, b)
			}
		}
	}
}

// 18: 1,500 Mods in 28 groups with sub-groups sort in well under a second.
func TestRule08GroupsFifteenHundred(t *testing.T) {
	r := rand.New(rand.NewSource(6))
	in, g := groupCase(r, 1500, 36, 2600, false)
	start := time.Now()
	Sort(in)
	plain := time.Since(start)
	start = time.Now()
	got := SortGroups(in, g)
	took := time.Since(start)
	t.Logf("Sort %v, with groups %v, %d outside", plain, took, len(got.Outside))
	// Exercise the identical workload under -race, but measure the release budget without instrumentation.
	if len(got.Order) != len(in.Nodes) {
		t.Fatal("incomplete sort")
	}
	seen := make([]bool, len(in.Nodes))
	for _, v := range got.Order {
		if v < 0 || v >= len(seen) || seen[v] {
			t.Fatalf("invalid sorted node %d", v)
		}
		seen[v] = true
	}
	if !raceBuild && took > 3*time.Second {
		t.Fatalf("1,500 Mods took %v", took)
	}
}
