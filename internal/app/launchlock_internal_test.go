package app

import (
	"encoding/json"
	"errors"
	testhide "github.com/ToumanLin/RimArcho/internal/testkit/hide"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/store"
)

func TestCreditLaunchLockHelper(t *testing.T) {
	home := os.Getenv("RIMARCHO_TEST_LAUNCH_LOCK")
	if home == "" {
		return
	}
	a := &App{Home: home, Now: time.Now, launchWaitLimit: 100 * time.Millisecond}
	// Launch and list writes must refuse before they can read or mutate saved state.
	if _, err := a.LaunchWith(false, false); err == nil || !strings.Contains(err.Error(), "another launch") {
		t.Fatalf("launch bypassed process lock: %v", err)
	}
	if _, err := a.lockLaunch(); err == nil {
		t.Fatal("handoff bypassed process lock")
	}
	if err := a.sync(&LoadoutState{}); err == nil {
		t.Fatal("list sync bypassed process lock")
	}
	if _, err := a.SaveWith(false, false); err == nil {
		t.Fatal("list save bypassed process lock")
	}
	if _, _, err := a.UndoRedo(false); err == nil {
		t.Fatal("undo bypassed process lock")
	}
	if _, err := a.Stage(nil); err == nil {
		t.Fatal("staging bypassed process lock")
	}
	if err := a.editPlan(&store.Plan{}, &store.Workspace{}, nil, nil, "edit"); err == nil {
		t.Fatal("plan edit bypassed process lock")
	}

	if _, err := a.LaunchPackWith("fixture", false, false); err == nil || !strings.Contains(err.Error(), "another launch") {
		t.Fatalf("pack launch bypassed process lock: %v", err)
	}
}

func TestCreditLaunchLockAcrossProcesses(t *testing.T) {
	t.Parallel()
	a := &App{Home: t.TempDir()}
	unlock, err := a.lockLaunch()
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	cmd := testhide.Cmd(exec.Command(os.Args[0], "-test.run=^TestCreditLaunchLockHelper$", "-test.count=1"))
	cmd.Env = append(os.Environ(), "RIMARCHO_TEST_LAUNCH_LOCK="+a.Home)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("cross-process exclusion: %v\n%s", err, out)
	}
}

func TestLaunchWaitAcquiresReleasedLock(t *testing.T) {
	home := t.TempDir()
	held, release := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() {
		a := &App{Home: home}
		unlock, err := a.lockLaunch()
		if err != nil {
			done <- err
			close(held)
			return
		}
		close(held)
		<-release
		unlock()
		done <- nil
	}()
	<-held
	a := &App{Home: home, Now: time.Now, launchWaitLimit: time.Second}
	notices := 0
	a.LaunchWait = func(text string) {
		if text != "waiting for background replacement to finish" {
			t.Errorf("notice %q", text)
		}
		notices++
		close(release)
	}
	unlock, err := a.waitLaunch()
	if err != nil {
		t.Fatal(err)
	}
	unlock()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if notices != 1 {
		t.Fatalf("waiting notices %d", notices)
	}
}

func TestBusyMessageHelper(t *testing.T) {
	home := os.Getenv("RIMARCHO_TEST_BUSY")
	if home == "" {
		return
	}
	a := &App{Home: home, Now: time.Now, launchWaitLimit: 100 * time.Millisecond}
	_, err := a.lockLaunch()
	want := "busy: a test run of plan:Colony (Game Config main) (process " + os.Getenv("RIMARCHO_TEST_BUSY_PID") + ") has been running since "
	if err == nil || !strings.HasPrefix(err.Error(), want) || !strings.Contains(err.Error(), " and ends by ") {
		t.Fatalf("busy message: %v", err)
	}
	if err := a.sync(&LoadoutState{}); err == nil || !strings.Contains(err.Error(), "a test run of plan:Colony") {
		t.Fatalf("list sync: %v", err)
	}
}

