//go:build windows || cgo

package gui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule16SteamSwitch: 16 §2.16. The switch to Steam's cached copies runs once at a time,
// owns the credit workflow until it stops and can be cancelled from Background tasks.
func TestRule16SteamSwitch(t *testing.T) {
	e, s, _ := fixture(t)
	batch, instance := guiCreditBatch(t, e)
	ready := make(chan struct{})
	run := func(a *app.App, ctx context.Context, refs []string, progress func(int, int, string)) (string, error) {
		if a == s.a || !slices.Equal(refs, []string{instance}) {
			t.Error("wrong session or arguments")
		}
		progress(0, 1, "switch")
		close(ready)
		<-ctx.Done()
		return "", ctx.Err()
	}
	id, err := s.startSteamSwitch([]string{instance}, run)
	if err != nil || id == "" {
		t.Fatal(id, err)
	}
	defer s.tasks.Stop(id)
	<-ready
	if r := switchRow(s, id); r == nil || r.Kind != view.TaskSteamSwitch || len(r.Acts) == 0 || r.Acts[0].ID != "stop" {
		t.Fatal(r)
	}
	if _, err := s.StartSteamSwitch([]string{instance}, nil, false); err == nil {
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
	if r := switchRow(s, id); r == nil || r.State != app.TaskStopped {
		t.Fatal(r)
	}
}

func switchRow(s *API, id string) *view.TaskRow {
	for _, r := range s.Tasks().Rows {
		if r.ID == id {
			return &r
		}
	}
	return nil
}

// queueFixture is a window whose fake Steam client runs (on) and answers as subscribed and
// installed once asked; the queue takes one SteamCMD copy.
func queueFixture(t *testing.T) (s *API, instance string, on *atomic.Bool, asked *atomic.Int32) {
	t.Helper()
	e, s, _ := fixture(t)
	_, instance = guiCreditBatch(t, e)
	e.WriteFile(steamworks.LibCandidates(e.Game)[1], "not really a DLL")
	on, asked = &atomic.Bool{}, &atomic.Int32{}
	on.Store(true)
	size, files := int64(0), 0
	_ = filepath.WalkDir(filepath.Join(e.Root, "credit-mods", "8100"), func(p string, d os.DirEntry, err error) error {
		if st, e := d.Info(); err == nil && e == nil && !d.IsDir() {
			size, files = size+st.Size(), files+1
		}
		return err
	})
	s.mu.Lock()
	defer s.mu.Unlock()
	s.a.Now = time.Now
	s.a.SteamRunning = on.Load
	s.a.FreeSpace = func(string) int64 { return 1 << 40 }
	s.a.SteamWorker = func(_ string, args []string) (string, error) {
		state := uint32(steamworks.ItemInstalled)
		if args[0] == steamworks.Subscribe {
			asked.Add(1)
			return steamworks.ItemLine(8100, "ok", 5) + "\n" + steamworks.DoneLine(args[0], 1), nil
		}
		if asked.Load() > 0 {
			state |= steamworks.ItemSubscribed
		}
		return steamworks.StateLine(8100, state) + "\n" + steamworks.DoneLine(args[0], 1), nil
	}
	s.a.SwitchSetup = func(r *app.SwitchRunner) {
		r.Offline = func() bool { return !on.Load() }
		r.Remote = func(_ context.Context, ids []string) (map[string]scan.ACFItem, error) {
			return map[string]scan.ACFItem{"8100": {Manifest: "77", TimeUpdated: 1790000000, Size: size}}, nil
		}
		r.Verify = func(_ context.Context, _, _ string, manifest uint64) (app.SwitchVerified, error) {
			return app.SwitchVerified{Manifest: manifest, Files: files, Bytes: size}, nil
		}
	}
	return s, instance, on, asked
}

func waitRow(t *testing.T, s *API, what string, ok func(r view.TaskRow) bool) view.TaskRow {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		for _, r := range s.Tasks().Rows {
			if r.Kind == view.TaskSteamQueue && ok(r) {
				return r
			}
		}
	}
	t.Fatal(what, s.Tasks().Rows)
	return view.TaskRow{}
}

