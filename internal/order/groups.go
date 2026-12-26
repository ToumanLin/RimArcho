package order

import (
	"cmp"
	"math/bits"
	"slices"

	"github.com/ToumanLin/RimArcho/internal/loadout"
)

// Sorting a list with groups (GitHub #98; docs/design/2026-12-26_list-groups.md): today's
// Sort says which constraints hold; the groups are then kept together under those, taking
// out as few Mods as is practical.

// Outside is why a Mod was put outside its group: Cause is the node it has to load Before,
// or else after, which the group cannot do with it inside. Cause is -1 when only a locked
// group stands between.
type Outside struct {
	Node, Cause int
	Before      bool
}

// GroupResult is SortGroups' answer: Result.Order is the grouped order; everything else in
// Result is today's Sort's.
type GroupResult struct {
	Result
	Outside []Outside
	// Broken: indices into Result.Edges that today's Sort keeps and this order does not. Only a
	// locked group makes any.
	Broken []int
}

// SortGroups is Sort keeping each group together; without groups it is Sort.
func SortGroups(in Input, g loadout.Groups) GroupResult {
	out := GroupResult{Result: Sort(in)}
	if len(g) == 0 {
		return out
	}
	s := newGroupSorter(in, g, out.Result)
	// Placing one part changes where the others stand, which decides between equals; the
	// passes after the first let the answer settle, so sorting a sorted list changes nothing.
	at := make([]int, len(in.Nodes))
	for i := range at {
		at[i] = i
	}
	for pass := 0; pass < 6; pass++ {
		next := s.pass(at)
		if slices.Equal(next, at) && pass > 0 {
			break
		}
		at = next
	}
	pos := make([]int, len(at))
	for p, v := range at {
		pos[v] = p
	}
	for k, e := range out.Edges {
		if s.pos0[e.From] < s.pos0[e.To] && pos[e.From] > pos[e.To] {
			out.Broken = append(out.Broken, k)
		}
	}
	out.Order, out.Outside = at, s.explain(at)
	return out
}

// SortGroup sorts one group's block and nothing else: the entries in its block, by today's
// rules and with its sub-groups kept together, in the places the block has.
func SortGroup(in Input, g loadout.Groups, id int) []int {
	pkgs := make([]string, len(in.Nodes))
	seq := make([]int, len(in.Nodes))
	for i, nd := range in.Nodes {
		pkgs[i], seq[i] = loadout.GroupKey(nd.PackageID), i
	}
	b, ok := g.Place(pkgs).Block[id]
	if !ok {
		return seq
	}
	// The block alone is a list of its own: the group is gone from it, its sub-groups are
	// its groups.
	sub := in
	sub.Nodes = slices.Clone(in.Nodes[b[0]:b[1]])
	sub.Translations = map[int][]int{}
	for p, ts := range in.Translations {
		for _, t := range ts {
			if p >= b[0] && p < b[1] && t >= b[0] && t < b[1] {
				sub.Translations[p-b[0]] = append(sub.Translations[p-b[0]], t-b[0])
			}
		}
	}
	var gs loadout.Groups
	for _, x := range g {
		if x.In == id {
			x.In = 0
			gs = append(gs, x)
		}
	}
	for i, v := range SortGroups(sub, gs).Order {
		seq[b[0]+i] = b[0] + v
	}
	return seq
}

type groupSorter struct {
	in     Input
	g      loadout.Groups
	of     []int  // per node: its group, 0 none
	auto   []bool // per node: placed by Group by topic
	parent map[int]int
	locked map[int]bool
	edges  []Edge // the constraints today's Sort keeps
	pos0   []int  // today's Sort's place of each node
	tier   []Tier
	attach map[int][]int
	// held: per node, the locked group whose block it is in; kept through every pass
	held []int
}

