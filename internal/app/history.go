package app

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// The history area (16 §2.5): the unsaved steps of the workspace (the undo and redo
// stacks) and the saved versions, so the player sees what u takes back and can jump.

// HistoryStep is one workspace edit.
type HistoryStep struct {
	Op      string
	Changes []loadout.Change // what the step did
	// Steps reaches the state this row stands for: n > 0 undoes n edits (the state before
	// this step), n < 0 redoes -n edits (the state after it).
	Steps int
	// ID is the step's row in its stack: StepToID goes to this row's state even when the
	// stacks changed since they were read (a row moves to the other stack with a new ID).
	ID int64
}

// History is the workspace's past and future edits and the saved versions.
type History struct {
	Redo     []HistoryStep    // the next redo first
	Undo     []HistoryStep    // the latest edit first
	Versions []*store.Version // newest first
}

// History reads the current plan's undo and redo stacks and versions.
func (a *App) History() (*History, error) {
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	h := &History{}
	// Each step holds a whole list: working out what 49 steps of a 1,143-Mod list changed
	// took 30–130 ms of a list switch (18 §2 "List switch"). The stacks change only with
	// the list, so the steps are kept while the stacks, the list and the index are as they
	// were.
	key := a.historyKey(st)
	if c, ok := a.histSteps[st.Plan.ID]; ok && key != "" && c.key == key {
		h.Undo, h.Redo = c.undo, c.redo
	} else if h.Undo, h.Redo, err = a.historySteps(st); err != nil {
		return nil, err
	} else if key != "" {
		if a.histSteps == nil {
			a.histSteps = map[int64]historySteps{}
		}
		a.histSteps[st.Plan.ID] = historySteps{key, h.Undo, h.Redo}
	}
	vs, err := a.Store.Versions(st.Plan.ID)
	if err != nil {
		return nil, err
	}
	h.Versions = vs
	return h, nil
}

// ClearHistory clears the open list's history (GitHub #123): its undo and redo steps and its
// saved versions but the newest, which says what is unsaved. The list, its staging and the
// game's files stay as they are. It returns how many steps and versions are no longer listed;
// dry only counts them. It cannot be undone.
func (a *App) ClearHistory(dry bool) (steps, versions int, err error) {
	unlock, err := a.lockLaunch()
	if err != nil {
		return 0, 0, err
	}
	defer unlock()
	st, err := a.Loadout()
	if err != nil {
		return 0, 0, err
	}
	p := st.Plan.ID
	steps = a.Store.StepCount(p, "undo") + a.Store.StepCount(p, "redo")
	versions = max(a.Store.VersionCount(p)-1, 0)
	if dry || steps+versions == 0 {
		return steps, versions, nil
	}
	// what still refers to an older version: where the list came from, an outside change not
	// answered yet, and the list ModsConfig.xml was last written with
	keep := []int{st.WS.OriginVersion, st.WS.Conflict}
	rs, err := a.resetRecords(p)
	if err != nil {
		return 0, 0, err
	}
	for _, r := range rs {
		keep = append(keep, r.Version, r.Base, r.Conflict)
	}
	var from, to int
	if _, err := fmt.Sscanf(a.Store.Meta(droppedKey(p)), "%d %d", &from, &to); err == nil {
		keep = append(keep, from, to)
	}
	written, err := a.Store.WrittenVersions(p)
	if err != nil {
		return 0, 0, err
	}
	if err := a.Store.ClearHistory(p, append(keep, written...)); err != nil {
		return 0, 0, err
	}
	delete(a.histSteps, p)
	return steps, versions, nil
}

// historySteps are the steps History keeps for a plan, with what they were worked out from.
type historySteps struct {
	key        string
	undo, redo []HistoryStep
}

