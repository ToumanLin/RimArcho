package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/order"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Groups of a list (07 §2.6, GitHub #98; docs/design/2026-12-26_list-groups.md).

// EntryKey is what a group names a list entry by ("" for one no group can hold: Core and the
// DLCs, a Mod RimArcho generates, an entry with no package id).
func (st *LoadoutState) EntryKey(e loadout.Entry) string {
	k := loadout.GroupKey(entryPkg(st, e))
	if order.IsOfficial(k) || genOf(st.Ix.ByID[e.Instance]) != nil {
		return ""
	}
	return k
}

func (st *LoadoutState) entryKeys(l loadout.List) []string {
	out := make([]string, len(l))
	for i, e := range l {
		out[i] = st.EntryKey(e)
	}
	return out
}

// packageKeys are the entries' package ids as groups name them, those no group can hold too.
func (st *LoadoutState) packageKeys(l loadout.List) []string {
	out := make([]string, len(l))
	for i, e := range l {
		out[i] = loadout.GroupKey(entryPkg(st, e))
	}
	return out
}

// Place is where the groups are in the state's list.
func (st *LoadoutState) Place() loadout.Place { return st.Groups.Place(st.entryKeys(st.List)) }

// GroupBy finds a group by its id ("3"), its name or its path ("Races/Animals"), case ignored.
func (st *LoadoutState) GroupBy(ref string) (*loadout.Group, error) {
	ref = strings.TrimSpace(ref)
	var hits, paths []int
	for _, x := range st.Groups {
		if fmt.Sprint(x.ID) == ref {
			return st.Groups.ByID(x.ID), nil
		}
		if strings.EqualFold(st.Groups.Path(x.ID), ref) {
			paths = append(paths, x.ID)
		}
		if strings.EqualFold(x.Name, ref) {
			hits = append(hits, x.ID)
		}
	}
	if len(paths) > 0 {
		hits = paths // a list from another program or an older version can have one path twice
	}
	switch len(hits) {
	case 0:
		return nil, fmt.Errorf("the list has no group %q", ref)
	case 1:
		return st.Groups.ByID(hits[0]), nil
	}
	return nil, fmt.Errorf("%d groups are named %q: name the parent too (Parent/%s) or give the number", len(hits), ref, ref)
}

// editGroups runs an edit's callback on a copy of st's list, and settles what the edit means
// for the groups: a Mod put in another's place (another copy, a replacement) takes its
// place in the group, and an entry added in the middle of a group it is not in goes after
// the group. A list that brings its groups with it is taken as it is.
func editGroups(st *LoadoutState, f func(st *LoadoutState, l loadout.List) (loadout.List, []string, error)) (loadout.List, []string, error) {
	before := st.List
	st.Groups, st.withGroups = st.Groups.Clone(), false
	after, notes, err := f(st, before.Clone())
	if err != nil || len(st.Groups) == 0 {
		return after, notes, err
	}
	defer func() { st.Groups.Back(st.packageKeys(after)) }()
	if st.withGroups {
		return after, notes, nil
	}
	was, is := st.entryKeys(before), st.entryKeys(after)
	had := map[string]bool{}  // by package too: another copy of a Mod is no Mod added
	instead := map[int]bool{} // the Mods put in another's place stay in it
	for i, e := range before {
		had[e.Key()], had[was[i]] = true, true
	}
	if len(before) == len(after) {
		for i := range was {
			if was[i] == is[i] || was[i] == "" || is[i] == "" || slices.Contains(is, was[i]) || slices.Contains(was, is[i]) {
				continue
			}
			instead[i] = true
			if x, m := st.Groups.Of(was[i]); x != nil {
				if o, _ := st.Groups.Of(is[i]); o == nil {
					m.Pkg = is[i]
				}
			}
		}
	}
	delete(had, "")
	for i := 1; i < len(after)-1; i++ {
		if had[after[i].Key()] || had[is[i]] || instead[i] {
			continue
		}
		if x, _ := st.Groups.Of(is[i]); x != nil && is[i] != "" {
			continue
		}
		rest := slices.Delete(slices.Clone(is), i, i+1)
		pl := st.Groups.Place(rest)
		if t := st.Groups.Top(pl.In[i]); t != 0 && t == st.Groups.Top(pl.In[i-1]) {
			e, k := after[i], is[i]
			end := pl.Block[t][1]
			after = insert(remove(after.Clone(), i), end, e)
			is = slices.Insert(rest, end, k)
		}
	}
	return after, notes, nil
}

