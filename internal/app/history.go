package app

import (
	"errors"
	"fmt"
	"slices"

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
	undo, err := a.Store.Steps(st.Plan.ID, "undo")
	if err != nil {
		return nil, err
	}
	after := st.List
	for i, s := range undo {
		before := st.readList(s.Entries)
		h.Undo = append(h.Undo, HistoryStep{Op: s.Op, Changes: loadout.Diff(before, after, st.LineageOf), Steps: i + 1, ID: s.ID})
		after = before
	}
	redo, err := a.Store.Steps(st.Plan.ID, "redo")
	if err != nil {
		return nil, err
	}
	before := st.List
	for i, s := range redo {
		next := st.readList(s.Entries)
		h.Redo = append(h.Redo, HistoryStep{Op: s.Op, Changes: loadout.Diff(before, next, st.LineageOf), Steps: -(i + 1), ID: s.ID})
		before = next
	}
	vs, err := a.Store.Versions(st.Plan.ID)
	if err != nil {
		return nil, err
	}
	h.Versions = vs
	return h, nil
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
var ErrHistoryChanged = errors.New("the history changed; review it and try again")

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