// historyKey is what a plan's steps are worked out from: its stacks (rows are added and
// trimmed at the ends), the list and the index; "" when the stacks cannot be read.
func (a *App) historyKey(st *LoadoutState) string {
	stacks, err := a.Store.StepStacks(st.Plan.ID)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%s|%s|%s", stacks, ListFingerprint(st.List), a.Store.IndexKey())
}

func (a *App) historySteps(st *LoadoutState) (undo, redo []HistoryStep, err error) {
	us, err := a.Store.Steps(st.Plan.ID, "undo")
	if err != nil {
		return nil, nil, err
	}
	after := st.List
	for i, s := range us {
		before := st.readList(s.Entries)
		undo = append(undo, HistoryStep{Op: s.Op, Changes: loadout.Diff(before, after, st.LineageOf), Steps: i + 1, ID: s.ID})
		after = before
	}
	rs, err := a.Store.Steps(st.Plan.ID, "redo")
	if err != nil {
		return nil, nil, err
	}
	before := st.List
	for i, s := range rs {
		next := st.readList(s.Entries)
		redo = append(redo, HistoryStep{Op: s.Op, Changes: loadout.Diff(before, next, st.LineageOf), Steps: -(i + 1), ID: s.ID})
		before = next
	}
	return undo, redo, nil
}

// StepTo undoes (n > 0) or redoes (n < 0) |n| edits as one move through the history.
func (a *App) StepTo(n int) (*EditResult, error) {
	if n == 0 {
		return nil, fmt.Errorf("already there")
	}
	redo := n < 0
	if redo {
		n = -n
	}
	var first *EditResult
	var last *EditResult
	for i := 0; i < n; i++ {
		r, _, err := a.UndoRedo(redo)
		if err != nil {
			if last != nil {
				break // fewer steps than asked: stop at the end of the stack
			}
			return nil, err
		}
		if first == nil {
			first = r
		}
		last = r
	}
	last.Before = first.Before
	last.Changes = loadout.Diff(first.Before, last.State.List, last.State.LineageOf)
	return last, nil
}

// ErrHistoryChanged: the step a history row stands for is no longer where it was read.
var ErrHistoryChanged = errors.New("The history changed. Review it and try again.")

// StepToID goes to the state a history row stands for (07 §3.3): with redo false, the state
// before undo step id; with redo true, the state after redo step id. The steps are counted
// by their rows, not by position, so a stack that changed since it was shown never lands
// on another state: a step that is gone refuses before anything moves.
func (a *App) StepToID(id int64, redo bool) (*EditResult, error) {
	stack := "undo"
	if redo {
		stack = "redo"
	}
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	steps, err := a.Store.Steps(st.Plan.ID, stack)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(steps, func(s store.Step) bool { return s.ID == id }) {
		return nil, ErrHistoryChanged
	}
	var first, last *EditResult
	for {
		top, err := a.Store.PeekStep(st.Plan.ID, stack)
		if err != nil {
			return nil, err
		}
		if top == nil {
			if last == nil {
				return nil, ErrHistoryChanged
			}
			break // another window moved the stack meanwhile: stop where it ends
		}
		r, _, err := a.UndoRedo(redo)
		if err != nil {
			if last == nil {
				return nil, err
			}
			break
		}
		if first == nil {
			first = r
		}
		last = r
		if top.ID == id {
			break
		}
	}
	last.Before = first.Before
	last.Changes = loadout.Diff(first.Before, last.State.List, last.State.LineageOf)
	return last, nil
}

// VersionClock is the time layout for listing vs[i]: "15:04", or "15:04:05" when another
// version in vs was saved in the same minute, so versions saved one after another can be told
// apart (Linux VM re-check 2026-12-10: three versions listed as "v4 Dec 10 saved").
func VersionClock(vs []*store.Version, i int) string {
	m := vs[i].Created.Truncate(time.Minute)
	for j, v := range vs {
		if j != i && v.Created.Truncate(time.Minute).Equal(m) {
			return "15:04:05"
		}
	}
	return "15:04"
}
