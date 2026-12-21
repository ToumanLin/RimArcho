package view

import (
	"errors"
	"sort"
	"strconv"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/loadout"
)

// The order comparison beyond import (GitHub #82, 16 §2.18 "Order comparison"): what a sort
// changed (View changes, with Keep and Undo), and the open list against what the game loads,
// one of its saved versions or another list (Compare…, with Use this order). The window draws
// both with the import's view (listdiff.js).

// OrderCompare is two lists side by side: Left is the open list (before the sort, for a
// sort), Right the other one (after the sort). Kind and Ref say what Right is, for
// UseOrder; Undo: a sort's comparison whose sort can still be taken back (SortChanges).
type OrderCompare struct {
	Kind      string     `json:"kind"`
	Ref       int64      `json:"ref,omitempty"`
	LeftName  string     `json:"leftName"`
	RightName string     `json:"rightName"`
	RightTip  string     `json:"rightTip,omitempty"`
	Left      []OrderRow `json:"left"`
	Right     []OrderRow `json:"right"`
	Undo      bool       `json:"undo,omitempty"`
}

// SortSnapshot is the list before and after the last sort that moved something, kept by
// the interface for View changes and its Undo.
type SortSnapshot struct {
	Plan          int64
	Before, After loadout.List
}

// sortSnapshot is a sort's snapshot when it changed the list; nil otherwise.
func sortSnapshot(r *app.SortResult) *SortSnapshot {
	if r == nil || !r.Applied || r.State == nil || len(r.Changes) == 0 {
		return nil
	}
	return &SortSnapshot{Plan: r.State.Plan.ID, Before: r.Before.Clone(), After: r.State.List.Clone()}
}

// sortMoved counts the Mods a sort moved (what it added is not counted).
func sortMoved(r *app.SortResult) int {
	n := 0
	for _, ch := range r.Changes {
		if ch.Kind == loadout.Moved {
			n++
		}
	}
	return n
}

// SortChanges is the comparison View changes shows: the list before the sort on the left,
// after it on the right. Undo says whether the sort can still be taken back: the same list
// is open, unchanged since the sort.
func SortChanges(a *app.App, s *SortSnapshot) (*OrderCompare, error) {
	if s == nil {
		return nil, errors.New(T("No sort yet"))
	}
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	c := &OrderCompare{Kind: "sort", LeftName: T("Before sort"), RightName: T("After sort"),
		Left: orderRows(st, s.Before, nil, nil), Right: orderRows(st, s.After, nil, nil)}
	c.Undo = st.Plan.ID == s.Plan && st.List.Equal(s.After)
	return c, nil
}

// UndoSort takes the sort back from View changes: refused, saying why, when the list was
// edited since (or another list is open).
func UndoSort(a *app.App, s *SortSnapshot) (string, error) {
	st, err := a.Loadout()
	if err != nil {
		return "", err
	}
	if s == nil || st.Plan.ID != s.Plan {
		return "", errors.New(T("List changed since the sort. Undo it step by step in History."))
	}
	if _, err := a.UndoSort(s.Before, s.After); err != nil {
		if errors.Is(err, app.ErrSortEditedSince) {
			return "", errors.New(T("List changed since the sort. Undo it step by step in History."))
		}
		return "", err
	}
	return T("Sort undone"), nil
}

// CompareChoice is one entry of Compare…: what to set beside the open list.
type CompareChoice struct {
	Kind  string `json:"kind"`
	Ref   int64  `json:"ref,omitempty"`
	Label string `json:"label"`
	Tip   string `json:"tip,omitempty"`
}

// CompareMenu is Compare…'s entries: the saved version (nil before the first save), the
// other lists, most recently changed first, then this list's older saved versions, newest
// first. The menu shows compareLists lists and compareVersions versions; the rest are in
// MoreLists and MoreVersions, which "More lists…" and "Older versions…" open in a picker
// with a search line, so a long history or many lists never outgrow the menu.
type CompareMenu struct {
	Saved        *CompareChoice  `json:"saved,omitempty"`
	Lists        []CompareChoice `json:"lists"`
	MoreLists    []CompareChoice `json:"moreLists"`
	Versions     []CompareChoice `json:"versions"`
	MoreVersions []CompareChoice `json:"moreVersions"`
}