// joinAt settles the groups of entries [from, to) of l, which the player just put there.
// group is the group they go into (0: none); nil lets the place say: between two Mods of
// one group's block is inside it; beside its own group's block, or with no other Mod of its
// group in the list, a Mod stays in it; anywhere else it leaves.
func (st *LoadoutState) joinAt(l loadout.List, from, to int, group *int) {
	if len(st.Groups) == 0 || from >= to {
		return
	}
	keys := st.entryKeys(l)
	rest := slices.Delete(slices.Clone(keys), from, to)
	pl := st.Groups.Place(rest)
	up, down := 0, 0 // the blocks above and below the gap
	if from > 0 {
		up = pl.In[from-1]
	}
	if from < len(rest) {
		down = pl.In[from]
	}
	g := st.Groups
	inside := 0
	switch {
	case up == down:
		inside = up
	case g.Top(up) == g.Top(down):
		inside = g.Top(up)
	}
	// the gap can also be where a split-off half begins: the block of a group is one run
	if inside != 0 {
		if b := pl.Block[inside]; from <= b[0] || from >= b[1] {
			inside = 0
		}
	}
	for _, k := range keys[from:to] {
		if k == "" {
			continue
		}
		x, m := g.Of(k)
		own := 0
		if x != nil {
			own = x.ID
		}
		want := inside
		if group != nil {
			want = *group
		} else if x != nil && inside != own {
			_, placed := pl.Block[own]
			beside := up == own || down == own || g.Top(up) == own || g.Top(down) == own
			if !placed && inside == 0 || beside && (inside == 0 || inside == x.In) {
				want = own
			}
		}
		if want == own {
			if m != nil {
				*m = loadout.Member{Pkg: m.Pkg}
			}
			continue
		}
		g.Put(k, want, false)
	}
}

// intoGroup puts entry at of l where its group is, when the place it returned to is not in
// it (a disabled Mod enabled again).
func (a *App) intoGroup(st *LoadoutState, l loadout.List, at int) (loadout.List, error) {
	x, _ := st.Groups.Of(st.EntryKey(l[at]))
	if x == nil {
		return l, nil
	}
	pl := st.Groups.Place(st.entryKeys(l))
	if !pl.Outside(at) {
		return l, nil
	}
	return a.placeEntries(st, l, []int{at})
}

// placeEntries takes entries out of l and puts each where the constraints and its group want
// it (order.PlaceIn).
func (a *App) placeEntries(st *LoadoutState, l loadout.List, at []int) (loadout.List, error) {
	var rest, moved loadout.List
	for i, e := range l {
		if slices.Contains(at, i) {
			moved = append(moved, e)
		} else {
			rest = append(rest, e)
		}
	}
	all := append(rest.Clone(), moved...)
	in, err := a.SortInput(st, all)
	if err != nil {
		return nil, err
	}
	out := make(loadout.List, 0, len(l))
	for _, i := range order.PlaceIn(in, len(rest), st.Groups) {
		out = append(out, all[i])
	}
	return out, nil
}

// outsideOf is g with what a sort put outside its group and why, and nothing about the rest.
func outsideOf(g loadout.Groups, in order.Input, out []order.Outside) loadout.Groups {
	g = g.Clone()
	for i := range g {
		for j := range g[i].Mods {
			g[i].Mods[j].Why, g[i].Mods[j].Before = "", false
		}
	}
	for _, o := range out {
		if _, m := g.Of(in.Nodes[o.Node].PackageID); m != nil && o.Cause >= 0 {
			m.Why, m.Before = loadout.GroupKey(in.Nodes[o.Cause].PackageID), o.Before
		}
	}
	return g
}

