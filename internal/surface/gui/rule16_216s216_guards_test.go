//go:build windows || cgo

package gui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.16 (queues table, Steam row): the Steam queue runs one task at a time, and each item is
// checked before anything goes to Steam: an item that fails the check fails alone and never reaches
// the Steam worker, while the rest of the task still goes through.
func TestRule16216SteamQueueOneTaskAndCheckFirst(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	e.App.TrashFunc = os.RemoveAll
	for _, id := range []string{"9001", "9002"} {
		e.AddWorkshop(id, testkit.Sample("tester.m"+id, "Mod "+id))
	}
	e.MustRun("scan")
	e.WriteFile(filepath.Join(e.Game, steamworks.LibName), "fake")
	var mu sync.Mutex
	active, most := 0, 0
	var seen []string
	entered := make(chan struct{}, 16)
	release := make(chan struct{})
	e.App.SteamWorker = func(_ string, args []string) (string, error) {
		mu.Lock()
		active++
		most = max(most, active)
		seen = append(seen, args...)
		mu.Unlock()
		entered <- struct{}{}
		<-release
		mu.Lock()
		active--
		mu.Unlock()
		var lines []string
		for _, id := range args[1:] {
			n, _ := strconv.ParseUint(id, 10, 64)
			lines = append(lines, steamworks.ItemLine(n, "ok", 1))
		}
		return strings.Join(append(lines, steamworks.DoneLine(args[0], len(args)-1)), "\n"), nil
	}
	if _, err := api.LibraryDo(view.LibResub, []string{"no.such.mod", "ws:9001"}); err != nil {
		t.Fatal(err)
	}
	for deadline, waiting := time.Now().Add(workLimit), true; waiting; {
		select {
		case <-entered:
			waiting = false
		case <-time.After(20 * time.Millisecond):
			for _, r := range api.Tasks().Rows {
				if r.Kind == view.LibResub && r.Group != "run" && r.Group != "queue" {
					t.Fatalf("the task ended without the checked item reaching Steam: %+v", r)
				}
			}
			if time.Now().After(deadline) {
				t.Fatal("the first task never reached Steam")
			}
		}
	}
	if _, err := api.LibraryDo(view.LibResub, []string{"ws:9002"}); err != nil {
		t.Fatal(err)
	}
	// while the first task waits for Steam, the second stays queued
	for end := time.Now().Add(500 * time.Millisecond); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		running := 0
		for _, r := range api.Tasks().Rows {
			if r.Kind == view.LibResub && r.Group == "run" {
				running++
			}
		}
		if running > 1 {
			t.Fatalf("two Steam tasks run at once: %+v", api.Tasks().Rows)
		}
	}
	close(release)
	var rows []view.TaskRow
	for deadline := time.Now().Add(workLimit); ; time.Sleep(10 * time.Millisecond) {
		rows = rows[:0]
		busy := false
		for _, r := range api.Tasks().Rows {
			if r.Kind != view.LibResub {
				continue
			}
			busy = busy || r.Group == "run" || r.Group == "queue"
			rows = append(rows, r)
		}
		if !busy && len(rows) == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("tasks did not end: %+v", rows)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if most != 1 {
		t.Fatalf("%d Steam calls at once", most)
	}
	for _, a := range seen {
		if strings.Contains(a, "no.such") {
			t.Fatalf("an item that failed its check reached Steam: %v", seen)
		}
	}
	for _, r := range rows {
		for _, it := range r.Items {
			want := app.ItemOK
			if it.Ref == "no.such.mod" {
				want = app.ItemFail
			}
			if it.State != want {
				t.Fatalf("%s: %s, want %s (%+v)", it.Ref, it.State, want, r)
			}
		}
	}
}