// TestBusyMessage: a call the launch lock refuses names the long task that holds it, when it
// started and when it ends at the latest; after the task the record is gone (14 §1 "Busy").
func TestBusyMessage(t *testing.T) {
	t.Parallel()
	a := &App{Home: t.TempDir()}
	unlock, err := a.lockLaunch()
	if err != nil {
		t.Fatal(err)
	}
	clear := a.markBusy(busyTestRun, "a test run of plan:Colony (Game Config main)", time.Now().Add(10*time.Minute))
	cmd := testhide.Cmd(exec.Command(os.Args[0], "-test.run=^TestBusyMessageHelper$", "-test.count=1"))
	cmd.Env = append(os.Environ(), "RIMARCHO_TEST_BUSY="+a.Home, "RIMARCHO_TEST_BUSY_PID="+strconv.Itoa(os.Getpid()))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("busy message across processes: %v\n%s", err, out)
	}
	clear()
	unlock()
	if _, ok := readBusy(a.Home); ok {
		t.Fatal("busy.json left after the task")
	}
	// A record of a killed holder, past its limit, is not shown.
	stale := &App{Home: a.Home}
	stale.markBusy(busyTestRun, "a test run of plan:Old", time.Now().Add(-time.Hour))
	if err := busyError(a.Home, os.ErrExist); !strings.HasPrefix(err.Error(), "busy: another launch") {
		t.Fatalf("stale record: %v", err)
	}
}

// TestRule14BusyRecordRefusesListChanges: while a test run's process runs, every call that
// changes a list refuses and names the run, even when the run holds no lock this process can
// see (started in another signed-in session, whose launch lock is its own): its busy.json
// record is enough. A record of this process, or of a process that has exited, refuses
// nothing (14 §1 "Busy"; V2 run of 1.1.11: MCP undo changed the list a 1.7 test run used).
func TestRule14BusyRecordRefusesListChanges(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	write := func(pid int) {
		t.Helper()
		h := LockHolder{Task: "a test run of plan:Colony (Game Config 1.7)", Kind: busyTestRun, PID: pid, Started: time.Now(), Until: time.Now().Add(10 * time.Minute)}
		b, err := json.Marshal(h)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, busyFile), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(os.Getppid()) // a live process other than this one, holding no lock here
	a := &App{Home: home, Now: time.Now, launchWaitLimit: 100 * time.Millisecond}
	refused := func(what string, err error) {
		t.Helper()
		var busy *ErrBusy
		if !errors.As(err, &busy) || !strings.Contains(err.Error(), "a test run of plan:Colony (Game Config 1.7)") {
			t.Errorf("%s while a test run uses the list: %v", what, err)
		}
	}
	_, err := a.lockLaunch()
	refused("launch lock", err)
	_, _, err = a.UndoRedo(false)
	refused("undo", err)
	_, _, err = a.UndoRedo(true)
	refused("redo", err)
	_, err = a.StepTo(2)
	refused("undo 2", err)
	_, err = a.Enable([]string{"x"}, Placement{})
	refused("enable", err)
	_, err = a.Stage(nil)
	refused("stage", err)
	_, err = a.SaveWith(false, false)
	refused("save", err)
	_, _, err = a.Checkout("1")
	refused("checkout", err)
	_, _, err = a.RemovePlan("Colony")
	refused("plan remove", err)
	refused("plan edit", a.editPlan(&store.Plan{}, &store.Workspace{}, nil, nil, "edit"))

	// The record of this process (its own sessions are kept apart by the lock itself) and of
	// an exited process leave the lock free.
	for _, pid := range []int{os.Getpid(), exitedPID(t)} {
		write(pid)
		unlock, err := a.lockLaunch()
		if err != nil {
			t.Fatalf("record of process %d: %v", pid, err)
		}
		unlock()
	}
}

// exitedPID is the process ID of a process that has exited.
func exitedPID(t *testing.T) int {
	t.Helper()
	cmd := testhide.Cmd(exec.Command(os.Args[0], "-test.run=^$", "-test.count=1"))
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	return cmd.Process.Pid
}

// A session has one caller at a time, but a TUI can still reach it from two goroutines (its
// test stand-in for the analysis child runs App.Analyze beside a page read). The nesting count
// must stay consistent then: under -race the unguarded count was a data race (CI, 1.1.7).
// The lock is bound on this goroutine first, so the workers only move the count above one and
// the OS lock, which Windows ties to its thread, is taken and released here.
func TestLaunchDepthFromTwoGoroutines(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	lock, err := LockWorkspace(home, nil)
	if err != nil {
		t.Fatal(err)
	}
	a := &App{Home: home}
	release := lock.Bind(a)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 200 {
				unlock, err := a.lockLaunch()
				if err != nil {
					t.Error(err)
					return
				}
				unlock()
			}
		}()
	}
	wg.Wait()
	if !a.launchHeld() {
		t.Fatal("the workers released the bound lock")
	}
	release()
	if a.launchHeld() {
		t.Fatal("still held after the bound release")
	}
	other := &App{Home: home}
	unlock, err := other.tryLaunch()
	if err != nil {
		t.Fatalf("the lock was not released: %v", err)
	}
	unlock()
}