// sharedGroups are the groups an export carries: those with a Mod in the list, naming only
// Mods in the list; nothing about sorts.
func (st *LoadoutState) sharedGroups() loadout.Groups {
	in := map[string]bool{}
	for _, k := range st.entryKeys(st.List) {
		in[k] = true
	}
	return st.Groups.Settled(st.Place()).Only(func(p string) bool { return in[p] })
}

// importGroups: a RimArcho list that replaces the list brings its groups. A format that
// cannot hold groups says nothing about them: the list's own stay, less those with no Mod left.
func (st *LoadoutState) importGroups(l loadout.List, il *ImportedList) {
	if il.Format == FormatArcho {
		st.Groups, st.withGroups = il.Groups.Clone(), true
		return
	}
	in := map[string]bool{}
	for _, k := range st.entryKeys(l) {
		in[k] = true
	}
	var keep loadout.Groups
	used := st.Groups.Only(func(p string) bool { return in[p] })
	for _, x := range st.Groups {
		if used.ByID(x.ID) != nil {
			keep = append(keep, x)
		}
	}
	st.Groups = keep
}

// mergeGroups: Mods added from a RimArcho list join the group they have in it, made here
// when the list has none of that name.
func (st *LoadoutState) mergeGroups(before, after loadout.List, from loadout.Groups) {
	had := st.entryKeys(before)
	made := map[int]int{}
	var here func(id int) int
	here = func(id int) int {
		x := from.ByID(id)
		if x == nil {
			return 0
		}
		if n, ok := made[id]; ok {
			return n
		}
		up := here(x.In)
		n := 0
		for _, y := range st.Groups {
			if y.In == up && strings.EqualFold(y.Name, x.Name) {
				n = y.ID
			}
		}
		if n == 0 {
			n = st.Groups.NewID()
			st.Groups = append(st.Groups, loadout.Group{ID: n, Name: x.Name, In: up})
		}
		made[id] = n
		return n
	}
	for _, k := range st.entryKeys(after) {
		if k == "" || slices.Contains(had, k) {
			continue
		}
		if own, _ := st.Groups.Of(k); own != nil {
			continue
		}
		if x, m := from.Of(k); x != nil {
			st.Groups.Put(k, here(x.ID), m.Auto)
		}
	}
}

// ErrGroupName: a group needs a name.
var ErrGroupName = errors.New("a group needs a name")

// groupEntries are the entries refs name, in list order; none may be one no group can hold.
func groupEntries(st *LoadoutState, l loadout.List, refs []string) ([]int, error) {
	var at []int
	for _, ref := range refs {
		i := -1
		m, err := st.Ix.ResolveOne(ref)
		if err == nil {
			i = st.listIndex(l, m)
		} else if pkg, ok := PackageRef(ref); ok {
			i = slices.IndexFunc(l, func(e loadout.Entry) bool {
				return e.Instance == "" && loadout.GroupKey(e.Missing) == loadout.GroupKey(pkg)
			})
			if i >= 0 {
				err = nil
			}
		}
		if err != nil {
			return nil, err
		}
		if i < 0 {
			return nil, fmt.Errorf("%s is not enabled (archo enable %s)", st.Ix.Ref(m.ID), st.Ix.Ref(m.ID))
		}
		if st.EntryKey(l[i]) == "" {
			return nil, fmt.Errorf("%s stays outside groups: Core, the DLCs and the Mods RimArcho makes have their own places", ref)
		}
		if !slices.Contains(at, i) {
			at = append(at, i)
		}
	}
	slices.Sort(at)
	return at, nil
}

// freeGroupName is name, with a number when another group beside group id has it.
func freeGroupName(st *LoadoutState, id, parent int, name string) string {
	return store.UniquePlanName(name, func(n string) bool {
		return slices.ContainsFunc(st.Groups, func(y loadout.Group) bool {
			return y.ID != id && y.In == parent && strings.EqualFold(y.Name, n)
		})
	})
}

