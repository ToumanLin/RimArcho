package app_test

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
)

// TestRule11CreditSubscriptionLimit: 11 §1 a known refusal may retry
// a bounded number of times. A timeout or lost reply must never replay.
func TestRule11CreditSubscriptionLimit(t *testing.T) {
	for _, tc := range []struct {
		result string
		want   int
	}{{"failed:84", 3}, {"timeout", 1}, {"failed:io", 1}, {"interrupted", 1}} {
		t.Run(tc.result, func(t *testing.T) {
			e, batch, items := creditEnv(t, "8100")
			creditStart(t, e, batch, items)
			creditClient(t, e, items)
			calls := 0
			e.App.TrashFunc = func(string) error { t.Fatal("lost local copy"); return nil }
			e.App.SteamWorker = func(_ string, args []string) (string, error) {
				if args[0] == steamworks.State {
					return "STATE 8100 4\nDONE state 1", nil
				}
				if it := creditItem(t, e, batch); it.State != "confirming" {
					t.Fatal("unreserved call", it)
				}
				calls++
				if tc.result == "interrupted" {
					return "", errors.New("worker interrupted")
				}
				return "ITEM 8100 " + tc.result + " 4\nDONE subscribe 1", nil
			}
			for range 4 {
				if err := e.App.CreditStep(nil); err != nil {
					t.Fatal(err)
				}
				e.Advance(time.Hour)
			}
			if it := creditItem(t, e, batch); !app.CreditNeedsManualSubscription(it) || calls != tc.want {
				t.Fatalf("calls=%d item=%+v", calls, it)
			}
		})
	}
}

// TestRule11HandoffBeforeDispatch: 11 §1 a crash after reserving but
// before dispatch is indistinguishable from a lost reply. An overlapping
// pending batch must also wait for a manual subscription, not send one.
func TestRule11HandoffBeforeDispatch(t *testing.T) {
	e, batch, items := creditEnv(t, "8100")
	creditClient(t, e, items)
	if _, err := e.App.Store.BeginHandoff(e.Now(), items[0], false); err != nil {
		t.Fatal(err)
	}
	creditStart(t, e, batch, items)
	r, err := e.App.ReadSession()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	state, trash := 4, 0
	r.TrashFunc = func(path string) error { trash++; return creditRecycle(e, path) }
	r.SteamWorker = func(_ string, args []string) (string, error) {
		if args[0] != steamworks.State {
			t.Fatalf("blind replay: %v", args)
		}
		return fmt.Sprintf("STATE 8100 %d\nDONE state 1", state), nil
	}
	for range 3 {
		if err := r.CreditStep(nil); err != nil {
			t.Fatal(err)
		}
		e.Advance(time.Minute)
	}
	pending, err := r.CreditPending()
	if err != nil || len(pending) != 2 || trash != 0 {
		t.Fatal(pending, trash, err)
	}
	for _, it := range pending {
		if !app.CreditNeedsManualSubscription(it) || !strings.Contains(it.Result, "manually in Steam") {
			t.Fatal(it)
		}
	}
	if msg, err := r.WorkshopHandoff(t.Context(), "8100", false); err != nil || !strings.Contains(msg, "--apply") {
		t.Fatal(msg, err)
	}
	state = 5
	if _, err := r.WorkshopHandoff(t.Context(), "8100", true); err != nil {
		t.Fatal(err)
	}
	if err := r.CreditStep(nil); err != nil {
		t.Fatal(err)
	}
	if pending, err := r.CreditPending(); err != nil || len(pending) != 0 || trash != 1 {
		t.Fatal(pending, trash, err)
	}
}

