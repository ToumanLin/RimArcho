package app

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// Prewarming must wait for anonymous login, then leave the very same pipe
// available to a reader even after the startup worker's context ends.
func TestWorkshopPrewarmReuse(t *testing.T) {
	in, err := os.CreateTemp(t.TempDir(), "requests")
	if err != nil {
		t.Fatal(err)
	}
	wire := `{"stage":"ready"}
{"stage":"details","id":42}
{"stage":"batch-end"}
`
	w := new(warmSteam)
	w.init()
	defer w.close()
	w.worker = anonymousSession{cmd: &exec.Cmd{Path: "fixture"}, cancel: func() {}, in: in, out: bufio.NewScanner(strings.NewReader(wire))}
	ctx, cancel := context.WithCancel(t.Context())
	job := warmJob{Op: "prewarm", Items: []uint64{}}
	err = w.exchange(ctx, job, false, nil)
	cancel()
	if err != nil || w.idle == nil {
		t.Fatal("not parked", err)
	}
	idle := w.idle
	if err := w.run(t.Context(), "fixture", job, nil); err != nil || idle != w.idle {
		t.Fatal("duplicate prewarm disturbed the parked session", err)
	}
	var reused bool
	err = w.run(t.Context(), "fixture", warmJob{Op: "details", Items: []uint64{42}}, func(e connectorEvent) { reused = e.sessionReused && e.ID == 42 })
	if err != nil || !reused {
		t.Fatal("first read did not reuse login", err)
	}
	if _, err := in.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(in)
	var warm, read warmJob
	if dec.Decode(&warm) != nil || warm.Op != "prewarm" || !warm.Warm || warm.Items == nil || len(warm.Items) != 0 || dec.Decode(&read) != nil || read.Op != "details" || dec.Decode(&read) != io.EOF {
		t.Fatal(warm, read)
	}
}

// Cancellation during login must retire the unfinished helper, not park it.
func TestWorkshopPrewarmCancel(t *testing.T) {
	w := new(warmSteam)
	w.init()
	defer w.close()
	r, out := io.Pipe()
	defer r.Close()
	defer out.Close()
	w.worker = anonymousSession{cmd: &exec.Cmd{Path: "fixture"}, cancel: func() { out.Close() }, in: out, out: bufio.NewScanner(r)}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- w.exchange(ctx, warmJob{Op: "prewarm", Items: []uint64{}}, false, nil) }()
	if _, err := bufio.NewReader(r).ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) || w.worker.cmd != nil || w.idle != nil {
		t.Fatal("unfinished login survived", err)
	}
}

// Old or unrelated receipts must not be mistaken for a logged-in helper.
func TestWorkshopPrewarmRequiresReady(t *testing.T) {
	for _, wire := range []string{`{"stage":"login"}`, `{"stage":"batch-end"}`, `{"stage":"ready","code":3}`, ""} {
		s := anonymousSession{out: bufio.NewScanner(strings.NewReader(wire))}
		if err := warmReceipt(&s, warmJob{Op: "prewarm"}, nil, func() {}); !errors.Is(err, errSessionLost) {
			t.Fatalf("accepted %q: %v", wire, err)
		}
	}
}

// A winning API read may let one native reply finish, but only within
// the drain bound. Ordinary cancellation always stops the child.
func TestWorkshopHedgeColdHistory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancelCause(t.Context())
		child, kill := context.WithCancel(t.Context())
		defer kill()
		stop := stopWarmJob(ctx, "history", false, kill)
		cancel(errWorkshopWebWon)
		synctest.Wait()
		time.Sleep(14 * time.Second)
		if child.Err() != nil {
			t.Fatal("interrupted login")
		}
		time.Sleep(2 * time.Second)
		synctest.Wait()
		if child.Err() == nil || stop() {
			t.Fatal("unbounded login")
		}
	})
}

func TestWorkshopHedgeDrainsOnlyPublicReads(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, tc := range []struct {
			op    string
			cause error
			wait  time.Duration
			keep  bool
		}{
			{"details", errWorkshopWebWon, time.Second, true},
			{"details", errWorkshopWebWon, 5 * time.Second, false},
			{"details", context.Canceled, 0, false},
			{"history", errWorkshopWebWon, time.Second, true},
			{"history", errWorkshopWebWon, 4 * time.Second, false},
			{"history", context.Canceled, 0, false},
			{"download", errWorkshopWebWon, 0, false},
		} {
			ctx, cancel := context.WithCancelCause(t.Context())
			child, kill := context.WithCancel(t.Context())
			stop := stopWarmJob(ctx, tc.op, true, kill)
			cancel(tc.cause)
			synctest.Wait()
			time.Sleep(tc.wait)
			synctest.Wait()
			kept := stop()
			time.Sleep(5 * time.Second)
			synctest.Wait()
			if kept != tc.keep || (child.Err() == nil) != tc.keep {
				t.Fatal(tc, kept, child.Err())
			}
			kill()
		}
	})
}

// A page can win while the stream is between rows. Consume its end marker
// before reusing the pipe; the second item must not see the first one's rows.
func TestWorkshopHedgeHistoryBoundary(t *testing.T) {
	in, err := os.CreateTemp(t.TempDir(), "jobs")
	if err != nil {
		t.Fatal(err)
	}
	wire := `{"stage":"revision","id":42}
{"stage":"history","id":42}
{"stage":"end","id":42}
{"stage":"batch-end"}
{"stage":"revision","id":43}
{"stage":"history","id":43}
{"stage":"end","id":43}
{"stage":"batch-end"}
`
	w := new(warmSteam)
	w.init()
	defer w.close()
	life, kill := context.WithCancel(t.Context())
	w.worker = anonymousSession{cmd: &exec.Cmd{Path: "fixture"}, cancel: kill, in: in, out: bufio.NewScanner(strings.NewReader(wire))}
	ctx, cancel := context.WithCancelCause(t.Context())
	err = w.run(ctx, "fixture", warmJob{Op: "history", Items: []uint64{42}}, func(e connectorEvent) {
		if e.Stage == "revision" {
			cancel(errWorkshopWebWon)
		}
	})
	if !errors.Is(err, context.Canceled) || life.Err() != nil || w.idle == nil {
		t.Fatal("discarded a complete receipt", err)
	}
	var events int
	err = w.run(t.Context(), "fixture", warmJob{Op: "history", Items: []uint64{43}}, func(e connectorEvent) {
		if e.ID != 43 || !e.sessionReused {
			t.Fatal(e)
		}
		events++
	})
	if err != nil || events != 3 {
		t.Fatal(err, events)
	}
}