// NewGroup makes a group, inside parent (0: a top one), of enabled Mods; they leave the
// groups they were in. A name taken beside it gets a number. It returns the group's id.
func (a *App) NewGroup(name string, refs []string, parent int) (*EditResult, int, error) {
	if name = strings.TrimSpace(name); name == "" {
		return nil, 0, ErrGroupName
	}
	id := 0
	r, err := a.edit("group new", func(st *LoadoutState, l loadout.List) (loadout.List, []string, error) {
		if p := st.Groups.ByID(parent); parent != 0 && (p == nil || p.In != 0) {
			return nil, nil, errors.New("a group goes into a top group only")
		}
		at, err := groupEntries(st, l, refs)
		if err != nil {
			return nil, nil, err
		}
		id = st.Groups.NewID()
		x := loadout.Group{ID: id, In: parent, Name: freeGroupName(st, id, parent, name)}
		// It is listed where it will show: after the last group its Mods are below.
		pl := st.Groups.Place(st.entryKeys(l))
		st.Groups = st.Groups.Settled(pl)
		to := len(st.Groups)
		if len(at) > 0 && parent == 0 {
			to = 0
			for i, y := range st.Groups {
				if b, ok := pl.Block[y.ID]; !ok || b[0] < at[0] || y.In != 0 {
					to = i + 1
				} else {
					break
				}
			}
		}
		st.Groups = slices.Insert(st.Groups, to, x)
		for _, i := range at {
			st.Groups.Put(st.EntryKey(l[i]), id, false)
		}
		l, err = a.gather(st, l, at, parent)
		return l, nil, err
	})
	return r, id, err
}

// PutInGroup moves enabled Mods into a group (0: out of every group), each where the
// constraints allow it there.
func (a *App) PutInGroup(refs []string, id int) (*EditResult, error) {
	return a.edit("group put", func(st *LoadoutState, l loadout.List) (loadout.List, []string, error) {
		x := st.Groups.ByID(id)
		if id != 0 && x == nil {
			return nil, nil, fmt.Errorf("the list has no group %d", id)
		}
		at, err := groupEntries(st, l, refs)
		if err != nil {
			return nil, nil, err
		}
		pl := st.Groups.Place(st.entryKeys(l))
		moving := at[:0:0]
		for _, i := range at {
			if pl.Of[i] != id || pl.Outside(i) {
				moving = append(moving, i)
			}
		}
		var kept []string // the Mods in the group's block: the group has a place without the others
		for i, in := range pl.In {
			if id != 0 && (in == id || st.Groups.Top(in) == id) && !slices.Contains(moving, i) {
				kept = append(kept, l[i].Key())
			}
		}
		type item struct {
			key string
			top int // the top block it was in
		}
		var items []item
		for _, i := range moving {
			items = append(items, item{l[i].Key(), st.Groups.Top(pl.In[i])})
			st.Groups.Put(st.EntryKey(l[i]), id, false)
		}
		switch {
		case len(moving) == 0:
		case id != 0 && len(kept) == 0:
			l, err = a.gather(st, l, moving, x.In)
		case id != 0:
			if l, err = a.placeEntries(st, l, moving); err != nil {
				return nil, nil, err
			}
			// Placed by their constraints elsewhere, several can be a longer run than the group
			// was: its block would be theirs and the Mods in it outside. They come to it instead.
			if b := st.Groups.Place(st.entryKeys(l)).Block[id]; slices.ContainsFunc(kept, func(k string) bool { i := l.IndexKey(k); return i < b[0] || i >= b[1] }) {
				after := kept[len(kept)-1]
				for _, it := range items {
					i := l.IndexKey(it.key)
					e, rest := l[i], remove(l.Clone(), i)
					l, after = insert(rest, rest.IndexKey(after)+1, e), it.key
				}
			}
			// Told to be in the group, a Mod is in it, whatever the constraints say; a warning
			// and the next sort deal with one that cannot be.
			for _, it := range items {
				pl := st.Groups.Place(st.entryKeys(l))
				if i := l.IndexKey(it.key); pl.Outside(i) {
					to := pl.Block[id][1]
					if i < to {
						to--
					}
					l = insert(remove(l.Clone(), i), to, l[i])
				}
			}
		default:
			// from the last one up, so that several keep their order beside the block
			for k := len(items) - 1; k >= 0 && err == nil; k-- {
				if items[k].top != 0 {
					l, err = a.stepOut(st, l, l.IndexKey(items[k].key), items[k].top)
				}
			}
		}
		return l, nil, err
	})
}