const (
	compareLists    = 8
	compareVersions = 10
)

// CompareChoices lists what the open list can be compared with.
func CompareChoices(a *app.App) (*CompareMenu, error) {
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	m := &CompareMenu{Lists: []CompareChoice{}, MoreLists: []CompareChoice{}, Versions: []CompareChoice{}, MoreVersions: []CompareChoice{}}
	vs, err := a.Store.Versions(st.Plan.ID)
	if err != nil {
		return nil, err
	}
	for i, v := range vs {
		if i == 0 {
			m.Saved = &CompareChoice{Kind: app.CompareSaved, Ref: int64(v.N), Label: Tf("Saved · v%d", v.N),
				Tip: T("The order the game loads after the last save")}
			continue
		}
		c := CompareChoice{Kind: app.CompareVersion, Ref: int64(v.N), Label: Tf("v%d  %s  %s", v.N, VersionWhen(vs, i), versionSource(v.Source))}
		if len(m.Versions) < compareVersions {
			m.Versions = append(m.Versions, c)
		} else {
			m.MoreVersions = append(m.MoreVersions, c)
		}
	}
	ps, err := a.Store.Plans()
	if err != nil {
		return nil, err
	}
	sort.SliceStable(ps, func(i, j int) bool { return ps[i].Updated.After(ps[j].Updated) })
	for _, p := range ps {
		if p.ID == st.Plan.ID {
			continue
		}
		c := CompareChoice{Kind: app.CompareList, Ref: p.ID, Label: p.Name}
		if len(m.Lists) < compareLists {
			m.Lists = append(m.Lists, c)
		} else {
			m.MoreLists = append(m.MoreLists, c)
		}
	}
	return m, nil
}

// CompareOrder sets the list kind and ref name beside the open one: the open list now on
// the left, the other on the right.
func CompareOrder(a *app.App, kind string, ref int64) (*OrderCompare, error) {
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	other, name, n, err := a.OrderSource(st, kind, ref)
	if errors.Is(err, app.ErrNotSaved) {
		return nil, errors.New(T("List not saved yet"))
	}
	if err != nil {
		return nil, err
	}
	c := &OrderCompare{Kind: kind, Ref: ref, LeftName: T("Now"), RightName: name,
		Left: orderRows(st, st.List, nil, nil), Right: orderRows(st, other, nil, nil)}
	switch kind {
	case app.CompareSaved:
		c.RightName, c.RightTip = Tf("Saved · v%d", n), T("The order the game loads after the last save")
	case app.CompareVersion:
		c.RightName = "v" + strconv.Itoa(n)
	case app.CompareList:
		c.LeftName = st.Plan.Name
	}
	return c, nil
}

// UseOrder takes the other side into the open list (Use this order): one undo step, nothing
// saved. A saved version comes back whole, its Mods with its order (GitHub #94); another
// list gives only its order: the Mods only the open list has stay after the Mod they
// followed, and the ones only the other list has are not added.
func UseOrder(a *app.App, kind string, ref int64) (*Result, error) {
	r, n, err := a.UseOrder(kind, ref)
	if errors.Is(err, app.ErrNotSaved) {
		return nil, errors.New(T("List not saved yet"))
	}
	if err != nil {
		return nil, err
	}
	moved, changed := 0, 0
	for _, ch := range r.Changes {
		if ch.Kind == loadout.Moved {
			moved++
		} else {
			changed++
		}
	}
	switch {
	case moved == 0 && changed == 0:
		return &Result{Text: T("Same order")}, nil
	case changed > 0:
		return &Result{Text: Tf("List back to v%d · %d Mods changed", n, moved+changed), Undo: true}, nil
	}
	return &Result{Text: Tf("Order applied · %d moved", moved), Undo: true}, nil
}