func newGroupSorter(in Input, g loadout.Groups, base Result) *groupSorter {
	n := len(in.Nodes)
	s := &groupSorter{in: in, g: g, of: make([]int, n), auto: make([]bool, n), parent: map[int]int{}, locked: map[int]bool{}, pos0: make([]int, n)}
	for i, nd := range in.Nodes {
		if officialRank(nd.PackageID) >= 0 {
			continue // Core and the DLCs are in no group
		}
		if x, m := g.Of(nd.PackageID); x != nil {
			s.of[i], s.auto[i] = x.ID, m.Auto
		}
	}
	for _, x := range g {
		s.parent[x.ID], s.locked[x.ID] = x.In, x.Lock
	}
	for p, v := range base.Order {
		s.pos0[v] = p
	}
	for _, e := range base.Edges {
		if s.pos0[e.From] < s.pos0[e.To] {
			s.edges = append(s.edges, e)
		}
	}
	so := newSorter(in)
	scratch := Result{Edges: base.Edges}
	s.tier = tiers(in, &scratch, so.byLin, so.ignore, n)
	s.attach = so.userEdges()
	for _, e := range base.Edges {
		if e.C.Kind == KindTranslation {
			s.attach[e.From] = append(s.attach[e.From], e.To)
		}
	}
	return s
}

// unit is what one level of the sort moves as a whole: a Mod, or a locked group's block.
type unit struct {
	nodes []int // in order; more than one only for a locked block
	group int   // the group of this level it belongs to, 0 none
	lock  bool  // a locked group's block
	fixed bool  // a locked sub-group: it never leaves its group
	hand  bool
	at    int // the first node's present place
	tier  Tier
}

// pass orders the nodes, at being their present order.
func (s *groupSorter) pass(at []int) []int {
	n := len(at)
	ofAt := make([]int, n)
	for p, v := range at {
		ofAt[p] = s.of[v]
	}
	pl := s.g.PlaceOf(ofAt)
	if s.held == nil {
		s.held = make([]int, n)
		for p, v := range at {
			if x := pl.In[p]; s.locked[s.top(x)] {
				s.held[v] = s.top(x)
			} else if s.locked[x] {
				s.held[v] = x
			}
		}
	}
	// The top level: a locked group's block is one unit.
	var units []unit
	for p := 0; p < n; p++ {
		v := at[p]
		if h := s.held[v]; h != 0 {
			// a locked sub-group stays a unit of its parent
			u := unit{at: p, lock: true, group: s.parent[h], fixed: s.parent[h] != 0}
			for ; p < n && s.held[at[p]] == h; p++ {
				u.nodes = append(u.nodes, at[p])
			}
			p--
			units = append(units, u)
			continue
		}
		u := unit{nodes: []int{v}, at: p, tier: s.tier[v], hand: !s.auto[v]}
		if g := s.top(s.of[v]); g != 0 && !s.locked[g] {
			u.group = g
		}
		units = append(units, u)
	}
	return s.arrange(units, s.edges, pl.Block)
}

// arrange orders the units of one level, and inside each of its groups the same again.
func (s *groupSorter) arrange(units []unit, edges []Edge, blocks map[int][2]int) []int {
	unitOf := make([]int, len(s.of))
	for i := range unitOf {
		unitOf[i] = -1
	}
	for i, u := range units {
		for _, v := range u.nodes {
			unitOf[v] = i
		}
	}
	var own []Edge
	for _, e := range edges {
		if unitOf[e.From] >= 0 && unitOf[e.To] >= 0 {
			own = append(own, e)
		}
	}
	lv := s.level(units, unitOf, own, blocks)
	var out []int
	for _, part := range lv.order() {
		if part.group == 0 {
			out = append(out, units[part.units[0]].nodes...)
			continue
		}
		inner := make([]unit, 0, len(part.units))
		for _, i := range part.units {
			u := units[i]
			u.group, u.fixed = 0, false
			if g := s.of[u.nodes[0]]; !u.lock && g != part.group && s.parent[g] == part.group && !s.locked[g] {
				u.group = g
			}
			inner = append(inner, u)
		}
		out = append(out, s.arrange(inner, lv.edges, blocks)...)
	}
	return out
}

