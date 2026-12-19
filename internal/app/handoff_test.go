package app_test

import (
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/steamworks"
)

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