// TestRule11HandoffWriteAhead: 11 §1 the reservation must be visible to
// another session before Steam runs. Neither a lost reply nor a failed
// confirmation write permits another request, even after reopening.
func TestRule11HandoffWriteAhead(t *testing.T) {
	for _, fault := range []string{"reply", "checkpoint", "timeout", "wrong item", "no subscription bit"} {
		t.Run(fault, func(t *testing.T) {
			e, _, items := creditEnv(t, "8100")
			creditClient(t, e, items)
			old := mustCreditMod(t, e, items[0].InstanceID).RealPath
			state, calls, trash := 4, 0, 0
			e.App.TrashFunc = func(path string) error { trash++; return creditRecycle(e, path) }
			e.App.SteamWorker = func(_ string, args []string) (string, error) {
				if args[0] == steamworks.State {
					return fmt.Sprintf("STATE 8100 %d\nDONE state 1", state), nil
				}
				calls++
				reader, err := e.App.ReadSession()
				if err != nil {
					t.Fatal(err)
				}
				defer reader.Close()
				pending, err := reader.CreditPending()
				if err != nil || len(pending) != 1 || pending[0].State != "confirming" || pending[0].InstanceID != items[0].InstanceID {
					t.Fatalf("before Steam: %+v %v", pending, err)
				}
				switch fault {
				case "reply":
					return "", errors.New("worker exited")
				case "timeout":
					return "ITEM 8100 timeout 4\nDONE subscribe 1", nil
				case "wrong item":
					return "ITEM 8200 ok 5\nDONE subscribe 1", nil
				case "no subscription bit":
					return "ITEM 8100 ok 4\nDONE subscribe 1", nil
				}
				if _, err := reader.Store.DB.Exec(`CREATE TRIGGER reject_confirmation BEFORE UPDATE ON credit_item
 WHEN NEW.state='subscribed' BEGIN SELECT RAISE(ABORT,'lost checkpoint'); END`); err != nil {
					t.Fatal(err)
				}
				return "ITEM 8100 ok 5\nDONE subscribe 1", nil
			}
			if _, err := e.App.WorkshopHandoff(t.Context(), "8100", true); err == nil {
				t.Fatal("reported success")
			}
			r, err := e.App.ReadSession()
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			if _, err := r.Store.DB.Exec("DROP TRIGGER IF EXISTS reject_confirmation"); err != nil {
				t.Fatal(err)
			}
			if _, err := r.WorkshopHandoff(t.Context(), "8100", true); err != nil {
				t.Fatal(err)
			}
			pending, err := r.CreditPending()
			if err != nil || len(pending) != 1 || pending[0].State != "confirming" || calls != 1 || trash != 0 {
				t.Fatalf("stale state: %+v %v calls=%d trash=%d", pending, err, calls, trash)
			}
			if _, err := os.Stat(old); err != nil {
				t.Fatal(err)
			}
			state = 5
			e.Advance(time.Minute)
			if err := r.CreditStep(nil); err != nil {
				t.Fatal(err)
			}
			if pending, err := r.CreditPending(); err != nil || len(pending) != 0 || calls != 1 || trash != 1 {
				t.Fatalf("recovery: %+v %v calls=%d trash=%d", pending, err, calls, trash)
			}
		})
	}
}

// TestRule11HandoffReservationFailure: 11 §1 a failed reservation rolls
// back the whole batch and never dispatches a subscription.
func TestRule11HandoffReservationFailure(t *testing.T) {
	e, _, items := creditEnv(t, "8100")
	creditClient(t, e, items)
	if _, err := e.App.Store.DB.Exec(`CREATE TRIGGER reject_intent BEFORE INSERT ON credit_item
 BEGIN SELECT RAISE(ABORT,'reservation failed'); END`); err != nil {
		t.Fatal(err)
	}
	e.App.SteamWorker = func(_ string, args []string) (string, error) {
		if args[0] != steamworks.State {
			t.Fatal(args)
		}
		return "STATE 8100 4\nDONE state 1", nil
	}
	if _, err := e.App.WorkshopHandoff(t.Context(), "8100", true); err == nil || !strings.Contains(err.Error(), "reservation failed") {
		t.Fatal(err)
	}
	if batches, err := e.App.Store.CreditBatches("replacing"); err != nil || len(batches) != 0 {
		t.Fatal(batches, err)
	}
}

