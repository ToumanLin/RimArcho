//go:build windows || cgo

package gui

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule16SteamSwitch: 16 §2.16. The Steam wait prompts once, owns the credit
// workflow until it stops and remains cancellable from Background tasks.
func TestRule16SteamSwitch(t *testing.T) {
	e, s, _ := fixture(t)
	batch, _ := guiCreditBatch(t, e)
	ready := make(chan struct{}, 2)
	s.setEmit(func(name string, _ any) {
		if name == "steam-switch-ready" {
			ready <- struct{}{}
		}
	})
	run := func(a *app.App, ctx context.Context, refs []string, batches []int64, reuse bool, progress func(int, int, string)) (string, error) {
		if a == s.a || len(refs) != 0 || len(batches) != 1 || batches[0] != batch || !reuse {
			t.Error("wrong session or arguments")
		}
		progress(0, 1, "seed")
		progress(0, 1, "start-steam")
		progress(0, 1, "start-steam")
		<-ctx.Done()
		return "", ctx.Err()
	}
	id, err := s.startSteamSwitch(nil, []int64{batch}, true, run)
	if err != nil || id == "" {
		t.Fatal(id, err)
	}
	defer s.tasks.Stop(id)
	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		t.Fatal("no ready event")
	}
	found := false
	for _, r := range s.Tasks().Rows {
		if r.ID == id && r.Kind == view.TaskSteamSwitch && strings.Contains(r.Line, "OPEN STEAM NOW") && strings.Contains(r.Line, "90") && len(r.Acts) > 0 && r.Acts[0].ID == "stop" {
			found = true
		}
	}
	if !found {
		t.Fatal(s.Tasks().Rows)
	}
	if _, err := s.StartSteamSwitch(nil, []int64{batch}, true); err == nil {
		t.Fatal("parallel switch")
	}
	if p, err := s.CreditPrompt(); err != nil || p != nil {
		t.Fatal(p, err)
	}
	if _, err := s.CreditAnswer([]int64{batch}, false); err == nil {
		t.Fatal("dismissed while switching")
	}
	if err := s.tasks.Stop(id); err != nil {
		t.Fatal(err)
	}
	s.needsJobs.Wait()
	if len(ready) != 0 {
		t.Fatal("duplicate prompt")
	}
	for _, r := range s.Tasks().Rows {
		if r.ID == id && r.State == app.TaskStopped {
			return
		}
	}
	t.Fatal(s.Tasks().Rows)
}
