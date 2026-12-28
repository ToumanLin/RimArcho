package loadout

import (
	"encoding/json"
	"slices"
	"strings"
)

// Groups of a list (GitHub #98): named, two levels, explicit members, kept beside the
// entries and never in them, so a list's entries and ModsConfig.xml are the same with and
// without them. Design: docs/design/2026-12-26_list-groups.md.

// Member is a Mod of a group, by package id (GroupKey).
type Member struct {
	Pkg string `json:"p"`
	// Auto: Group by topic put it here, not the player: Sort takes it out before a Mod
	// placed by hand.
	Auto bool `json:"auto,omitempty"`
	// Why: the package because of which the last Sort put this Mod outside its group;
	// Before: it has to load before that one, else after it.
	Why    string `json:"why,omitempty"`
	Before bool   `json:"before,omitempty"`
	// Prev: the package right above this Mod when it was disabled, so that it returns there;
	// "" while it is enabled.
	Prev string `json:"prev,omitempty"`
}

// Group is one group; In is the id of the group it is in (0: none). A sub-group has no
// sub-groups.
type Group struct {
	ID   int      `json:"id"`
	Name string   `json:"name"`
	In   int      `json:"in,omitempty"`
	Lock bool     `json:"lock,omitempty"` // Sort leaves its place and inner order alone
	Mods []Member `json:"mods,omitempty"`
}

// Groups are a list's groups, in the order they show.
type Groups []Group

// GroupKey is what a group names a Mod by: its package id, lower-case, without the
// `_steam` a second copy gets.
func GroupKey(pkg string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(pkg)), "_steam")
}

// Encode serialises groups for storage; "" for none.
func (g Groups) Encode() string {
	if len(g) == 0 {
		return ""
	}
	b, _ := json.Marshal(g)
	return string(b)
}

// DecodeGroups parses stored or shared groups. What cannot be shown is repaired, not
// refused: a parent that is no top group is dropped, a Mod stays in the first group naming
// it, ids are made unique.
func DecodeGroups(s string) Groups {
	if s == "" {
		return nil
	}
	var g Groups
	if json.Unmarshal([]byte(s), &g) != nil {
		return nil
	}
	return g.Repaired()
}

// Repaired is g with one meaning for every part (DecodeGroups).
func (g Groups) Repaired() Groups {
	out := make(Groups, 0, len(g))
	ids, taken, next := map[int]bool{}, map[string]bool{}, 0
	for _, x := range g {
		next = max(next, x.ID)
	}
	for _, x := range g {
		if x.ID <= 0 || ids[x.ID] {
			next++
			x.ID = next
		}
		ids[x.ID] = true
		x.Name = strings.TrimSpace(x.Name)
		var ms []Member
		for _, m := range x.Mods {
			if m.Pkg = GroupKey(m.Pkg); m.Pkg != "" && !taken[m.Pkg] {
				taken[m.Pkg] = true
				ms = append(ms, m)
			}
		}
		x.Mods = ms
		out = append(out, x)
	}
	for i := range out {
		if p := out.ByID(out[i].In); p == nil || p.ID == out[i].ID || p.In != 0 {
			out[i].In = 0
		}
	}
	return out
}

// Clone copies groups with their members.
func (g Groups) Clone() Groups {
	out := slices.Clone(g)
	for i := range out {
		out[i].Mods = slices.Clone(out[i].Mods)
	}
	return out
}

// ByID is the group with an id, or nil; the pointer is into g.
func (g Groups) ByID(id int) *Group {
	for i := range g {
		if id != 0 && g[i].ID == id {
			return &g[i]
		}
	}
	return nil
}

// Of is the group a Mod is in and its member record; nil, nil for none.
func (g Groups) Of(pkg string) (*Group, *Member) {
	k := GroupKey(pkg)
	for i := range g {
		for j := range g[i].Mods {
			if g[i].Mods[j].Pkg == k {
				return &g[i], &g[i].Mods[j]
			}
		}
	}
	return nil, nil
}

// Top is the top group of id: its parent, or itself (0 for none).
func (g Groups) Top(id int) int {
	if x := g.ByID(id); x != nil && x.In != 0 {
		return x.In
	}
	return id
}

// Subs are the sub-groups of a group, in order.
func (g Groups) Subs(id int) []int {
	var out []int
	for _, x := range g {
		if x.In == id && id != 0 {
			out = append(out, x.ID)
		}
	}
	return out
}

