package app

import (
	"sync"

	"github.com/ToumanLin/RimArcho/internal/store"
)

// stepAuthors tells the list edits of this program apart from those another RimArcho process
// made while it was open, so an undo that takes one of those back can say so (07 §3.1). Every
// session of the program shares it. What was in the history when it opened is the player's
// past, whoever wrote it.
type stepAuthors struct {
	mu   sync.Mutex
	from int64            // the newest step when the program opened
	own  map[int64]string // steps added since, with the list each keeps: a step's id is used again once it is gone
}

// newStepAuthors reads where the history stands.
func newStepAuthors(s *store.Store) *stepAuthors {
	return &stepAuthors{from: s.NewestStep(), own: map[int64]string{}}
}

// editWorkspace stores an edit and keeps its step as this program's. The caller holds the
// list lock.
func (a *App) editWorkspace(w *store.Workspace, before, op string, staged *string) error {
	last, err := a.Store.PeekStep(w.PlanID, "undo")
	if err != nil {
		return err
	}
	if err := a.Store.EditWorkspace(w, before, op, staged); err != nil {
		return err
	}
	// An edit that left everything as it was adds no step: the newest one is not its own.
	if now, err := a.Store.PeekStep(w.PlanID, "undo"); err == nil && now != nil && (last == nil || now.ID != last.ID) {
		a.ownStep(w.PlanID, "undo")
	}
	return nil
}

// ownStep notes the newest step of a stack as this program's.
func (a *App) ownStep(plan int64, stack string) {
	if a.steps == nil {
		return
	}
	step, err := a.Store.PeekStep(plan, stack)
	if err != nil || step == nil {
		return
	}
	a.steps.mu.Lock()
	defer a.steps.mu.Unlock()
	a.steps.own[step.ID] = step.Entries
}

// stepFromElsewhere: another process added step while this program was open.
func (a *App) stepFromElsewhere(step *store.Step) bool {
	if a.steps == nil || step.ID <= a.steps.from {
		return false
	}
	a.steps.mu.Lock()
	defer a.steps.mu.Unlock()
	entries, ok := a.steps.own[step.ID]
	return !ok || entries != step.Entries
}
