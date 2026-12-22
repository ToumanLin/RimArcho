package app_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// TestRule11GUISteamSwitch: 11 §1, manual switches accept exact instances,
// short references and Workshop IDs, without answering the credit prompt.
func TestRule11GUISteamSwitch(t *testing.T) {
	e, b, items := creditEnv(t, "8100", "8200", "8300")
	creditClient(t, e, items)
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	refs := []string{items[0].InstanceID, ix.Ref(items[1].InstanceID), items[2].WorkshopID}
	e.App.SteamWorker = func(_ string, args []string) (string, error) {
		if args[0] != "state" {
			t.Fatal(args)
		}
		return fmt.Sprintf("STATE %s 5\nDONE state 1", args[1]), nil
	}
	e.App.TrashFunc = func(p string) error { return creditRecycle(e, p) }
	var got []string
	_, err = e.App.GUISteamSwitch(t.Context(), refs, nil, false, func(n, total int, phase string) { got = append(got, fmt.Sprintf("%s%d/%d", phase, n, total)) })
	if err != nil || strings.Join(got, " ") != "switch0/3 switch1/3 switch2/3 switch3/3" {
		t.Fatal(got, err)
	}
	if it := creditItem(t, e, b); it.State != "pending" {
		t.Fatal(it)
	}
}

// TestRule11GUISwitchGuard: 11 §1, stale answers and invalid selections
// stop before preparation. Cancellation leaves the original prompt unanswered.
func TestRule11GUISwitchGuard(t *testing.T) {
	e, b, items := creditEnv(t, "8100")
	e.App.SteamWorker = func(string, []string) (string, error) { t.Fatal("unexpected Steam call"); return "", nil }
	reject := func(refs []string, batches []int64) {
		t.Helper()
		_, err := e.App.GUISteamSwitch(t.Context(), refs, batches, true, func(int, int, string) { t.Fatal("started invalid selection") })
		if err == nil {
			t.Fatal(refs, batches)
		}
	}
	reject(nil, nil)
	reject([]string{"8100"}, []int64{b})
	reject([]string{"8100", items[0].InstanceID}, nil)
	reject([]string{"8100", "9999"}, nil)
	reject(nil, []int64{b})
	creditDue(t, e, items)
	reject(nil, []int64{b, b})
	reject(nil, []int64{b, b + 1})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	_, err := e.App.GUISteamSwitch(ctx, nil, []int64{b}, true, func(n, total int, p string) {
		if n != 0 || total != 1 || p != "seed" {
			t.Fatal(n, total, p)
		}
		cancel()
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := e.App.CreditAnswer([]int64{b}, false); err != nil {
		t.Fatal(err)
	}
	reject(nil, []int64{b})
}

// TestRule11GUISwitchPending: 11 §1, reuse never replays a subscription
// while an existing handoff still owns the item.
func TestRule11GUISwitchPending(t *testing.T) {
	e, b, items := creditEnv(t, "8100")
	creditStart(t, e, b, items)
	_, err := e.App.GUISteamSwitch(t.Context(), []string{"8100"}, nil, true, nil)
	if err == nil || !strings.Contains(err.Error(), "already in progress") {
		t.Fatal(err)
	}
}

// TestRule11SeededCredit: 11 §1, after Steam confirms the batch, resume
// with installation checks, not a second subscription request.
func TestRule11SeededCredit(t *testing.T) {
	e, b, items := creditEnv(t, "8100", "8101")
	creditDue(t, e, items)
	if err := e.App.Store.AcceptSeededCredit([]int64{b, b + 1}); err == nil {
		t.Fatal("stale batch accepted")
	}
	if err := e.App.Store.AcceptSeededCredit([]int64{b}); err != nil {
		t.Fatal(err)
	}
	rows, err := e.App.CreditPending()
	if err != nil || len(rows) != 2 {
		t.Fatal(rows, err)
	}
	for _, r := range rows {
		if r.State != "subscribed" {
			t.Fatal(r)
		}
	}
}
