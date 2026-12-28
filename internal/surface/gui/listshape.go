//go:build windows || cgo

package gui

import (
	"fmt"
	"hash/fnv"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// ListShape is the open list as Go left it after an edit, an undo or a redo: enough for the
// page to draw it from the Mod table it holds (BoardWire), without the board (localundo.js,
// 16 §2.5). An edit's page draws its own guess first; this is what the edit really did, so
// an undo pressed before the lists are read again knows where Go goes back to.
type ListShape struct {
	// From and Key name the list and its undo and redo stacks before and after the call
	// (listKey): a From the page does not know means something else changed the list.
	From string `json:"from"`
	Key  string `json:"key"`
	// By is what happened between them: one "edit", one "undo" or one "redo"; "" for anything
	// else (several steps at once), which the page's own steps do not follow.
	By string `json:"by,omitempty"`
	// Table is the stamp of the Mod table On and Stage point into; "" when the page has to
	// read the board to draw this list.
	Table     string            `json:"table,omitempty"`
	On        []any             `json:"on,omitempty"`        // Enabled: a table place, or the ref of an entry with no Mod
	OnUnsaved []int             `json:"onUnsaved,omitempty"` // as BoardWire's
	Stage     []any             `json:"stage,omitempty"`
	Groups    *view.BoardGroups `json:"groups,omitempty"`
}

// listKey names st's list with its groups, staging, and undo and redo stacks: equal keys, the
// same list with the same steps around it.
func listKey(a *app.App, st *app.LoadoutState) string {
	if st == nil || st.Plan == nil {
		return ""
	}
	stacks, err := a.Store.StepStacks(st.Plan.ID)
	if err != nil {
		return ""
	}
	h := fnv.New64a()
	if st.WS != nil {
		h.Write([]byte(st.WS.Groups))
	}
	h.Write([]byte{0})
	h.Write([]byte(a.Store.Meta(store.StageKey(st.Plan.ID))))
	return fmt.Sprintf("%d|%s|%s|%x", st.Plan.ID, stacks, app.ListFingerprint(st.List), h.Sum64())
}

// editStart is the list a call under the edit lock began at.
type editStart struct {
	key  string // listKey
	step int64  // the newest undo step
}

func (s *API) editStartLocked() editStart {
	st := s.boardState()
	if st == nil || st.Plan == nil {
		return editStart{}
	}
	return editStart{listKey(s.a, st), s.a.Store.LastStepID(st.Plan.ID, "undo")}
}

// shapeLocked is the open list now, after a call under the edit lock (by: ListShape.By).
func (s *API) shapeLocked(by string) *ListShape {
	defer s.a.UseStoredWorkspace()()
	staged, st, err := s.a.Staged()
	if err != nil {
		return nil
	}
	from := s.editFrom.key
	w := &ListShape{From: from, Key: listKey(s.a, st), By: by}
	if by == "edit" && w.Key != from && s.a.Store.StepsAfter(st.Plan.ID, "undo", s.editFrom.step) != 1 {
		w.By = ""
	}
	t := s.pageTable.Load()
	if t == nil || w.Key == "" {
		return w
	}
	unsaved := map[string]bool{}
	for _, c := range s.a.Unwritten(st) {
		unsaved[c.Entry.Key()] = true
	}
	for i, e := range st.List {
		if e.Instance == "" {
			w.On = append(w.On, "pkg:"+e.Missing)
		} else if at, ok := t.at[e.Instance]; ok {
			w.On = append(w.On, at)
		} else {
			return &ListShape{From: from, Key: w.Key, By: w.By} // a Mod the table does not hold
		}
		if unsaved[e.Key()] {
			w.OnUnsaved = append(w.OnUnsaved, i)
		}
	}
	for _, x := range staged {
		at, ok := t.at[x.Instance]
		if !ok {
			return &ListShape{From: from, Key: w.Key, By: w.By}
		}
		w.Stage = append(w.Stage, at)
	}
	w.Table, w.Groups = t.stamp, view.GroupsOf(st)
	return w
}

// boardRead notes the Mod table of a board the page gets: shapeLocked points into that one.
func (s *API) boardRead(b *Board) {
	if b == nil || b.BoardWire == nil {
		return
	}
	tables.Lock()
	defer tables.Unlock()
	for _, t := range tables.byStamp {
		if t.stamp == b.Table {
			s.pageTable.Store(t)
		}
	}
}