// TestRule11WorkshopHandoff: 11 §1 a direct transfer needs a Steam-installed
// copy. Only state 4 subscribes, and the second state read gates replacement.
func TestRule11WorkshopHandoff(t *testing.T) {
	for _, tc := range []struct {
		initial, final int
		apply          bool
		calls          string
		fail, replace  bool
	}{
		{0, 0, true, "state", true, false}, {12, 0, true, "state", true, false},
		{4, 5, false, "state", false, false}, {4, 5, true, "state subscribe state", false, true},
		{5, 5, true, "state state", false, true}, {4, 9, true, "state subscribe state", false, false},
		{4, 4, true, "state subscribe state", false, false},
	} {
		t.Run(fmt.Sprintf("%d-%d-%t", tc.initial, tc.final, tc.apply), func(t *testing.T) {
			e, batch, items := creditEnv(t, "8100", "8200")
			creditClient(t, e, items[:1])
			var calls []string
			trashed := false
			e.App.TrashFunc = func(path string) error { trashed = true; return creditRecycle(e, path) }
			e.App.SteamWorker = func(_ string, args []string) (string, error) {
				if len(args) != 2 || args[1] != "8100" {
					t.Fatal(args)
				}
				calls = append(calls, args[0])
				if args[0] == steamworks.Subscribe {
					return "ITEM 8100 ok 5\nDONE subscribe 1", nil
				}
				state := tc.initial
				if len(calls) > 1 {
					state = tc.final
				}
				return fmt.Sprintf("STATE 8100 %d\nDONE state 1", state), nil
			}
			result, err := e.App.WorkshopHandoff(t.Context(), "8100", tc.apply)
			if (err != nil) != tc.fail || strings.Join(calls, " ") != tc.calls || trashed != tc.replace {
				t.Fatalf("%v %v %v %q %v", tc, calls, trashed, result, err)
			}
			if it := creditItem(t, e, batch); it.State != "pending" {
				t.Fatalf("unrelated batch changed: %+v", it)
			}
		})
	}
}

// TestRule11HandoffResume: 11 §1 simultaneous confirmations share an
// accepted subscription even while Steam still reports its previous state.
func TestRule11HandoffResume(t *testing.T) {
	e, _, items := creditEnv(t, "8100")
	creditClient(t, e, items)
	var subscriptions, trash atomic.Int32
	var installed atomic.Bool
	e.App.TrashFunc = func(path string) error { trash.Add(1); return creditRecycle(e, path) }
	e.App.SteamWorker = func(_ string, args []string) (string, error) {
		if args[0] == steamworks.Subscribe {
			subscriptions.Add(1)
			return "ITEM 8100 ok 5\nDONE subscribe 1", nil
		}
		if installed.Load() {
			return "STATE 8100 5\nDONE state 1", nil
		}
		return "STATE 8100 4\nDONE state 1", nil
	}
	done := make(chan error, 2)
	ctx := t.Context()
	for range 2 {
		go func() { _, err := e.App.WorkshopHandoff(ctx, "8100", true); done <- err }()
	}
	for range 2 {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	if subscriptions.Load() != 1 || trash.Load() != 0 {
		t.Fatal("duplicate subscribe or premature replacement")
	}
	installed.Store(true)
	if _, err := e.App.WorkshopHandoff(ctx, "8100", false); err != nil || trash.Load() != 0 {
		t.Fatal("preview changed the pending transfer", err)
	}
	if _, err := e.App.WorkshopHandoff(ctx, "8100", true); err != nil {
		t.Fatal(err)
	}
	pending, err := e.App.CreditPending()
	if err != nil || len(pending) != 0 || subscriptions.Load() != 1 || trash.Load() != 1 {
		t.Fatalf("pending %v; %v; subscriptions %d, trash %d", pending, err, subscriptions.Load(), trash.Load())
	}
}