// TestRule16SwitchQueueRow: 16 §2.16, 11 §1. The queue is one waiting row that neither the
// sidebar's count nor the automatic checks wait for. It survives the window: closing takes
// the row away without an end, and the next window goes on by itself up to the hand-over.
func TestRule16SwitchQueueRow(t *testing.T) {
	s, instance, on, asked := queueFixture(t)
	id, err := s.StartSteamSwitch([]string{instance}, nil, true)
	if err != nil || id == "" {
		t.Fatal(id, err)
	}
	ready := func(r view.TaskRow) bool { return strings.HasPrefix(r.Line, "Ready.") }
	r := waitRow(t, s, "ready", ready)
	if r.Group != "queue" || !hasAct(r, "stop") || !hasAct(r, "now") || hasAct(r, "up") {
		t.Fatal(r)
	}
	if p := s.Tasks(); p.Queued != 0 || p.Running != 0 {
		t.Fatal("counted as work", p.Queued, p.Running)
	}
	if again, err := s.StartSteamSwitch([]string{instance}, nil, true); err != nil || again != id {
		t.Fatal("a second row", again, err)
	}
	s.Close()
	for _, r := range s.Tasks().Rows {
		if r.Kind == view.TaskSteamQueue {
			t.Fatal("row left by the closed window", r)
		}
	}
	next := NewAPI(s.a, func(string, any) {})
	next.analyzeSettle = time.Hour
	t.Cleanup(next.Close)
	waitRow(t, next, "ready again", ready)
	on.Store(false)
	waitRow(t, next, "in place", func(r view.TaskRow) bool { return strings.HasPrefix(r.Line, "Files in place.") && !hasAct(r, "now") })
	on.Store(true)
	r = waitRow(t, next, "handed over", func(r view.TaskRow) bool { return r.State == app.TaskDone })
	if asked.Load() != 1 || len(r.Items) != 1 || r.Items[0].State != app.ItemOK {
		t.Fatal(asked.Load(), r)
	}
}

// TestRule16SwitchQueueCancel: 16 §2.16, 11 §1. Cancel empties the queue; "switch now" gives
// it to the credit worker instead of waiting any longer.
func TestRule16SwitchQueueCancel(t *testing.T) {
	for _, act := range []string{"stop", "now"} {
		t.Run(act, func(t *testing.T) {
			s, instance, _, asked := queueFixture(t)
			id, err := s.StartSteamSwitch([]string{instance}, nil, true)
			if err != nil {
				t.Fatal(err)
			}
			waitRow(t, s, "ready", func(r view.TaskRow) bool { return hasAct(r, "now") && strings.HasPrefix(r.Line, "Ready.") })
			if _, err := s.TaskAct(act, []string{id}, ""); err != nil {
				t.Fatal(err)
			}
			want := map[string]string{"stop": app.TaskStopped, "now": app.TaskDone}[act]
			r := waitRow(t, s, act, func(r view.TaskRow) bool { return r.State == want })
			if act == "stop" && (r.Items[0].State != app.ItemSkip || hasAct(r, "resume")) {
				t.Fatal(r)
			}
			s.mu.Lock()
			items, err := s.a.SwitchQueue()
			pending, e := s.a.CreditPending()
			s.mu.Unlock()
			if err = errors.Join(err, e); err != nil || len(items) != 0 {
				t.Fatal(items, err)
			}
			if act == "stop" && (asked.Load() != 0 || len(pending) != 0) {
				t.Fatal("cancelled, yet", asked.Load(), pending)
			}
			if act == "now" && len(pending) != 1 && asked.Load() == 0 {
				t.Fatal("not with the credit worker", pending)
			}
		})
	}
}
