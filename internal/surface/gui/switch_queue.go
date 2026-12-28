//go:build windows || cgo

package gui

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// switchWork is the window's worker on the Steam switch queue (11 §1, app.SwitchRunner). It
// lives as long as the queue has copies or the window is open, whichever ends first, and
// waits nearly all of that time: it holds no lock and blocks no other task meanwhile.
type switchWork struct {
	id   string // its row in Background tasks
	wake chan struct{}
	now  atomic.Bool                        // the player will not wait any longer
	pass atomic.Pointer[context.CancelFunc] // ends the pass under way
}

func (w *switchWork) poke(end bool) {
	if stop := w.pass.Load(); end && stop != nil {
		(*stop)()
	}
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// queueSteamSwitch adds copies to the queue and gets the worker going.
func (s *API) queueSteamSwitch(refs []string, batches []int64) (string, error) {
	s.mu.Lock()
	if s.needsClosed || s.creditClosed {
		s.mu.Unlock()
		return "", switchBusy()
	}
	a, err := s.detachedSessionLocked()
	s.mu.Unlock()
	if err != nil {
		return "", err
	}
	defer a.Close()
	if err := a.QueueSteamSwitch(refs, batches); err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.startSwitchQueueLocked()
}

// startSwitchQueueLocked starts the worker when the queue holds copies, or tells the one
// there is; it gives the row's task ID ("" without one).
func (s *API) startSwitchQueueLocked() (string, error) {
	if w := s.switchQueue; w != nil {
		w.poke(false)
		return w.id, nil
	}
	if s.needsClosed || s.creditClosed {
		return "", switchBusy()
	}
	items, err := s.a.SwitchQueue()
	if err != nil || len(items) == 0 {
		return "", err
	}
	a, err := s.detachedSessionLocked()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithCancel(s.branchCtx)
	w := &switchWork{wake: make(chan struct{}, 1)}
	w.id = s.tasks.Stand(view.TaskSteamQueue, "", func() error { cancel(); return nil })
	s.switchQueue = w
	s.tasks.Update(w.id, func(t *app.Task) { view.SwitchTask(t, app.SwitchStatus{Items: items}, "") })
	s.needsJobs.Add(1)
	go func() {
		defer s.needsJobs.Done()
		defer a.Close()
		defer cancel()
		s.runSwitchQueue(ctx, a, w)
	}()
	return w.id, nil
}

func (s *API) runSwitchQueue(ctx context.Context, a *app.App, w *switchWork) {
	r := app.NewSwitchRunner(a)
	r.Hold = s.launching.Load
	shown, trouble := "", ""
	why := func(phase string) string {
		if trouble == "" && (phase == app.SwitchPhaseRetry || phase == app.SwitchPhaseUpdates) {
			return r.Why()
		}
		return trouble
	}
	show := func(st app.SwitchStatus) {
		sig := fmt.Sprint(st.Phase, st.Items, why(st.Phase))
		if ctx.Err() != nil || sig == shown {
			return
		}
		shown = sig
		s.tasks.Update(w.id, func(t *app.Task) {
			view.SwitchTask(t, st, why(st.Phase))
			if st.Phase != app.SwitchPhaseCheck {
				t.State, t.Start = app.TaskQueued, 0
			} else if t.State != app.TaskRunning {
				t.State, t.Start = app.TaskRunning, time.Now().UnixMilli()
			}
		})
	}
	owed := false // copies were handed over, and the credit worker has not started yet
	for ctx.Err() == nil {
		pass, end := context.WithCancel(ctx)
		w.pass.Store(&end)
		if w.now.Swap(false) {
			trouble = "" // an earlier try's reason
			if err := a.SwitchNow(ctx); err != nil {
				trouble = view.ErrorText(err.Error())
			} else {
				owed = true
			}
		}
		st, err := r.Pass(pass, show)
		end()
		if st.Handed {
			owed = true
			s.invalidateInventory()
		}
		if owed {
			s.mu.Lock()
			_, e := s.startCreditLocked()
			owed = e != nil
			s.mu.Unlock()
		}
		if ctx.Err() != nil {
			break
		}
		if err != nil {
			// the queue and its copies are as they were: look again later
			items, _ := a.SwitchQueue()
			st = app.SwitchStatus{Phase: app.SwitchPhaseRetry, Items: items, Next: 30 * time.Second}
		}
		if st.Next == 0 {
			if s.endSwitchQueue(a, w) {
				return
			}
			continue
		}
		show(st)
		select {
		case <-ctx.Done():
		case <-w.wake:
		case <-time.After(st.Next):
		}
	}
	s.leaveSwitchQueue(a, r, w)
}

// endSwitchQueue ends the row of a finished queue; false: copies were added meanwhile.
func (s *API) endSwitchQueue(a *app.App, w *switchWork) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	items, err := a.SwitchQueue()
	for _, it := range items {
		if !it.Ended() {
			return false
		}
	}
	s.switchQueue = nil
	if err = errors.Join(err, a.ClearSwitchQueue()); err != nil {
		s.tasks.Finish(w.id, app.TaskFailed, view.Humanize(nil, err.Error()))
		return true
	}
	if len(items) == 0 {
		s.tasks.Drop(w.id) // another window worked it off or cancelled it
		return true
	}
	state, text := view.SwitchResult(items)
	s.tasks.Update(w.id, func(t *app.Task) { view.SwitchTask(t, app.SwitchStatus{Items: items}, "") })
	s.tasks.Finish(w.id, state, text)
	return true
}

// leaveSwitchQueue is the worker's end before the queue's: the player cancelled, or the
// window closes and the next one goes on.
func (s *API) leaveSwitchQueue(a *app.App, r *app.SwitchRunner, w *switchWork) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if s.tasks.StopAsked(w.id) {
		err := a.CancelSteamSwitch(ctx)
		s.tasks.Update(w.id, func(t *app.Task) {
			for i := range t.Items {
				if st := &t.Items[i].State; *st == app.ItemWait || *st == app.ItemRun {
					*st = app.ItemSkip
				}
			}
		})
		if err != nil {
			s.tasks.Finish(w.id, app.TaskFailed, view.Humanize(nil, err.Error()))
		} else {
			s.tasks.Finish(w.id, app.TaskStopped, view.T("Cancelled. The SteamCMD copies are kept"))
		}
	} else {
		_ = r.Closing(ctx) // what it could not take back, the next start settles
		s.tasks.Drop(w.id)
	}
	s.mu.Lock()
	s.switchQueue = nil
	if !s.needsClosed {
		_, _ = s.startSwitchQueueLocked() // copies added while it was being cancelled
	}
	s.mu.Unlock()
}

// switchNow is the waiting row's "now": Steam downloads the files again.
func (s *API) switchNow() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.switchQueue
	if w == nil {
		return "", errors.New(view.T("No task"))
	}
	w.now.Store(true)
	w.poke(true)
	return view.T("Switching now. Steam downloads the files again"), nil
}
