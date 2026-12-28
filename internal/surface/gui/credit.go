//go:build windows || cgo

package gui

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/perftrace"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// CreditPrompt is safe to poll at game exit or window focus. null means defer;
// repeated reads return the same prompt until CreditAnswer commits the answer.
func (s *API) CreditPrompt() (*app.CreditPromptData, error) {
	defer perftrace.Span("CreditPrompt")()
	s.mu.Lock()
	if s.busy[view.TaskSteamSwitch] {
		s.mu.Unlock()
		return nil, nil
	}
	a, err := s.a.ReadSession()
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	defer a.Close()
	p, err := a.CreditPrompt()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy[view.TaskSteamSwitch] {
		return nil, nil
	}
	return p, err
}

type CreditAnswerResult struct {
	BatchIDs []int64 `json:"batchIDs"`
	State    string  `json:"state"`
	TaskID   string  `json:"taskID"`
}

func (s *API) CreditAnswer(batchIDs []int64, replace bool) (*CreditAnswerResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy[view.TaskSteamSwitch] {
		return nil, switchBusy()
	}
	if err := s.a.CreditAnswer(batchIDs, replace); err != nil {
		return nil, err
	}
	r := &CreditAnswerResult{BatchIDs: batchIDs, State: "dismissed", TaskID: ""}
	if replace {
		r.State = "replacing"
		id, err := s.startCreditLocked()
		if err != nil {
			return nil, err
		}
		r.TaskID = id
		if id == "" {
			r.State = "done"
		}
	}
	return r, nil
}

// The SQLite batch/item checkpoint owns recovery; tasks.json is only the display.
// There is one runner per window. A stop preserves obligations and subscriptions;
// resume from tasks (or the next application start) creates a new display task.
func (s *API) startCreditLocked() (string, error) {
	if s.busy[view.TaskSteamSwitch] {
		return "", switchBusy()
	}
	if s.creditClosed {
		return "", fmt.Errorf("window is closing")
	}
	if s.creditID != "" {
		return s.creditID, nil
	}
	items, err := s.a.CreditPending()
	if err != nil {
		return "", err
	}
	if len(items) == 0 {
		return "", nil
	}
	a, err := s.a.ReadSession()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithCancel(context.Background())
	id := s.tasks.Begin(view.TaskCreditReplace, view.T("SteamCMD mods"), func() error { cancel(); return nil })
	s.creditID, s.creditCancel = id, cancel
	s.creditWG.Add(1)
	go s.runCredit(ctx, a, id)
	return id, nil
}

func (s *API) runCredit(ctx context.Context, a *app.App, id string) {
	defer s.creditWG.Done()
	defer a.Close()
	defer func() {
		s.mu.Lock()
		if s.creditID == id {
			s.creditID = ""
			s.creditCancel = nil
		}
		s.mu.Unlock()
	}()
	batches := map[int64]bool{}
	// Do not pause on a previous run's checkpoint before checking Steam
	// again. An unrelated batch must still be allowed to make progress.
	checked := map[store.CreditItem]bool{}
	finish := func(state, text string) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if !s.creditClosed {
			s.tasks.Finish(id, state, text)
		}
	}
	progress := func(active *store.CreditItem) ([]app.TaskItem, int, int, error) {
		s.mu.Lock()
		closed := s.creditClosed
		s.mu.Unlock()
		if closed {
			return nil, 0, 0, context.Canceled
		}
		return s.creditProgress(a, id, batches, active)
	}
	for {
		if ctx.Err() != nil || s.tasks.StopAsked(id) {
			finish(app.TaskStopped, view.T("Replacement paused · Steam subscriptions kept"))
			return
		}
		pending, err := a.CreditPending()
		if err != nil {
			finish(app.TaskFailed, view.ErrorText(err.Error()))
			return
		}
		for _, it := range pending {
			batches[it.BatchID] = true
		}
		if _, _, _, err := progress(nil); err != nil {
			finish(app.TaskFailed, view.ErrorText(err.Error()))
			return
		}
		if err := a.CreditStep(func(it store.CreditItem) (string, error) {
			s.mu.Lock()
			scanning := s.busy["scan"]
			s.mu.Unlock()
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			if scanning {
				return "", app.CreditWait("Waiting for scan")
			}
			for _, t := range s.tasks.List() {
				if t.Lane == app.LaneFiles && t.State == app.TaskRunning {
					return "", app.CreditWait("Waiting for file task")
				}
			}
			result, err := a.ReplaceCreditItem(it)
			s.invalidateInventory()
			return result, err
		}, app.CreditCallbacks{
			Context:  ctx,
			Paused:   checked,
			Stopped:  func() bool { return ctx.Err() != nil || s.tasks.StopAsked(id) },
			Progress: func(it store.CreditItem) { progress(&it) },
		}); err != nil {
			finish(app.TaskFailed, view.ErrorText(err.Error()))
			return
		}
		rows, done, failed, err := progress(nil)
		if err != nil {
			finish(app.TaskFailed, view.ErrorText(err.Error()))
			return
		}

		if done == len(rows) || len(checked) > 0 {
			// An answer can add another batch while a Steam worker is running. Finish
			// atomically with clearing the runner so that answer cannot lose its wakeup.
			s.mu.Lock()
			latest, err := a.CreditPending()
			if err != nil {
				s.mu.Unlock()
				finish(app.TaskFailed, view.ErrorText(err.Error()))
				return
			}
			more, paused := false, false
			for _, it := range latest {
				if !it.Terminal() {
					if checked[it] {
						paused = true
						continue
					}
					more = true
					break
				}
			}
			if !more {
				s.creditID = ""
				s.creditCancel = nil
			}
			s.mu.Unlock()
			if !more && paused {
				finish(app.TaskStopped, view.T("Subscribe manually in Steam if needed, then resume the task. Local copies kept."))
				return
			}
			if more && done == len(rows) {
				continue
			}
			if !more {
				state := app.TaskDone
				if failed > 0 {
					state = app.TaskPartial
					if failed == done {
						state = app.TaskFailed
					}
				}
				finish(state, view.T("Replacement finished. See each item's result."))
				return
			}
		}
		timer := time.NewTimer(15 * time.Second)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
		case <-timer.C:
		}
	}
}