// top is the top group of a group.
func (s *groupSorter) top(id int) int {
	if p := s.parent[id]; p != 0 {
		return p
	}
	return id
}

// level is one level's problem: units under constraints, some of them in groups.
type level struct {
	s      *groupSorter
	units  []unit
	unitOf []int
	edges  []Edge // without the ones a locked block makes impossible
	home   []int  // per unit: the group it stays in, 0 when alone or taken out
	groups []int  // this level's groups with a unit, by present place
	place  map[int]int
	chain  [][2]int // locked blocks that keep their order
}

// part is one thing of a level's order: a group's units in order, or a single unit.
type part struct {
	group int
	units []int
}

func (s *groupSorter) level(units []unit, unitOf []int, edges []Edge, blocks map[int][2]int) *level {
	lv := &level{s: s, units: units, unitOf: unitOf, edges: edges, home: make([]int, len(units)), place: map[int]int{}}
	last := -1
	for i, u := range units {
		if u.group != 0 {
			lv.home[i] = u.group
			if !slices.Contains(lv.groups, u.group) {
				lv.groups = append(lv.groups, u.group)
				lv.place[u.group] = u.at
				if b, ok := blocks[u.group]; ok {
					lv.place[u.group] = b[0]
				}
			}
		} else if u.lock {
			if last >= 0 {
				lv.chain = append(lv.chain, [2]int{last, i})
			}
			last = i
		}
	}
	slices.SortStableFunc(lv.groups, func(a, b int) int { return lv.place[a] - lv.place[b] })
	single := make([]int, len(units))
	for i := range single {
		single[i] = i
	}
	lv.breakCycles(single)
	if len(lv.groups) == 0 {
		return lv
	}
	lv.takeOut()
	lv.breakCycles(lv.supers()) // only what fixed units still make impossible
	return lv
}

// supers maps each unit to its supernode: its group's, or its own.
func (lv *level) supers() []int {
	n := len(lv.units)
	at := map[int]int{}
	for k, g := range lv.groups {
		at[g] = n + k
	}
	out := make([]int, n)
	for i := range out {
		out[i] = i
		if g := lv.home[i]; g != 0 {
			out[i] = at[g]
		}
	}
	return out
}

func (lv *level) size() int { return len(lv.units) + len(lv.groups) }

// adjacency of the supernodes, without the edges inside one.
func (lv *level) adjacency(super []int) [][]int {
	adj := make([][]int, lv.size())
	for _, e := range lv.edges {
		a, b := super[lv.unitOf[e.From]], super[lv.unitOf[e.To]]
		if a != b {
			adj[a] = append(adj[a], b)
		}
	}
	for _, c := range lv.chain {
		adj[super[c[0]]] = append(adj[super[c[0]]], super[c[1]])
	}
	for i := range adj {
		slices.Sort(adj[i])
		adj[i] = slices.Compact(adj[i])
	}
	return adj
}

func acyclic(adj [][]int) bool {
	in := make([]int, len(adj))
	for _, ws := range adj {
		for _, w := range ws {
			in[w]++
		}
	}
	var q []int
	for v, d := range in {
		if d == 0 {
			q = append(q, v)
		}
	}
	done := 0
	for len(q) > 0 {
		v := q[len(q)-1]
		q = q[:len(q)-1]
		done++
		for _, w := range adj[v] {
			if in[w]--; in[w] == 0 {
				q = append(q, w)
			}
		}
	}
	return done == len(adj)
}