// stepOut puts entry i, no longer in a group, beside top group t's block.
func (a *App) stepOut(st *LoadoutState, l loadout.List, i, t int) (loadout.List, error) {
	rest := remove(l.Clone(), i)
	b, ok := st.Groups.Place(st.entryKeys(rest)).Block[t]
	if !ok {
		return l, nil
	}
	return a.bestOf(st, l, []loadout.List{insert(rest.Clone(), b[1], l[i]), insert(rest.Clone(), b[0], l[i])})
}

// gather brings entries at of l together at the place of one of them, where that breaks the
// fewest constraints, and in the middle of no group but parent.
func (a *App) gather(st *LoadoutState, l loadout.List, at []int, parent int) (loadout.List, error) {
	if len(at) == 0 {
		return l, nil
	}
	var block, rest loadout.List
	gaps := []int{}
	for i, e := range l {
		if slices.Contains(at, i) {
			block = append(block, e)
			if n := len(rest); !slices.Contains(gaps, n) {
				gaps = append(gaps, n)
			}
		} else {
			rest = append(rest, e)
		}
	}
	pl := st.Groups.Place(st.entryKeys(rest))
	if parent != 0 {
		if b, ok := pl.Block[parent]; ok {
			gaps = slices.DeleteFunc(gaps, func(g int) bool { return g < b[0] || g > b[1] })
			if len(gaps) == 0 {
				gaps = []int{b[1]}
			}
		}
	}
	var tries []loadout.List
	seen := map[int]bool{}
	for _, g := range gaps {
		g = st.edgeOf(pl, g, parent)
		if !seen[g] {
			seen[g] = true
			tries = append(tries, append(append(rest[:g:g], block...), rest[g:]...))
		}
	}
	return a.bestOf(st, l, tries)
}

// edgeOf is gap g, or the nearer edge of the block g is in the middle of; blocks inside
// parent only count as sub-groups.
func (st *LoadoutState) edgeOf(pl loadout.Place, g, parent int) int {
	if g == 0 || g >= len(pl.In) {
		return g
	}
	up, down := pl.In[g-1], pl.In[g]
	in := 0
	if t := st.Groups.Top(up); t != 0 && t == st.Groups.Top(down) && t != parent {
		in = t
	} else if up == down && up != parent {
		in = up
	}
	if in == 0 {
		return g
	}
	b := pl.Block[in]
	if g-b[0] < b[1]-g {
		return b[0]
	}
	return b[1]
}

// bestOf is the try that breaks the fewest of the constraints l keeps; the first of equals.
func (a *App) bestOf(st *LoadoutState, l loadout.List, tries []loadout.List) (loadout.List, error) {
	if len(tries) == 1 {
		return tries[0], nil
	}
	in, err := a.SortInput(st, l)
	if err != nil {
		return nil, err
	}
	edges := order.Sort(in).Edges
	least := -1
	var best loadout.List
	for _, t := range tries {
		pos := make([]int, len(l))
		for i, e := range l {
			pos[i] = t.IndexKey(e.Key())
		}
		n := 0
		for _, e := range edges {
			if e.From < e.To && pos[e.From] > pos[e.To] {
				n++
			}
		}
		if least < 0 || n < least {
			least, best = n, t
		}
	}
	return best, nil
}

// changeGroup is an edit of one group itself.
func (a *App) changeGroup(op string, id int, f func(st *LoadoutState, x *loadout.Group) error) (*EditResult, error) {
	return a.edit(op, func(st *LoadoutState, l loadout.List) (loadout.List, []string, error) {
		x := st.Groups.ByID(id)
		if x == nil {
			return nil, nil, fmt.Errorf("the list has no group %d", id)
		}
		return l, nil, f(st, x)
	})
}

// RenameGroup names a group; a name taken beside it gets a number.
func (a *App) RenameGroup(id int, name string) (*EditResult, error) {
	if name = strings.TrimSpace(name); name == "" {
		return nil, ErrGroupName
	}
	return a.changeGroup("group rename", id, func(st *LoadoutState, x *loadout.Group) error {
		x.Name = freeGroupName(st, id, x.In, name)
		return nil
	})
}