func creditResultText(result string) string {
	// The raw results are written by app/creditreplace.go; each maps to its interface key.
	for _, p := range []struct{ raw, key string }{
		{"Workshop copy cannot be loaded in %s; shared lists unchanged", "Workshop copy cannot be loaded in %s · shared lists unchanged"},
		{"staging list %s is unreadable; repair it before replacing", "Staging list %s is unreadable. Repair it before replacing."},
	} {
		parts := strings.SplitN(p.raw, "%s", 2)
		reason := strings.TrimPrefix(result, "retained: ")
		if strings.HasPrefix(reason, parts[0]) && strings.HasSuffix(reason, parts[1]) {
			name := strings.TrimSuffix(strings.TrimPrefix(reason, parts[0]), parts[1])
			return view.T("retained: ") + view.Tf(p.key, name)
		}
	}

	if strings.HasPrefix(result, "failed:") {
		parts := strings.SplitN(result, "; ", 3)
		code, err := strconv.Atoi(strings.TrimPrefix(parts[0], "failed:"))
		if err == nil {
			parts[0] = view.T(app.WorkshopResultText(code)) + " (" + parts[0] + ")"
		}
		if len(parts) > 1 {
			parts[1] = view.T("SteamCMD copy retained")
		}
		return strings.Join(parts, "; ")
	}
	for _, prefix := range []string{"retained: ", "waiting to retry: "} {
		if strings.HasPrefix(result, prefix) {
			return view.T(prefix) + view.T(strings.TrimPrefix(result, prefix))
		}
	}
	if parts := strings.SplitN(result, "; texture records", 2); len(parts) == 2 {
		return view.T(parts[0]) + "; " + view.T("texture records"+parts[1])
	}
	return view.T(result)
}

// Publish after every item checkpoint, including subscription confirmation and
// retry scheduling, so a slow Steam batch does not hide its completed work.
func (s *API) creditProgress(a *app.App, id string, batches map[int64]bool, active *store.CreditItem) ([]app.TaskItem, int, int, error) {
	rows := []app.TaskItem{}
	done, failed := 0, 0
	for batchID := range batches {
		items, err := a.Store.CreditItems(batchID)
		if err != nil {
			return nil, 0, 0, err
		}
		for _, it := range items {
			state := app.ItemWait
			if it.Terminal() {
				done++
				state = app.ItemOK
			}
			if it.State == "failed" {
				failed++
				state = app.ItemFail
			}
			if active != nil && active.BatchID == it.BatchID && active.WorkshopID == it.WorkshopID && !it.Terminal() && it.NextAttempt <= a.Now().Unix() {
				state = app.ItemRun
			}
			rows = append(rows, app.TaskItem{Ref: it.InstanceID, Name: it.Name, State: state, Why: creditResultText(it.Result)})
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Ref < rows[j].Ref })
	s.tasks.Update(id, func(t *app.Task) {
		t.Items, t.Done, t.Total = rows, done, len(rows)
		t.Phase = view.T("Waiting for Steam or a safe time to replace")
		if active != nil && !active.Terminal() && active.NextAttempt <= a.Now().Unix() {
			t.Phase = view.Tf("Replacing %s", active.Name)
		}
	})
	return rows, done, failed, nil
}
