//go:build windows || cgo

package gui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// TestRule162161FAFrontendGuards: G05 the guide's branch refresh stops on a failed request
// (16 §2.16.1): testdata/rule16_216f-a-guards.mjs, run on its own so it needs no entry in
// frontendNodeSuites.
func TestRule162161FAFrontendGuards(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", "testdata/rule16_216f-a-guards.mjs")).CombinedOutput(); err != nil {
		t.Fatalf("rule16_216f-a-guards.mjs: %v\n%s", err, out)
	}
}

// TestRule162161FAPageReadersCloseAfterFiveMinutes: M07 a page reader closes after 5 unused
// minutes, and a use within them starts the 5 minutes again (16 §2.16.1).
func TestRule162161FAPageReadersCloseAfterFiveMinutes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var u idleUse
		var closed atomic.Int32 // the timer's goroutine writes it
		expire := func() {
			if u.due() {
				closed.Add(1)
				u.stop()
			}
		}
		u.touch(expire)
		time.Sleep(3 * time.Minute)
		u.touch(expire)
		time.Sleep(5*time.Minute - time.Second)
		synctest.Wait()
		if closed.Load() != 0 {
			t.Fatal("closed before 5 unused minutes")
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if closed.Load() != 1 {
			t.Fatal("not closed after 5 unused minutes")
		}
	})
}

// TestRule162161FAMaintenanceAttemptTimes: A08 GUI database maintenance makes its first attempt
// 1 min after the window is ready and then one every 30 min (16 §2.16.1).
func TestRule162161FAMaintenanceAttemptTimes(t *testing.T) {
	// A database path whose folder cannot exist: each attempt reaches the opening step (and
	// arms the memory releaser) and stops there without touching a database.
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(blocker, "sub", "archo.db")
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		s := &API{a: &app.App{Store: &store.Store{Path: dbPath}}, tasks: app.OpenTasks(""), branchCtx: ctx}
		defer func() { cancel(); s.autoWG.Wait() }() // also when a check fails
		s.free.on = true
		attempted := func() bool {
			s.free.mu.Lock()
			defer s.free.mu.Unlock()
			ran := s.free.timer != nil
			if ran {
				s.free.timer.Stop()
				s.free.timer = nil
			}
			return ran
		}
		s.startMaintenance()
		time.Sleep(time.Minute - time.Second)
		synctest.Wait()
		if attempted() {
			t.Fatal("attempt before 1 min")
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if !attempted() {
			t.Fatal("no attempt at 1 min")
		}
		time.Sleep(30*time.Minute - time.Second)
		synctest.Wait()
		if attempted() {
			t.Fatal("second attempt before 30 min")
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if !attempted() {
			t.Fatal("no second attempt 30 min later")
		}
	})
}
