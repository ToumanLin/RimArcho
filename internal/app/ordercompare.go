package app

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Comparing the open list's order with another (GitHub #82, 16 §2.18 "Order comparison"):
// what the game loads (the newest saved version), one of this list's saved versions, one of
// its undo or redo steps, or another list. The player can take the other side's order as one
// undoable edit, or go to the step; nothing is saved.

// The kinds of list an order comparison reads (OrderSource).
const (
	CompareSaved   = "saved"   // the open list's newest saved version: what the game loads after its last save
	CompareVersion = "version" // ref: the open list's version v<ref>
	CompareList    = "list"    // ref: another list's id, as it is now (its unsaved edits included)
	CompareUndo    = "undo"    // ref: an undo step's row ID (HistoryStep.ID): the open list before that step
	CompareRedo    = "redo"    // ref: a redo step's row ID: the open list after that step
)

// ErrNotSaved: the open list has no saved version to compare with.
var ErrNotSaved = errors.New("this list has not been saved yet")

// OrderSource reads the list a comparison puts beside the open one, in the open list's
// game (localized and healed as the open list is), with the name to show it by: the
// other list's name, or "" for this list's versions (the caller names them by number).
// n is the version number for saved and version.
func (a *App) OrderSource(st *LoadoutState, kind string, ref int64) (l loadout.List, name string, n int, err error) {
	switch kind {
	case CompareSaved, CompareVersion:
		var v *store.Version
		if kind == CompareSaved {
			v, err = a.Store.LatestVersion(st.Plan.ID)
		} else {
			v, err = a.Store.Version(st.Plan.ID, int(ref))
		}
		if err != nil {
			return nil, "", 0, err
		}
		if v == nil {
			if kind == CompareSaved {
				return nil, "", 0, ErrNotSaved
			}
			return nil, "", 0, fmt.Errorf("no version v%d", ref)
		}
		return st.readList(v.Entries), "", v.N, nil
	case CompareUndo, CompareRedo:
		steps, err := a.Store.Steps(st.Plan.ID, kind)
		if err != nil {
			return nil, "", 0, err
		}
		for _, s := range steps {
			if s.ID == ref {
				return st.readList(s.Entries), "", 0, nil
			}
		}
		return nil, "", 0, ErrHistoryChanged
	case CompareList:
		if ref == st.Plan.ID {
			return nil, "", 0, errors.New("that is the open list")
		}
		p, err := a.Store.PlanByID(ref)
		if err != nil {
			return nil, "", 0, err
		}
		if p == nil {
			return nil, "", 0, fmt.Errorf("no list %d", ref)
		}
		ws, err := a.Store.Workspace(p.ID)
		if err != nil {
			return nil, "", 0, err
		}
		entries := ""
		if ws != nil {
			entries = ws.Entries
		} else if v, err := a.Store.LatestVersion(p.ID); err != nil {
			return nil, "", 0, err
		} else if v != nil {
			entries = v.Entries
		}
		return st.readList(entries), p.Name, 0, nil
	}
	return nil, "", 0, fmt.Errorf("nothing to compare with: %q", kind)
}

// OrderKey is what an entry is matched by across two lists: its Mod's package ID (lower
// case), so that another copy of the same Mod in the other list counts as the same one;
// an entry RimArcho cannot resolve, by the token it was read as.
func (st *LoadoutState) OrderKey(e loadout.Entry) string {
	if m := st.Ix.ByID[e.Instance]; e.Instance != "" && m != nil {
		return strings.ToLower(m.PackageID)
	}
	if e.Missing != "" {
		return strings.ToLower(e.Missing)
	}
	return e.Key()
}

// ReorderLike puts l's entries in target's order where both have them: the Mods they share
// take the order they have in target; a Mod only l has stays right after the shared Mod it
// followed in l (before the first shared Mod when none did). Nothing is added or removed,
// and which copy l uses stays: it is l's order that changes, not its Mods.
func ReorderLike(l, target loadout.List, key func(loadout.Entry) string) loadout.List {
	inTarget := map[string]int{}
	for i, e := range target {
		if _, ok := inTarget[key(e)]; !ok {
			inTarget[key(e)] = i
		}
	}
	var lead loadout.List
	type run struct {
		at   int // the shared entry's place in target
		head loadout.Entry
		tail loadout.List
	}
	var runs []*run
	seen := map[string]bool{}
	for _, e := range l {
		k := key(e)
		if at, ok := inTarget[k]; ok && !seen[k] {
			seen[k] = true
			runs = append(runs, &run{at: at, head: e})
			continue
		}
		if len(runs) == 0 {
			lead = append(lead, e)
		} else {
			r := runs[len(runs)-1]
			r.tail = append(r.tail, e)
		}
	}
	// target's order for the shared ones (a stable insertion sort keeps it cheap to read)
	sorted := make([]*run, 0, len(runs))
	for _, r := range runs {
		i := len(sorted)
		for i > 0 && sorted[i-1].at > r.at {
			i--
		}
		sorted = append(sorted, nil)
		copy(sorted[i+1:], sorted[i:])
		sorted[i] = r
	}
	out := make(loadout.List, 0, len(l))
	out = append(out, lead...)
	for _, r := range sorted {
		out = append(out, r.head)
		out = append(out, r.tail...)
	}
	return out
}

// UseOrder takes the list OrderSource reads for kind and ref into the open list, as one undo
// step; it saves nothing: the game sees it only when the player saves or launches. A saved
// version of the open list comes back whole, its Mods with its order (Checkout, op
// "checkout"; GitHub #94: a Mod disabled since the save made the button "Same order"). Another
// list gives only its order (op "use-order"): the open list keeps its Mods. An undo or redo step is
// gone to through the stacks (StepToID), so it adds no step. n is the version brought back, 0
// otherwise.
func (a *App) UseOrder(kind string, ref int64) (r *EditResult, n int, err error) {
	if kind == CompareUndo || kind == CompareRedo {
		r, err = a.StepToID(ref, kind == CompareRedo)
		return r, 0, err
	}
	if kind == CompareSaved || kind == CompareVersion {
		st, err := a.Loadout()
		if err != nil {
			return nil, 0, err
		}
		if _, _, n, err = a.OrderSource(st, kind, ref); err != nil {
			return nil, 0, err
		}
		return a.Checkout("v" + strconv.Itoa(n))
	}
	r, err = a.edit("use-order", func(st *LoadoutState, l loadout.List) (loadout.List, []string, error) {
		target, _, _, err := a.OrderSource(st, kind, ref)
		if err != nil {
			return nil, nil, err
		}
		return ReorderLike(l, target, st.OrderKey), nil, nil
	})
	return r, 0, err
}

// UndoSort takes back the sort that turned before into after, when it is still the last
// edit and the list is still as it left it; otherwise it changes nothing and says why.
func (a *App) UndoSort(before, after loadout.List) (*EditResult, error) {
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	if !st.List.Equal(after) {
		return nil, ErrSortEditedSince
	}
	step, err := a.Store.PeekStep(st.Plan.ID, "undo")
	if err != nil {
		return nil, err
	}
	if step == nil || step.Op != "sort" || !st.readList(step.Entries).Equal(before) {
		return nil, ErrSortEditedSince
	}
	r, _, err := a.UndoRedo(false)
	return r, err
}

// ErrSortEditedSince: the list changed after the sort, so its undo would take back
// something else.
var ErrSortEditedSince = errors.New("the list changed after the sort: undo it step by step in History")