// breakCycles drops the weakest constraints that no order of these supernodes can keep. A
// Mod's constraints form no cycle by themselves; a locked block's can.
func (lv *level) breakCycles(super []int) {
	adj := lv.adjacency(super)
	if acyclic(adj) {
		return
	}
	comp := tarjan(len(adj), adj)
	type pair struct {
		a, b, key int
		edges     []int
	}
	by := map[[2]int]*pair{}
	var pairs []*pair
	drop := map[int]bool{}
	for i, e := range lv.edges {
		a, b := super[lv.unitOf[e.From]], super[lv.unitOf[e.To]]
		if a == b || comp[a] != comp[b] {
			continue
		}
		p := by[[2]int{a, b}]
		if p == nil {
			p = &pair{a: a, b: b}
			by[[2]int{a, b}] = p
			pairs = append(pairs, p)
		}
		p.key = max(p.key, giveKey(lv.s.in, e))
		p.edges = append(p.edges, i)
	}
	slices.SortStableFunc(pairs, func(x, y *pair) int { return y.key - x.key })
	kept := make([][]int, len(adj))
	for _, c := range lv.chain {
		kept[super[c[0]]] = append(kept[super[c[0]]], super[c[1]])
	}
	for _, p := range pairs {
		if reaches(kept, p.b, p.a) {
			for _, i := range p.edges {
				drop[i] = true
			}
			continue
		}
		kept[p.a] = append(kept[p.a], p.b)
	}
	var es []Edge
	for i, e := range lv.edges {
		if !drop[i] {
			es = append(es, e)
		}
	}
	lv.edges = es
}

// set is a set of units.
type set []uint64

func newSet(n int) set   { return make(set, (n+63)/64) }
func (s set) add(i int)  { s[i>>6] |= 1 << (i & 63) }
func (s set) drop(i int) { s[i>>6] &^= 1 << (i & 63) }
func (s set) or(o set) {
	for i := range s {
		s[i] |= o[i]
	}
}
func (s set) count(o set) (n int) {
	for i := range s {
		n += bits.OnesCount64(s[i] & o[i])
	}
	return n
}
func (s set) meets(o set) bool {
	for i := range s {
		if s[i]&o[i] != 0 {
			return true
		}
	}
	return false
}

// each calls f for the members s and o share.
func (s set) each(o set, f func(i int)) {
	for w := range s {
		for x := s[w] & o[w]; x != 0; x &= x - 1 {
			f(w<<6 + bits.TrailingZeros64(x))
		}
	}
}

// The kinds of units, the cheapest to take out first.
const (
	autoUnit = iota
	handUnit
	fixedUnit
)

// takeOut decides which units leave their group (home becomes 0).
func (lv *level) takeOut() {
	n := len(lv.units)
	own := make([]int, n)
	for i := range own {
		own[i] = i
	}
	if acyclic(lv.adjacency(lv.supers())) {
		return
	}
	after, before := lv.reach(own)
	mine := map[int]set{} // group → its units
	for _, g := range lv.groups {
		mine[g] = newSet(n)
	}
	free := newSet(n) // the units in no group
	for i, g := range lv.home {
		if g != 0 {
			mine[g].add(i)
		} else {
			free.add(i)
		}
	}
	// Taking out a Mod the player placed costs more than taking out every other, and a fixed
	// unit cannot go at all.
	costOf := [...]int{autoUnit: 1, handUnit: n + 1, fixedUnit: (n + 1) * (n + 1)}
	cost := make([]int, n)
	for i, u := range lv.units {
		switch {
		case u.fixed:
			cost[i] = costOf[fixedUnit]
		case u.hand:
			cost[i] = costOf[handUnit]
		default:
			cost[i] = costOf[autoUnit]
		}
	}
	rank := lv.orderGroups(mine, after, cost)

	leave := func(u int) {
		g := lv.home[u]
		mine[g].drop(u)
		free.add(u)
		lv.home[u] = 0
	}
	for {
		clash, any := lv.clashes(mine, free, after, before, rank)
		if !any {
			break
		}
		// The dearest units first: among themselves the fewest that settle their clashes, then
		// every cheaper one that clashes with those that stay.
		moved := false
		for kind := fixedUnit; kind >= autoUnit; kind-- {
			same, less := newSet(n), newSet(n)
			for u, g := range lv.home {
				switch {
				case g == 0:
				case cost[u] == costOf[kind]:
					same.add(u)
				case cost[u] < costOf[kind]:
					less.add(u)
				}
			}
			for kind != fixedUnit {
				best, most, least := -1, 0, 0
				same.each(same, func(u int) {
					d := clash[u].count(same)
					if d == 0 || d < most {
						return
					}
					// Of equals, the one that alone comes between the fewest others of one group:
					// those would clash through it next.
					c := 0
					for _, g := range lv.groups {
						c += min(before[u].count(mine[g]), after[u].count(mine[g]))
					}
					if d > most || c < least {
						best, most, least = u, d, c
					}
				})
				if best < 0 {
					break
				}
				leave(best)
				same.drop(best)
				moved = true
			}
			var out []int
			less.each(less, func(u int) {
				if clash[u].meets(same) {
					out = append(out, u)
				}
			})
			for _, u := range out {
				leave(u)
				moved = true
			}
		}
		if !moved {
			break // only fixed units against each other: breakCycles settles those
		}
	}
	lv.putBack(cost)
}

