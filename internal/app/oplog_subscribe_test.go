package app_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/oplog"
)

// A subscribe writes one subscription.add row however it ends, by Steam or by SteamCMD
// (anonymous included), with a failed step per item that failed; an update writes a
// subscription.update row; a dry run writes none (13 §1.3). A SteamCMD subscribe that
// succeeded left no row at all.
func TestOpLogSubscribe(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	f := newFakeWorkshopSteamCMD(t, e, func(_, id string) string {
		if id == "8300" {
			return "No subscription"
		}
		return ""
	})

	if _, err := e.App.SubscribeWorkshop([]string{"8100"}, true, true); err != nil {
		t.Fatal(err)
	}
	if rows := opRows(t, e); len(rows) != 0 {
		t.Fatalf("a dry run wrote %+v", rows)
	}

	// SteamCMD, anonymous, all went.
	if _, err := e.App.SubscribeWorkshop([]string{"8100"}, true, false); err != nil {
		t.Fatal(err)
	}
	if len(f.runs) != 1 || f.runs[0].account != "anonymous" {
		t.Fatalf("runs %+v", f.runs)
	}
	rows := opRows(t, e)
	r := findOp(rows, oplog.SubscriptionAdd, "")
	if r == nil || r.Result != oplog.OK || r.Target != "workshop:8100" || !strings.HasPrefix(r.Detail, "SteamCMD: 1 ok") || r.Ms == 0 {
		t.Fatalf("SteamCMD subscribe row %+v (all %+v)", r, rows)
	}

	// SteamCMD, one of two failed: partial, with the failure as a step.
	if _, err := e.App.SubscribeWorkshop([]string{"8200", "8300"}, true, false); err == nil {
		t.Fatal("the failed item was not reported")
	}
	rows = opRows(t, e)
	var parent, step *oplog.Row
	for i := range rows {
		switch {
		case rows[i].Op == oplog.SubscriptionAdd && rows[i].Batch == 0 && parent == nil:
			parent = &rows[i]
		case rows[i].Op == oplog.SubscriptionAdd && rows[i].Batch != 0 && step == nil:
			step = &rows[i]
		}
	}
	if parent == nil || parent.Result != oplog.Partial || parent.Subject != "2 mods" || !strings.Contains(parent.Detail, "1 ok, 1 failed") {
		t.Fatalf("partial row %+v", parent)
	}
	if step == nil || step.Batch != parent.ID || step.Result != oplog.Failed || step.Target != "workshop:8300" {
		t.Fatalf("failed step %+v", step)
	}

	// An update of the subscriptions that went.
	subs, err := e.App.Subscriptions()
	if err != nil || len(subs) != 2 {
		t.Fatalf("subscriptions %+v %v", subs, err)
	}
	// --all: no references asked, the row still counts what was selected
	if _, err := e.App.UpdateSubscriptions(nil, false); err != nil {
		t.Fatal(err)
	}
	u := findOp(opRows(t, e), oplog.SubscriptionUpdate, "")
	if u == nil || u.Result != oplog.OK || u.Subject != "2 mods" || !strings.HasPrefix(u.Detail, "SteamCMD: 2 ok") {
		t.Fatalf("update row %+v", u)
	}

	// Through the Steam client.
	steamDLL(e)
	var calls [][]string
	e.App.SteamWorker = fakeSteamWorker(&calls)
	if _, err := e.App.SubscribeWorkshop([]string{"8400"}, false, false); err != nil {
		t.Fatal(err)
	}
	s := findOp(opRows(t, e), oplog.SubscriptionAdd, "")
	if s == nil || s.Result != oplog.OK || s.Target != "workshop:8400" || !strings.HasPrefix(s.Detail, "Steam: 1 ok") || len(calls) == 0 {
		t.Fatalf("Steam subscribe row %+v, calls %v", s, calls)
	}
	if out := e.MustRun("ops", "--op", "subscription"); !strings.Contains(out, "subscription.add") || !strings.Contains(out, "subscription.update") {
		t.Fatal(out)
	}
}