// rule16s216StopAfter is a BatchCalls whose Stopped turns true from its n-th call on and that
// counts the items reported done.
// 16 §2.16.1 S08: while Steam downloads a resubscribe, a stop request is checked every 100 ms,
// so the watching worker is closed well within a second.
func TestRule162161WatchStopIsPrompt(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	e.App.TrashFunc = os.RemoveAll
	e.WriteFile(filepath.Join(e.Game, steamworks.LibName), "fake")
	e.App.SteamWorker = func(_ string, args []string) (string, error) { return "ITEM 1001 ok 1\nDONE " + args[0] + " 1", nil }
	watching := make(chan struct{})
	cancelled := make(chan time.Time, 1)
	e.App.SteamWorkerStream = func(ctx context.Context, _ string, _ []string, line func(string)) error {
		close(watching)
		<-ctx.Done()
		cancelled <- time.Now()
		return ctx.Err()
	}
	if _, err := api.LibraryDo(view.LibResub, []string{"ws:1001"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-watching:
	case <-time.After(workLimit):
		t.Fatal("never watched the download")
	}
	stop := time.Now()
	if _, err := api.TaskAct("stop", []string{api.Tasks().Rows[0].ID}, ""); err != nil {
		t.Fatal(err)
	}
	select {
	case at := <-cancelled:
		if d := at.Sub(stop); d > 700*time.Millisecond {
			t.Fatalf("the watch closed %v after the stop", d)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("stop did not close the watch")
	}
	endedTask(t, api, view.LibResub)
}

// 16 §2.16.1 M06: the subscription read session closes after 5 unused minutes, not sooner.
func TestRule162161SubscriptionReaderIdleFiveMinutes(t *testing.T) {
	t.Parallel()
	_, api, _ := fixture(t)
	if _, err := api.SubscriptionsPage(true, ""); err != nil {
		t.Fatal(err)
	}
	age := func(d time.Duration) {
		api.subRead.mu.Lock()
		api.subRead.used = time.Now().Add(-d)
		api.subRead.mu.Unlock()
		api.expireSubscriptions()
	}
	age(4*time.Minute + 50*time.Second)
	api.subRead.mu.Lock()
	kept := api.subRead.lib != nil
	api.subRead.mu.Unlock()
	if !kept {
		t.Fatal("the reader closed before 5 unused minutes")
	}
	age(5*time.Minute + time.Second)
	api.subRead.mu.Lock()
	defer api.subRead.mu.Unlock()
	if api.subRead.lib != nil {
		t.Fatal("the reader stayed open past 5 unused minutes")
	}
}

// 16 §2.16.1 M08: WebView2's memory target goes low after 1 minute in the background or 3
// minutes in front without input, once Archo is asleep (js/archo.js NAP, 2 minutes; the behaviour around these waits: TestMemoryTargetFollowsWindow,
// TestMemoryTargetIdleInFront, which shorten them).
func TestRule162161MemoryTargetWaits(t *testing.T) {
	if backgroundLow != time.Minute || idleLow != 3*time.Minute {
		t.Fatalf("low after %v in the background and %v idle in front, want 1 min and 3 min", backgroundLow, idleLow)
	}
}

func rule16s216StopAfter(n int) (app.BatchCalls, func() int) {
	var mu sync.Mutex
	asked, done := 0, 0
	return app.BatchCalls{
		Stopped: func() bool { mu.Lock(); defer mu.Unlock(); asked++; return asked >= n },
		Start:   func(int) {},
		Done:    func(int, error) { mu.Lock(); done++; mu.Unlock() },
	}, func() int {
		mu.Lock()
		defer mu.Unlock()
		return done
	}
}

// 16 §2.16 (Speed): folder moves and unsubscribes run in batches, and stopping takes effect
// during the checks, between folders and between Steam batches.
func TestRule16216BatchStopsBetweenFoldersChecksAndSteamBatches(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	e.App.TrashFunc = os.RemoveAll
	var refs []string
	for n := 0; n < steamChunk+1; n++ {
		id := fmt.Sprint(9100 + n)
		e.AddWorkshop(id, testkit.Sample("tester.s"+id, "Stop "+id))
		refs = append(refs, "ws:"+id)
	}
	e.MustRun("scan")
	e.WriteFile(filepath.Join(e.Game, steamworks.LibName), "fake")
	var mu sync.Mutex
	var calls [][]string
	stopNow := false
	e.App.SteamWorker = func(_ string, args []string) (string, error) {
		mu.Lock()
		calls = append(calls, append([]string{}, args...))
		stopNow = true // the player stops while Steam works on the first batch
		mu.Unlock()
		var lines []string
		for _, id := range args[1:] {
			n, _ := strconv.ParseUint(id, 10, 64)
			lines = append(lines, steamworks.ItemLine(n, "ok", 1))
		}
		return strings.Join(append(lines, steamworks.DoneLine(args[0], len(args)-1)), "\n"), nil
	}
	b := app.BatchCalls{Stopped: func() bool { mu.Lock(); defer mu.Unlock(); return stopNow }, Start: func(int) {}, Done: func(int, error) {}}
	api.batchSteam(view.LibUnsub, refs, b)
	mu.Lock()
	if len(calls) != 1 || len(calls[0]) != steamChunk+1 {
		mu.Unlock()
		t.Fatalf("a stop during the first Steam batch should leave the second unsent: %d calls", len(calls))
	}
	mu.Unlock()

	// during the checks: items that fail their check are reported as they go, so a stop after
	// the second check reports two, not all five
	bad := []string{"no.such.a", "no.such.b", "no.such.c", "no.such.d", "no.such.e"}
	checks, done := rule16s216StopAfter(3)
	api.batchSteam(view.LibUnsub, bad, checks)
	if got := done(); got != 2 {
		t.Fatalf("stop during the checks: %d items went on, want 2", got)
	}
	// between folders: the same for unhide, one folder at a time
	folders, done := rule16s216StopAfter(3)
	api.batchFiles(view.LibUnhide, bad, folders)
	if got := done(); got != 2 {
		t.Fatalf("stop between folders: %d folders went on, want 2", got)
	}
}

// 16 §2.13 (the texture page: the count and its choices): testdata/rule16_213s216-guards.mjs,
// run on its own so it needs no entry in frontendNodeSuites.
func TestRule16213S216FrontendGuards(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", "testdata/rule16_213s216-guards.mjs")).CombinedOutput(); err != nil {
		t.Fatalf("rule16_213s216-guards.mjs: %v\n%s", err, out)
	}
}

// 16 §2.16 (Steam credit prompt): bulk subscribe on Can it run asks Steam or SteamCMD and both
// pass batch:true: testdata/rule16_216s216-guards.mjs, run on its own so it needs no entry in
// frontendNodeSuites.
func TestRule16216S216FrontendGuards(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", "testdata/rule16_216s216-guards.mjs")).CombinedOutput(); err != nil {
		t.Fatalf("rule16_216s216-guards.mjs: %v\n%s", err, out)
	}
}