// Path is a group's name with its parent's before it: "Races/Animals".
func (g Groups) Path(id int) string {
	x := g.ByID(id)
	if x == nil {
		return ""
	}
	if p := g.ByID(x.In); p != nil {
		return p.Name + "/" + x.Name
	}
	return x.Name
}

// Only is g with the members keep accepts, nothing about sorts, and no group left without a
// member of its own or in a sub-group.
func (g Groups) Only(keep func(pkg string) bool) Groups {
	used := map[int]bool{}
	out := g.Clone()
	for i, x := range out {
		var ms []Member
		for _, m := range x.Mods {
			if keep(m.Pkg) {
				ms = append(ms, Member{Pkg: m.Pkg, Auto: m.Auto})
				used[x.ID], used[x.In] = true, true
			}
		}
		out[i].Mods = ms
	}
	out = slices.DeleteFunc(out, func(x Group) bool { return !used[x.ID] })
	if len(out) == 0 {
		return nil
	}
	return out
}

// NewID is an id no group has.
func (g Groups) NewID() int {
	n := 0
	for _, x := range g {
		n = max(n, x.ID)
	}
	return n + 1
}

// Put moves a Mod into a group (0: out of every group). auto marks it as placed by Group by
// topic.
func (g Groups) Put(pkg string, id int, auto bool) {
	k := GroupKey(pkg)
	if k == "" {
		return
	}
	for i := range g {
		g[i].Mods = slices.DeleteFunc(g[i].Mods, func(m Member) bool { return m.Pkg == k })
	}
	if x := g.ByID(id); x != nil {
		x.Mods = append(x.Mods, Member{Pkg: k, Auto: auto})
	}
}

// Leave notes what was right above each Mod that left the list, for its return (Prev): was
// and is are the list's package ids before and after. A Mod that left earlier from the same
// place is counted as still standing there, so several return in their order.
func (g Groups) Leave(was, is []string) {
	for i, k := range was {
		_, m := g.Of(k)
		if k == "" || m == nil || i == 0 || slices.Contains(is, k) {
			continue
		}
		m.Prev = was[i-1]
		for range g.members() {
			next := ""
			for _, x := range g {
				for _, o := range x.Mods {
					if o.Prev == m.Prev && o.Pkg != k && !slices.Contains(was, o.Pkg) {
						next = o.Pkg
					}
				}
			}
			if next == "" {
				break
			}
			m.Prev = next
		}
	}
}

// Back forgets the places of the Mods that are in the list (Leave).
func (g Groups) Back(is []string) {
	for i := range g {
		for j := range g[i].Mods {
			if m := &g[i].Mods[j]; m.Prev != "" && slices.Contains(is, m.Pkg) {
				m.Prev = ""
			}
		}
	}
}

// Above is the package a Mod that left the list was right below, passing over those that are
// not in the list either; "" when none is.
func (g Groups) Above(pkg string, in func(pkg string) bool) string {
	for range g.members() + 1 {
		_, m := g.Of(pkg)
		if m == nil || m.Prev == "" {
			return ""
		}
		if pkg = m.Prev; in(pkg) {
			return pkg
		}
	}
	return ""
}

// Behind counts the Mods that left the list right above pkg, one above the other: enabling
// several in this order gives each its anchor (Above).
func (g Groups) Behind(pkg string) int {
	n := 0
	for n <= g.members() {
		_, m := g.Of(pkg)
		if m == nil || m.Prev == "" {
			break
		}
		pkg = m.Prev
		n++
	}
	return n
}

func (g Groups) members() int {
	n := 0
	for _, x := range g {
		n += len(x.Mods)
	}
	return n
}

// Place is where the list's Mods and groups are, for one order of the list.
type Place struct {
	Of []int // per entry: the group it belongs to; 0 none
	In []int // per entry: the deepest group whose block holds it; 0 none
	// Block: each group's block, [start, end) over the list; no entry when no Mod of it is
	// in one.
	Block map[int][2]int
}

// Outside reports an entry that is not in the block of the group it belongs to.
func (p Place) Outside(i int) bool { return p.Of[i] != p.In[i] }

// Place finds the groups' blocks in a list given as package ids (GroupKey): a group's block
// is the longest run of its members, sub-groups' members included; a sub-group's is the
// longest run of its own inside its group's block. The first of equally long runs.
func (g Groups) Place(pkgs []string) Place {
	of := make([]int, len(pkgs))
	if len(g) > 0 {
		by := map[string]int{}
		for _, x := range g {
			for _, m := range x.Mods {
				by[m.Pkg] = x.ID
			}
		}
		for i, p := range pkgs {
			of[i] = by[p]
		}
	}
	return g.PlaceOf(of)
}