// reach is, for every unit, the units that have to come after and before it, directly or
// through others.
func (lv *level) reach(own []int) (after, before []set) {
	n := len(lv.units)
	adj := lv.adjacency(own)[:n]
	after, before = make([]set, n), make([]set, n)
	for i := range after {
		after[i], before[i] = newSet(n), newSet(n)
	}
	topo := topological(adj)
	for i := len(topo) - 1; i >= 0; i-- {
		v := topo[i]
		for _, w := range adj[v] {
			after[v].add(w)
			after[v].or(after[w])
		}
	}
	for v := range after {
		after[v].each(after[v], func(w int) { before[w].add(v) })
	}
	return after, before
}

// clashes is, for every unit, the units it cannot stay grouped with, given the groups' order.
func (lv *level) clashes(mine map[int]set, free set, after, before []set, rank map[int]int) (clash []set, any bool) {
	n := len(lv.units)
	clash = make([]set, n)
	for u, g := range lv.home {
		if g == 0 {
			continue
		}
		c := newSet(n)
		for _, h := range lv.groups {
			if h == g {
				continue
			}
			dir := after[u]
			if rank[h] > rank[g] {
				dir = before[u]
			}
			dir.each(mine[h], func(w int) { c.add(w) })
		}
		// a Mod in no group (or no longer in one) that has to stand between u and another
		after[u].each(free, func(x int) { after[x].each(mine[g], func(w int) { c.add(w) }) })
		before[u].each(free, func(x int) { before[x].each(mine[g], func(w int) { c.add(w) }) })
		clash[u] = c
		any = any || c.meets(c)
	}
	return clash, any
}

// putBack returns whoever can stay in its group after all, the player's own first.
func (lv *level) putBack(cost []int) {
	var gone []int
	for i, u := range lv.units {
		if u.group != 0 && lv.home[i] == 0 {
			gone = append(gone, i)
		}
	}
	slices.SortStableFunc(gone, func(a, b int) int { return cmp.Compare(cost[b], cost[a]) })
	for _, u := range gone {
		lv.home[u] = lv.units[u].group
		if !acyclic(lv.adjacency(lv.supers())) {
			lv.home[u] = 0
		}
	}
}

