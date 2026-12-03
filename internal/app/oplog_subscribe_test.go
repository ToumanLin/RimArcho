package app_test

import (
	"context"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/testkit"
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
	r := parentOp(rows, oplog.SubscriptionAdd)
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
	u := parentOp(opRows(t, e), oplog.SubscriptionUpdate)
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
	s := parentOp(opRows(t, e), oplog.SubscriptionAdd)
	if s == nil || s.Result != oplog.OK || s.Target != "workshop:8400" || !strings.HasPrefix(s.Detail, "Steam: 1 ok") || len(calls) == 0 {
		t.Fatalf("Steam subscribe row %+v, calls %v", s, calls)
	}
	if out := e.MustRun("ops", "--op", "subscription"); !strings.Contains(out, "subscription.add") || !strings.Contains(out, "subscription.update") {
		t.Fatal(out)
	}
}

// parentOp is the newest row of op that is not a step.
func parentOp(rows []oplog.Row, op string) *oplog.Row {
	for i := range rows {
		if rows[i].Op == op && rows[i].Batch == 0 {
			return &rows[i]
		}
	}
	return nil
}

// steps are the rows under parent.
func steps(rows []oplog.Row, parent *oplog.Row) []oplog.Row {
	var out []oplog.Row
	for _, r := range rows {
		if r.Batch == parent.ID {
			out = append(out, r)
		}
	}
	return out
}

// A stop leaves the items it caught "not done", not failed: partial when some went,
// refused when none did; with SteamCMD's update too (13 §1.3).
func TestOpLogSubscribeStop(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	var stopAt string
	var cancel context.CancelFunc
	var stopped atomic.Bool
	newFakeWorkshopSteamCMD(t, e, func(_, id string) string {
		switch {
		case id == stopAt && cancel != nil:
			cancel()
			return "Timeout"
		case id == stopAt:
			stopped.Store(true)
			time.Sleep(700 * time.Millisecond) // the update's stop watch cancels SteamCMD
			return "Timeout"
		}
		return ""
	})
	subscribe := func(ids ...string) *oplog.Row {
		t.Helper()
		var ctx context.Context
		ctx, cancel = context.WithCancel(context.Background())
		defer cancel()
		e.App.SubscribeWorkshop(ids, true, false, app.WorkshopCalls{Context: ctx})
		return parentOp(opRows(t, e), oplog.SubscriptionAdd)
	}
	stopAt = "8200"
	r := subscribe("8100", "8200")
	if r == nil || r.Result != oplog.Partial || !strings.Contains(r.Detail, "1 ok, 1 not done") || strings.Contains(r.Detail, "failed") {
		t.Fatalf("stopped on the second item: %+v", r)
	}
	if s := steps(opRows(t, e), r); len(s) != 0 {
		t.Fatalf("the stopped item is a failed step: %+v", s)
	}
	stopAt = "8300"
	if r := subscribe("8300"); r == nil || r.Result != oplog.Refused || !strings.Contains(r.Detail, "0 ok, 1 not done") {
		t.Fatalf("stopped before any item: %+v", r)
	}
	stopAt = ""
	if r := subscribe("8400"); r == nil || r.Result != oplog.OK {
		t.Fatalf("second subscription: %+v", r)
	}

	cancel, stopAt = nil, "8400"
	if _, err := e.App.UpdateSubscriptionsWith(nil, false, app.BatchCalls{Stopped: stopped.Load}); err != nil {
		t.Fatal(err)
	}
	u := parentOp(opRows(t, e), oplog.SubscriptionUpdate)
	if u == nil || u.Result != oplog.Partial || !strings.Contains(u.Detail, "1 ok, 1 not done") || strings.Contains(u.Detail, "failed") {
		t.Fatalf("stopped update: %+v", u)
	}
}

// Every item went but something after them failed (here adding them to a plan): the row
// is partial and says why, not ok (13 §1.3).
func TestOpLogSubscribeLaterError(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	newFakeWorkshopSteamCMD(t, e, func(_, _ string) string { return "" })
	if _, err := e.App.SubscribeWorkshop([]string{"8100"}, true, false, app.WorkshopCalls{AddTo: "no such plan"}); err == nil {
		t.Fatal("the plan error was not reported")
	}
	r := parentOp(opRows(t, e), oplog.SubscriptionAdd)
	if r == nil || r.Result != oplog.Partial || !strings.Contains(r.Detail, "1 ok") || !strings.Contains(r.Detail, "could not add them") {
		t.Fatalf("row %+v", r)
	}
}

// A Git install or update that fails is a failed row with the item as a failed step and
// its reason, not "1 not done" (13 §1.3).
func TestOpLogSubscribeGitFailed(t *testing.T) {
	e := setup(t, false)
	bad := testkit.NewGitRepo(t, "Mod") // the root is not a Mod
	if _, err := e.App.SubscribeGit(bad.Bare, "branch", "", false); err == nil {
		t.Fatal("a repository without a Mod at its root was installed")
	}
	rows := opRows(t, e)
	r := parentOp(rows, oplog.SubscriptionAdd)
	if r == nil || r.Result != oplog.Failed || !strings.Contains(r.Detail, "1 failed") {
		t.Fatalf("install row %+v", r)
	}
	if s := steps(rows, r); len(s) != 1 || s[0].Result != oplog.Failed || !strings.Contains(s[0].Detail, "About/About.xml") {
		t.Fatalf("install step %+v", s)
	}

	g := testkit.NewGitRepo(t, "")
	op, err := e.App.SubscribeGit(g.Bare, "branch", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(g.Bare); err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.UpdateSubscriptions([]string{op.Items[0].Ref}, false); err == nil {
		t.Fatal("an update from a missing repository went")
	}
	rows = opRows(t, e)
	u := parentOp(rows, oplog.SubscriptionUpdate)
	if u == nil || u.Result != oplog.Failed || !strings.Contains(u.Detail, "1 failed") {
		t.Fatalf("update row %+v", u)
	}
	if s := steps(rows, u); len(s) != 1 || s[0].Result != oplog.Failed {
		t.Fatalf("update step %+v", s)
	}
}
