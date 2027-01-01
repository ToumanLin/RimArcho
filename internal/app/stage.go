package app

import (
	"encoding/json"
	"fmt"
	"sort"

	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Staging (16 §2.5, 07 §2.2): one list per plan, kept by RimArcho and never written to the
// game. A mod staged from the Loadout remembers where it was, so it can be put back:
// its 1-based position then and the instance just before it (the anchor).
//
// Staging holds only mods that are not enabled: a staged mod that is enabled again (by
// undo, enable, a checkout) leaves staging in the same persisted edit.

// StageItem is one staged mod.
type StageItem struct {
	Instance string `json:"i"`
	Pos      int    `json:"p,omitempty"` // 0: it was not enabled when staged
	After    string `json:"a,omitempty"` // the instance before it then; "" at the top
}

// Staged returns the staging list of the current plan, in staging order.
func (a *App) Staged() ([]StageItem, *LoadoutState, error) {
	st, err := a.Loadout()
	if err != nil {
		return nil, nil, err
	}
	var items []StageItem
	if v := a.Store.Meta(store.StageKey(st.Plan.ID)); v != "" {
		if err := json.Unmarshal([]byte(v), &items); err != nil {
			return nil, nil, fmt.Errorf("staging list unreadable: %w", err)
		}
	}
	out := items[:0]
	for _, it := range items {
		if st.Ix.ByID[it.Instance] != nil && st.List.Index(it.Instance) < 0 {
			out = append(out, it)
		}
	}
	return out, st, nil
}

func encodeStaged(items []StageItem) *string {
	b, _ := json.Marshal(items)
	raw := string(b)
	return &raw
}

// Stage puts mods into staging; enabled ones leave the Loadout (one undo step) and
// remember their place.
func (a *App) Stage(refs []string) (*EditResult, error) {
	unlock, err := a.lockLaunch()
	if err != nil {
		return nil, err
	}
	defer unlock()

	items, st, err := a.Staged()
	if err != nil {
		return nil, err
	}
	in := map[string]bool{}
	next := map[string]string{} // anchor → the mod staged earlier right after it (latest wins)
	for _, it := range items {
		in[it.Instance] = true
		if it.Pos > 0 {
			next[it.After] = it.Instance
		}
	}
	// anchor: the list predecessor, moved forward past mods staged earlier that stood
	// between it and this mod (they come back in between).
	anchor := func(pred string) string {
		for hops := 0; hops <= len(items); hops++ {
			n, ok := next[pred]
			if !ok {
				break
			}
			pred = n
		}
		return pred
	}
	var add []StageItem
	var notes []string
	for _, ref := range refs {
		m, err := st.Ix.ResolveOne(ref)
		if err != nil {
			return nil, err
		}
		if in[m.ID] {
			notes = append(notes, st.Ix.Ref(m.ID)+" is already staged")
			continue
		}
		in[m.ID] = true
		it := StageItem{Instance: m.ID}
		if i := st.List.Index(m.ID); i >= 0 {
			it.Pos = i + 1
			pred := "" // the top of the list, or a missing entry: falls back to Pos
			if i > 0 {
				pred = st.List[i-1].Instance
			}
			it.After = anchor(pred)
		}
		add = append(add, it)
	}
	var staged *string
	if len(add) > 0 {
		staged = encodeStaged(append(items, add...))
	}
	return a.editStaged("stage", staged, func(st *LoadoutState, l loadout.List) (loadout.List, []string, error) {
		for _, it := range add {
			if i := l.Index(it.Instance); i >= 0 {
				l = remove(l, i)
			}
		}
		return l, notes, nil
	})
}

// Unstage takes mods out of staging without enabling them.
func (a *App) Unstage(refs []string) ([]string, error) {
	unlock, err := a.lockLaunch()
	if err != nil {
		return nil, err
	}
	defer unlock()

	items, st, err := a.Staged()
	if err != nil {
		return nil, err
	}
	drop := map[string]bool{}
	for _, ref := range refs {
		m, err := st.Ix.ResolveOne(ref)
		if err != nil {
			return nil, err
		}
		drop[m.ID] = true
	}
	var keep []StageItem
	var gone []string
	for _, it := range items {
		if drop[it.Instance] {
			gone = append(gone, it.Instance)
			continue
		}
		keep = append(keep, it)
	}
	if len(gone) == 0 {
		return gone, nil
	}
	_, err = a.editStaged("unstage", encodeStaged(keep), func(st *LoadoutState, l loadout.List) (loadout.List, []string, error) { return l, nil, nil })
	return gone, err
}

// Restore enables staged mods again (all of them when refs is empty): each goes back after
// its anchor, following anchors through mods that are still staged, else to the position
// it had. With a placement (one mod only) it goes there instead. One undo step. Of several, one
// whose package is enabled by now stays staged (EditResult.LeftOut).
func (a *App) Restore(refs []string, p Placement) (*EditResult, error) {
	unlock, err := a.lockLaunch()
	if err != nil {
		return nil, err
	}
	defer unlock()

	items, st, err := a.Staged()
	if err != nil {
		return nil, err
	}
	pick := map[string]bool{}
	for _, ref := range refs {
		m, err := st.Ix.ResolveOne(ref)
		if err != nil {
			return nil, err
		}
		pick[m.ID] = true
	}
	var todo []StageItem
	var keep []StageItem
	for _, it := range items {
		if len(refs) == 0 || pick[it.Instance] {
			todo = append(todo, it)
		} else {
			keep = append(keep, it)
		}
	}
	if len(refs) > 0 && len(todo) != len(pick) {
		return nil, fmt.Errorf("not staged: %d of %d", len(pick)-len(todo), len(pick))
	}
	if p.set() && len(todo) != 1 {
		return nil, fmt.Errorf("a position needs exactly one staged mod")
	}
	// Order: a mod's anchor first when it is restored in the same call (positions of mods
	// staged at different times are not comparable); otherwise by position; mods staged from
	// outside the Loadout last, in staging order.
	sort.SliceStable(todo, func(i, j int) bool {
		pi, pj := todo[i].Pos, todo[j].Pos
		if pi == 0 || pj == 0 {
			return pj == 0 && pi != 0
		}
		return pi < pj
	})
	anchorOf := map[string]string{}
	for _, it := range items {
		anchorOf[it.Instance] = it.After
	}
	byID := map[string]StageItem{}
	for _, it := range todo {
		byID[it.Instance] = it
	}
	ordered := make([]StageItem, 0, len(todo))
	done := map[string]bool{}
	var visit func(it StageItem)
	visit = func(it StageItem) {
		if done[it.Instance] {
			return
		}
		done[it.Instance] = true // set before the anchor: a cycle cannot recurse forever
		if anc, ok := byID[it.After]; ok {
			visit(anc)
		}
		ordered = append(ordered, it)
	}
	for _, it := range todo {
		visit(it)
	}
	todo, left, err := restorable(st, ordered)
	if err != nil {
		return nil, err
	}
	var notes []string
	for _, x := range left {
		notes = append(notes, x.note())
		keep = append(keep, byID[x.ID])
	}
	var staged *string
	if len(todo) > 0 {
		staged = encodeStaged(keep)
	}
	r, err := a.editStaged("restore", staged, func(st *LoadoutState, l loadout.List) (loadout.List, []string, error) {
		for _, it := range todo {
			m := st.Ix.ByID[it.Instance]
			if why := whyNotLoadable(st, m); why != "" {
				return nil, nil, fmt.Errorf("Can't enable %s: %s", st.Ix.Ref(m.ID), st.inWords(why))
			}
			at := len(l)
			switch {
			case p.set():
				var err error
				if at, err = p.target(st, l, len(l)); err != nil {
					return nil, nil, err
				}
				l, at, _ = takeMissing(st, l, m, at)
			case len(missingOf(st, l, m)) > 0:
				l, _, _ = takeMissing(st, l, m, -1)
				continue
			case it.Pos > 0:
				at = min(it.Pos-1, len(l))
				// The bound stops a cycle of anchors (possible after edits between stagings).
				for anc, hops := it.After, 0; anc != "" && hops <= len(items); anc, hops = anchorOf[anc], hops+1 {
					if i := l.Index(anc); i >= 0 {
						at = i + 1
						break
					}
				}
			}
			l = insert(l, at, loadout.Entry{Instance: it.Instance})
			if p.set() {
				st.joinAt(l, at, at+1, p.Group)
			} else if l, err = a.intoGroup(st, l, at); err != nil {
				return nil, nil, err
			}
		}
		return l, notes, nil
	})
	if r != nil {
		r.LeftOut = left
	}
	return r, err
}

// restorable are the staged Mods of todo that can go back. One whose package another copy has
// in the list by now cannot, as in Enable: alone it is refused, among several it stays staged.
func restorable(st *LoadoutState, todo []StageItem) (ok []StageItem, left []LeftOut, err error) {
	l := st.List.Clone()
	for _, it := range todo {
		m := st.Ix.ByID[it.Instance]
		o := twinOf(st, l, m)
		if o == nil {
			ok, l = append(ok, it), append(l, loadout.Entry{Instance: m.ID})
			continue
		}
		no := twinRefusal(st, m, o)
		if err == nil {
			err = no
		}
		left = append(left, leftOut(st, m, no))
	}
	if len(ok) > 0 {
		err = nil
	}
	return ok, left, err
}