// orderGroups is each group's rank in an order of the groups that makes few units leave:
// from the present order, one group at a time goes where that costs least, while it helps.
func (lv *level) orderGroups(mine map[int]set, after []set, cost []int) map[int]int {
	k := len(lv.groups)
	// price[a][b]: what it costs to have b before a: the cheaper side of a's units that have
	// to come before one of b
	price := make([][]int, k)
	for a := range price {
		price[a] = make([]int, k)
		for b := range price {
			if a == b {
				continue
			}
			from, to, hit := 0, 0, newSet(len(lv.units))
			mb := mine[lv.groups[b]]
			mine[lv.groups[a]].each(mine[lv.groups[a]], func(u int) {
				if after[u].meets(mb) {
					from += cost[u]
					after[u].each(mb, hit.add)
				}
			})
			hit.each(hit, func(u int) { to += cost[u] })
			price[a][b] = min(from, to)
		}
	}
	search := func(seq []int) ([]int, int) {
		for pass := 0; pass < 20; pass++ {
			better := false
			for i := 0; i < k; i++ {
				g := seq[i]
				// moving g past a neighbour swaps the two's price
				gain, best, to := 0, 0, i
				for j := i - 1; j >= 0; j-- {
					gain += price[g][seq[j]] - price[seq[j]][g]
					if gain > best {
						best, to = gain, j
					}
				}
				gain = 0
				for j := i + 1; j < k; j++ {
					gain += price[seq[j]][g] - price[g][seq[j]]
					if gain > best {
						best, to = gain, j
					}
				}
				if to != i {
					seq = slices.Insert(slices.Delete(seq, i, i+1), to, g)
					better = true
				}
			}
			if !better {
				break
			}
		}
		sum := 0
		for i := range seq {
			for j := 0; j < i; j++ {
				sum += price[seq[i]][seq[j]]
			}
		}
		return seq, sum
	}
	present := make([]int, k)
	for i := range present {
		present[i] = i
	}
	best, low := search(slices.Clone(present))
	if low > 0 {
		// a second start: by how much of the rest each group has to come before
		lead := make([]int, k)
		for a := range price {
			for b := range price {
				lead[a] += price[a][b] - price[b][a]
			}
		}
		slices.SortStableFunc(present, func(a, b int) int { return lead[b] - lead[a] })
		if seq, sum := search(present); sum < low {
			best = seq
		}
	}
	rank := map[int]int{}
	for r, i := range best {
		rank[lv.groups[i]] = r
	}
	return rank
}

func topological(adj [][]int) []int {
	in := make([]int, len(adj))
	for _, ws := range adj {
		for _, w := range ws {
			in[w]++
		}
	}
	var q []int
	for v, d := range in {
		if d == 0 {
			q = append(q, v)
		}
	}
	for i := 0; i < len(q); i++ {
		for _, w := range adj[q[i]] {
			if in[w]--; in[w] == 0 {
				q = append(q, w)
			}
		}
	}
	return q
}

// reach is what can be reached from a supernode.
func reach(adj [][]int, from int) []bool {
	seen := make([]bool, len(adj))
	stack := []int{from}
	for len(stack) > 0 {
		v := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, w := range adj[v] {
			if !seen[w] {
				seen[w] = true
				stack = append(stack, w)
			}
		}
	}
	return seen
}

// explain finds, for each Mod outside its group in an order, the Mod its group's block cannot
// be on the same side of: one it has to load before that some of the block has to follow, or
// the other way round, directly or through others; the strongest constraint of several.
func (s *groupSorter) explain(at []int) []Outside {
	n := len(at)
	ofAt := make([]int, n)
	for p, v := range at {
		ofAt[p] = s.of[v]
	}
	pl := s.g.PlaceOf(ofAt)
	top, sub := make([]int, n), make([]int, n) // per node: the block it is in, at each level
	for p, v := range at {
		top[v], sub[v] = s.top(pl.In[p]), pl.In[p]
	}
	type side struct{ fwd, back []bool }
	index := map[int]int{}
	for k, x := range s.g {
		index[x.ID] = n + k
	}
	// the supernodes of a level, up being the group it is inside of (0: the whole list)
	seen := map[[2]int]side{}
	supers := map[int][]int{}
	sides := func(up, id int) ([]int, side) {
		super, ok := supers[up]
		if !ok {
			super = make([]int, n)
			for v := range super {
				super[v] = v
				if up == 0 && top[v] != 0 {
					super[v] = index[top[v]]
				} else if up != 0 && top[v] == up && sub[v] != up {
					super[v] = index[sub[v]]
				}
			}
			supers[up] = super
		}
		if x, ok := seen[[2]int{up, id}]; ok {
			return super, x
		}
		adj, back := make([][]int, n+len(s.g)), make([][]int, n+len(s.g))
		for _, e := range s.edges {
			a, b := super[e.From], super[e.To]
			if a != b && (up == 0 || top[e.From] == up && top[e.To] == up) {
				adj[a], back[b] = append(adj[a], b), append(back[b], a)
			}
		}
		x := side{reach(adj, index[id]), reach(back, index[id])}
		seen[[2]int{up, id}] = x
		return super, x
	}
	var out []Outside
	for p, v := range at {
		if !pl.Outside(p) {
			continue
		}
		up, id := 0, s.top(s.of[v])
		if top[v] == id {
			up, id = id, s.of[v]
		}
		super, x := sides(up, id)
		o, key := Outside{Node: v, Cause: -1}, -1
		for _, e := range s.edges {
			if up != 0 && (top[e.From] != up || top[e.To] != up) {
				continue
			}
			k := giveKey(s.in, e)
			switch {
			case k <= key || e.From != v && e.To != v:
			case e.From == v && super[e.To] != index[id] && x.back[super[e.To]]:
				o.Cause, o.Before, key = e.To, true, k
			case e.To == v && super[e.From] != index[id] && x.fwd[super[e.From]]:
				o.Cause, o.Before, key = e.From, false, k
			}
		}
		out = append(out, o)
	}
	return out
}

