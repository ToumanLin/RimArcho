package app

import (
	"fmt"

	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/order"
)

// Block moves and suggested positions for the TUI's and the window's verbs (16 §3.4).

// MoveBlock moves enabled instances to a 1-based position as one block, keeping their
// order in the list; at counts in the list without them. group is the group they go into
// (0: none); without it the position says (joinAt).
func (a *App) MoveBlock(ids []string, at int, group ...int) (*EditResult, error) {
	return a.edit("move", func(st *LoadoutState, l loadout.List) (loadout.List, []string, error) {
		in := map[string]bool{}
		for _, id := range ids {
			if l.Index(id) < 0 {
				return nil, nil, fmt.Errorf("%s is not enabled", st.Ix.Ref(id))
			}
			in[id] = true
		}
		var block, rest loadout.List
		for _, e := range l {
			if in[e.Instance] {
				block = append(block, e)
			} else {
				rest = append(rest, e)
			}
		}
		i := max(0, min(at-1, len(rest)))
		out := append(append(append(loadout.List{}, rest[:i]...), block...), rest[i:]...)
		var g *int
		if len(group) > 0 {
			g = &group[0]
		}
		st.joinAt(out, i, i+len(block), g)
		return out, nil, nil
	})
}

// SuggestAt is the 1-based position where instances that are not enabled best go in the
// list: right after the last enabled mod they must load after, unless that breaks a "load
// before"; at the end when nothing constrains them (16 §3.4).
func (a *App) SuggestAt(ids []string) (int, error) {
	st, err := a.Loadout()
	if err != nil {
		return 0, err
	}
	// Enabled ones are taken out first (16 §3.6: m suggests a place for them too); the
	// position counts in the list without them, as MoveBlock and Enable expect.
	moving := map[string]bool{}
	for _, id := range ids {
		moving[id] = true
	}
	var l loadout.List
	for _, e := range st.List {
		if !moving[e.Instance] {
			l = append(l, e)
		}
	}
	n := len(l)
	for _, id := range ids {
		if l.Index(id) < 0 {
			l = append(l, loadout.Entry{Instance: id})
		}
	}
	if len(l) == n {
		return n + 1, nil
	}
	in, err := a.SortInput(st, l)
	if err != nil {
		return 0, err
	}
	r := order.Sort(in)
	lo, hi, constrained := 0, n, false
	official := 0 // after the official content the new ones must follow
	for _, e := range r.Edges {
		if e.C.Kind == order.KindOfficial && e.C.Field == "official-first" {
			// Every mod comes after the official content anyway: it does not constrain on
			// its own, but no suggestion goes ahead of it.
			if e.From < n && e.To >= n {
				official = max(official, e.From+1)
			}
			continue
		}
		switch {
		case e.From < n && e.To >= n: // a new one loads after an enabled one
			lo, constrained = max(lo, e.From+1), true
		case e.From >= n && e.To < n: // a new one loads before an enabled one
			hi, constrained = min(hi, e.To), true
		}
	}
	if !constrained {
		return n + 1, nil
	}
	if lo == 0 && hi < n {
		return hi + 1, nil // only "before" constraints: just before the first of them
	}
	lo = max(lo, official)
	if hi < lo {
		return lo + 1, nil // cannot satisfy both: after what they need
	}
	return lo + 1, nil
}
