package app

import (
	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Rotating a Mod's copies (07 §2.1, GitHub #71): instead of one "switch every Mod to its
// backup", which cannot say which copy a Mod with three or more should get, each press puts
// the next copy of each selected Mod in the current plan, in the order the Mod library lists
// a Mod's copies (CopyOrder: by source, the newest first), wrapping round. Copies the game would
// not load in that place are passed over.

// RotateResult is what RotateCopies did: the edit (one undo step) and each switch.
type RotateResult struct {
	*EditResult
	Switched []RotateSwitch
}

// RotateSwitch is one Mod's entry moving from a copy to another.
type RotateSwitch struct{ From, To *store.Mod }

// RotateCopies puts, for each Mod a ref names (any copy of it), its next copy (back: the
// previous) in the current plan in place of the one the plan uses, all in one edit. A Mod
// the plan does not use, or with no other copy the game would load, is skipped silently;
// with nothing to switch the plan is not touched.
func (a *App) RotateCopies(refs []string, back bool) (*RotateResult, error) {
	res := &RotateResult{}
	er, err := a.edit("rotate", func(st *LoadoutState, l loadout.List) (loadout.List, []string, error) {
		seen, order := map[string]bool{}, a.CopyOrder(st.Ix)
		for _, ref := range refs {
			m, err := st.Ix.ResolveOne(ref)
			if err != nil {
				return nil, nil, err
			}
			if seen[m.LineageID] {
				continue
			}
			seen[m.LineageID] = true
			if sw := rotateOne(st, l, order(st.Ix.ByLineage[m.LineageID]), back); sw != nil {
				l[l.Index(sw.From.ID)] = loadout.Entry{Instance: sw.To.ID}
				res.Switched = append(res.Switched, *sw)
			}
		}
		return l, nil, nil
	})
	res.EditResult = er
	return res, err
}

// rotateOne is the switch in l for the Mod of copies, in CopyOrder (nil: none).
func rotateOne(st *LoadoutState, l loadout.List, copies []*store.Mod, back bool) *RotateSwitch {
	at := -1
	for i, c := range copies {
		if l.Index(c.ID) >= 0 {
			at = i
			break
		}
	}
	if at < 0 || len(copies) < 2 {
		return nil
	}
	cur, step := copies[at], 1
	if back {
		step = len(copies) - 1
	}
	for n, i := 1, (at+step)%len(copies); n < len(copies); n, i = n+1, (i+step)%len(copies) {
		if c := copies[i]; c.TombstoneAt.IsZero() && swapBlocker(st, c, cur) == "" {
			return &RotateSwitch{From: cur, To: c}
		}
	}
	return nil
}