// order is the level's parts by today's picking rule: of what the constraints leave ready,
// first what follows the last one immediately (an attach rule, a translation pack), then the
// earlier tier, then the present place. What a locked block needs takes the block's place, so
// the block does not wait for it.
func (lv *level) order() []part {
	super := lv.supers()
	adj := lv.adjacency(super)
	n := len(adj)
	type want struct {
		tier Tier
		at   int
	}
	key := make([]want, n)
	units := make([][]int, n)
	for i := range lv.units {
		units[super[i]] = append(units[super[i]], i)
	}
	for v, us := range units {
		if len(us) == 0 {
			continue
		}
		key[v] = want{lv.units[us[0]].tier, 2 * lv.units[us[0]].at}
		for _, u := range us {
			if lv.units[u].tier != key[v].tier {
				key[v].tier = TierNormal
			}
		}
		if v >= len(lv.units) {
			if at, ok := lv.place[lv.groups[v-len(lv.units)]]; ok {
				key[v].at = 2 * at
			}
		}
	}
	less := func(a, b want) bool {
		if a.tier != b.tier {
			return a.tier < b.tier
		}
		return a.at < b.at
	}
	back := make([][]int, n)
	in := make([]int, n)
	for v, ws := range adj {
		for _, w := range ws {
			back[w] = append(back[w], v)
			in[w]++
		}
	}
	for i, u := range lv.units {
		if !u.lock || super[i] != i {
			continue
		}
		early := want{key[i].tier, key[i].at - 1}
		for v, yes := range reach(back, i) {
			if yes && less(early, key[v]) {
				key[v] = early
			}
		}
	}
	var ready []int
	for v := range adj {
		if in[v] == 0 && len(units[v]) > 0 {
			ready = append(ready, v)
		}
	}
	var out []part
	boost := map[int]bool{}
	for len(ready) > 0 {
		pick := 0
		for i := 1; i < len(ready); i++ {
			a, b := ready[i], ready[pick]
			switch {
			case boost[a] != boost[b]:
				if boost[a] {
					pick = i
				}
			case less(key[a], key[b]) || key[a] == key[b] && a < b:
				pick = i
			}
		}
		v := ready[pick]
		ready = slices.Delete(ready, pick, pick+1)
		p := part{units: units[v]}
		if v >= len(lv.units) {
			p.group = lv.groups[v-len(lv.units)]
		}
		out = append(out, p)
		clear(boost)
		for _, u := range units[v] {
			for _, m := range lv.units[u].nodes {
				for _, a := range lv.s.attach[m] {
					if x := lv.unitOf[a]; x >= 0 && super[x] == x {
						boost[x] = true
					}
				}
			}
		}
		for _, w := range adj[v] {
			if in[w]--; in[w] == 0 {
				ready = append(ready, w)
			}
		}
	}
	return out
}