// PlaceOf is Place for entries whose group ids are known.
func (g Groups) PlaceOf(of []int) Place {
	p := Place{Of: of, In: make([]int, len(of)), Block: map[int][2]int{}}
	if len(g) == 0 {
		return p
	}
	parent := map[int]int{}
	for _, x := range g {
		parent[x.ID] = x.In
	}
	runs := func(lo, hi int, key func(i int) int) {
		for i := lo; i < hi; {
			k, j := key(i), i+1
			for j < hi && key(j) == k {
				j++
			}
			if b, ok := p.Block[k]; k != 0 && (!ok || j-i > b[1]-b[0]) {
				p.Block[k] = [2]int{i, j}
			}
			i = j
		}
	}
	runs(0, len(of), func(i int) int {
		if up := parent[of[i]]; up != 0 {
			return up
		}
		return of[i]
	})
	for _, x := range g {
		b, ok := p.Block[x.ID]
		if x.In != 0 || !ok {
			continue
		}
		for i := b[0]; i < b[1]; i++ {
			p.In[i] = x.ID
		}
		runs(b[0], b[1], func(i int) int {
			if parent[of[i]] == x.ID {
				return of[i]
			}
			return 0
		})
	}
	for _, x := range g {
		if b, ok := p.Block[x.ID]; ok && x.In != 0 {
			for i := b[0]; i < b[1]; i++ {
				p.In[i] = x.ID
			}
		}
	}
	return p
}

// Row is a line of the list as it shows: a heading (Group set) or an entry.
type Row struct {
	Group int // the heading's group; 0 for an entry
	Entry int // the entry's index
	Depth int // headings above it
}

// Rows are the list's lines in order: every entry and every group's heading. A group with
// no block follows the block of the group before it in g; with none before it, it is above the
// first block, and last where there is none.
func (g Groups) Rows(p Place) []Row {
	out := make([]Row, 0, len(p.Of)+len(g))
	by := map[int][]int{}
	for _, x := range g.Settled(p) {
		by[x.In] = append(by[x.In], x.ID)
	}
	var walk func(up, lo, hi, depth int)
	walk = func(up, lo, hi, depth int) {
		idle := func(id int) {
			out = append(out, Row{Group: id, Depth: depth})
			if depth == 0 {
				walk(id, hi, hi, 1)
			}
		}
		at := lo
		entries := func(to int) {
			for ; at < to; at++ {
				out = append(out, Row{Entry: at, Depth: depth})
			}
		}
		sibs, first := by[up], 0
		for first < len(sibs) {
			if _, ok := p.Block[sibs[first]]; ok {
				break
			}
			first++
		}
		for n, id := range sibs {
			b, ok := p.Block[id]
			if !ok {
				if n > first && first < len(sibs) {
					idle(id)
				}
				continue
			}
			entries(b[0])
			if n == first {
				for _, x := range sibs[:first] {
					idle(x)
				}
			}
			out = append(out, Row{Group: id, Depth: depth})
			if depth == 0 {
				walk(id, b[0], b[1], 1)
			} else {
				for i := b[0]; i < b[1]; i++ {
					out = append(out, Row{Entry: i, Depth: 2})
				}
			}
			at = b[1]
		}
		entries(hi)
		if first == len(sibs) {
			for _, x := range sibs {
				idle(x)
			}
		}
	}
	walk(0, 0, len(p.Of), 0)
	return out
}

// Settled is g in the order the groups show for p: by their blocks, each group without a
// block after the one it followed, a group's sub-groups right after it.
func (g Groups) Settled(p Place) Groups {
	order := func(up int) []Group {
		type item struct{ at, n int }
		var xs []Group
		at := map[int]item{}
		prev := -1
		for n, x := range g {
			if x.In != up {
				continue
			}
			if b, ok := p.Block[x.ID]; ok {
				prev = b[0]
			}
			at[x.ID] = item{prev, n}
			xs = append(xs, x)
		}
		slices.SortStableFunc(xs, func(a, b Group) int {
			if d := at[a.ID].at - at[b.ID].at; d != 0 {
				return d
			}
			return at[a.ID].n - at[b.ID].n
		})
		return xs
	}
	out := make(Groups, 0, len(g))
	for _, x := range order(0) {
		out = append(append(out, x), order(x.ID)...)
	}
	return out
}