// LockGroup locks a group's order, or unlocks it: a locked group's position and inner order
// are left alone by Sort.
func (a *App) LockGroup(id int, on bool) (*EditResult, error) {
	op := "group lock"
	if !on {
		op = "group unlock"
	}
	return a.changeGroup(op, id, func(_ *LoadoutState, x *loadout.Group) error { x.Lock = on; return nil })
}

// Ungroup removes a group and keeps its Mods where they are: a sub-group's are then its
// parent's, and a top group's sub-groups become top groups.
func (a *App) Ungroup(id int) (*EditResult, error) {
	return a.changeGroup("ungroup", id, func(st *LoadoutState, x *loadout.Group) error {
		mods, up := x.Mods, x.In
		st.Groups = slices.DeleteFunc(st.Groups, func(y loadout.Group) bool { return y.ID == id })
		for i := range st.Groups {
			if y := &st.Groups[i]; y.In == id {
				y.In = 0
				y.Name = freeGroupName(st, y.ID, 0, y.Name)
			}
		}
		if p := st.Groups.ByID(up); p != nil {
			for i := range mods {
				mods[i].Why, mods[i].Before = "", false
			}
			p.Mods = append(p.Mods, mods...)
		}
		return nil
	})
}

// GroupMods are the enabled instances of a group and its sub-groups, those outside its block
// included, in list order.
func (st *LoadoutState) GroupMods(id int) []string {
	var out []string
	for _, e := range st.List {
		x, _ := st.Groups.Of(st.EntryKey(e))
		if x != nil && e.Instance != "" && (x.ID == id || x.In == id) {
			out = append(out, e.Instance)
		}
	}
	return out
}

// SortGroup sorts one group's Mods and moves nothing else (order.SortGroup).
func (a *App) SortGroup(id int) (*EditResult, error) {
	return a.edit("group sort", func(st *LoadoutState, l loadout.List) (loadout.List, []string, error) {
		x := st.Groups.ByID(id)
		if x == nil {
			return nil, nil, fmt.Errorf("the list has no group %d", id)
		}
		if x.Lock || st.Groups.ByID(x.In) != nil && st.Groups.ByID(x.In).Lock {
			return nil, nil, fmt.Errorf("%s is locked: its order stays as it is", st.Groups.Path(id))
		}
		in, err := a.SortInput(st, l)
		if err != nil {
			return nil, nil, err
		}
		out := make(loadout.List, 0, len(l))
		for _, i := range order.SortGroup(in, st.Groups, id) {
			out = append(out, l[i])
		}
		return out, nil, nil
	})
}

// MoveGroup moves a group's block, whole, to a 1-based position in the list without it, and
// into a top group (parent) or out to the top (0). A group with sub-groups cannot go into
// another. In the middle of a group it is not in, it goes to that group's nearer edge.
func (a *App) MoveGroup(id, at, parent int) (*EditResult, error) {
	return a.edit("group move", func(st *LoadoutState, l loadout.List) (loadout.List, []string, error) {
		x := st.Groups.ByID(id)
		if x == nil {
			return nil, nil, fmt.Errorf("the list has no group %d", id)
		}
		if p := st.Groups.ByID(parent); parent != 0 && (p == nil || p.In != 0 || p.ID == id) {
			return nil, nil, errors.New("a group goes into a top group only")
		} else if parent != 0 && len(st.Groups.Subs(id)) > 0 {
			return nil, nil, fmt.Errorf("%s has groups inside: it cannot go into another", x.Name)
		}
		b, ok := st.Groups.Place(st.entryKeys(l)).Block[id]
		x.In = parent
		x.Name = freeGroupName(st, id, parent, x.Name)
		if !ok {
			return l, nil, nil
		}
		block := l[b[0]:b[1]].Clone()
		rest := append(l[:b[0]:b[0]], l[b[1]:]...)
		pl := st.Groups.Place(st.entryKeys(rest))
		g := max(0, min(at-1, len(rest)))
		if pb, ok := pl.Block[parent]; ok {
			g = max(pb[0], min(g, pb[1]))
		}
		g = st.edgeOf(pl, g, parent)
		return append(append(rest[:g:g], block...), rest[g:]...), nil, nil
	})
}
