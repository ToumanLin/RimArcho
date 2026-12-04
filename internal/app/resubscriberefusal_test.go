package app_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

const (
	refusedReason = deniedText + "; the previous copy is in the recycle bin; restore it from the recycle bin to keep using it"
	knownDenied   = "Steam denied this item's last download (the author may have removed it or made it private); RimArcho did not unsubscribe it, so your copy stays"
)

// refusalFixture: two Workshop copies; Steam unsubscribes both, then answers the subscribe of
// 8100 with result (VM round 1.1.9 V3 bug 15: 15, access denied) and the other with ok.
// The old folders go to a synthetic recycle bin.
func refusalFixture(t *testing.T, result string) (*testkit.Env, *[][]string) {
	t.Helper()
	e := setup(t, false)
	e.AddWorkshop("8100", testkit.Sample("tester.gone", "Gone"))
	e.AddWorkshop("8200", testkit.Sample("tester.fine", "Fine"))
	scanNow(t, e)
	steamDLL(e)
	bin := filepath.Join(e.Root, "Bin")
	e.App.TrashFunc = func(path string) error {
		if err := os.MkdirAll(bin, 0o755); err != nil {
			return err
		}
		return os.Rename(path, filepath.Join(bin, filepath.Base(path)))
	}
	e.App.SteamClientRoots = func() []string { return nil }
	calls := &[][]string{}
	fake := fakeSteamWorker(calls)
	e.App.SteamWorker = func(dir string, args []string) (string, error) {
		if args[0] != steamworks.Subscribe {
			return fake(dir, args)
		}
		*calls = append(*calls, append([]string{dir}, args...))
		var out []string
		for _, id := range args[1:] {
			if id == "8100" {
				out = append(out, steamworks.ItemLine(8100, result, 0))
			} else {
				out = append(out, steamworks.ItemLine(8200, "ok", steamworks.ItemSubscribed|steamworks.ItemDownloadPending))
			}
		}
		return strings.Join(append(out, steamworks.DoneLine(args[0], len(args)-1)), "\n"), nil
	}
	return e, calls
}

func resubscribeBoth(t *testing.T, e *testkit.Env) (*app.WorkshopOp, map[int]string) {
	t.Helper()
	var mu sync.Mutex
	why := map[int]string{}
	op, err := e.App.Workshop(steamworks.Resubscribe, []string{"ws:8100", "ws:8200"}, false, app.BatchCalls{Done: func(i int, err error) {
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			why[i] = err.Error()
		}
	}})
	if err == nil || op == nil {
		t.Fatalf("want a failure: %+v %v", op, err)
	}
	return op, why
}

func canItRun(t *testing.T, e *testkit.Env) []view.Need {
	t.Helper()
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	return view.BuildNeeds(e.App, st, ps).Items
}

// 11 §2.3, 16 §2.9: a subscribe Steam refuses (15, access denied) after the unsubscribe says
// so, with where the old copy went and how to get it back; Can it run shows what happened
// and offers no "subscribe again" that cannot succeed (VM round 1.1.9 V3 bugs 15 and 16).
func TestResubscribeRefusedSaysWhatHappened(t *testing.T) {
	t.Parallel()
	e, _ := refusalFixture(t, "failed:15")
	op, why := resubscribeBoth(t, e)
	if op.Items[0].Reason != refusedReason || why[0] != "Steam refused to subscribe again; "+refusedReason {
		t.Fatalf("reason %q, task %q", op.Items[0].Reason, why[0])
	}
	if op.Items[1].Result != "ok" || why[1] != "" {
		t.Fatalf("the other item: %+v %q", op.Items[1], why[1])
	}
	scanNow(t, e)
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	if p := e.App.ResubscribePending(st); len(p) != 0 {
		t.Fatalf("a refusal is not a resubscribe cut short: %+v", p)
	}
	r := e.App.RefusedResubscribes(st)
	if len(r) != 1 || r[0].WorkshopID != "8100" || r[0].Name != "Gone" || !r[0].Recycled || r[0].Reason != refusedReason {
		t.Fatalf("refused record: %+v", r)
	}
	var refused *view.Need
	needs := canItRun(t, e)
	for k, n := range needs {
		for _, a := range n.Actions {
			if a.Kind == view.ActSubscribe {
				t.Fatalf("offers to subscribe again: %+v", n)
			}
		}
		if n.Title == "Steam refused to subscribe to Gone again" {
			refused = &needs[k]
		}
	}
	if refused == nil || refused.Why != refusedReason || len(refused.Actions) != 2 || refused.Actions[0].Kind != view.ActOpenURL || !strings.HasSuffix(refused.Actions[0].URL, "?id=8100") || refused.Actions[1].Kind != view.ActForgetRefused {
		t.Fatalf("Can it run: %+v", refused)
	}
	if _, err := view.Do(e.App, refused.Actions[1], 0); err != nil {
		t.Fatal(err)
	}
	for _, n := range canItRun(t, e) {
		if strings.Contains(n.Title, "Gone") {
			t.Fatalf("still shown after got it: %+v", n)
		}
	}
}

// A refusal a retry may change (3, the client offline) keeps the "cut short" record and its
// "subscribe again"; a subscribe Steam confirms later clears a refused record too.
func TestResubscribeNotFinalStaysPending(t *testing.T) {
	t.Parallel()
	e, _ := refusalFixture(t, "failed:3")
	op, why := resubscribeBoth(t, e)
	want := "the Steam client is offline; the previous copy is in the recycle bin; restore it from the recycle bin to keep using it"
	if op.Items[0].Reason != want || why[0] != "Steam did not subscribe it again; "+want {
		t.Fatalf("reason %q, task %q", op.Items[0].Reason, why[0])
	}
	scanNow(t, e)
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	if p := e.App.ResubscribePending(st); len(p) != 1 || p[0].WorkshopID != "8100" {
		t.Fatalf("pending: %+v", p)
	}
	if r := e.App.RefusedResubscribes(st); len(r) != 0 {
		t.Fatalf("refused: %+v", r)
	}
}

func TestResubscribeRefusedClearedBySubscribe(t *testing.T) {
	t.Parallel()
	e, calls := refusalFixture(t, "failed:15")
	resubscribeBoth(t, e)
	scanNow(t, e)
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	if r := e.App.RefusedResubscribes(st); len(r) != 1 {
		t.Fatalf("refused: %+v", r)
	}
	e.App.SteamWorker = fakeSteamWorker(calls)
	if _, err := e.App.SubscribeWorkshop([]string{"8100"}, false, false); err != nil {
		t.Fatal(err)
	}
	if r := e.App.RefusedResubscribes(st); len(r) != 0 {
		t.Fatalf("refused after a confirmed subscribe: %+v", r)
	}
}

// 11 §2.3: an item whose latest download Steam's own log denied is not unsubscribed at all,
// in the dry run and the real one; the others go ahead.
func TestResubscribeSkipsKnownDenied(t *testing.T) {
	t.Parallel()
	e, calls := refusalFixture(t, "ok")
	steam := filepath.Join(t.TempDir(), "Steam")
	now := time.Now()
	e.WriteFile(filepath.Join(steam, "logs", "workshop_log.txt"), strings.Join([]string{
		wsLog(now.Add(-time.Hour), "Download item 8100 result : Access Denied"),
		wsLog(now.Add(-2*time.Hour), "Download item 8200 result : Access Denied"),
		wsLog(now.Add(-time.Hour), "Download item 8200 result : OK"), // the latest answer counts
	}, "\n")+"\n")
	e.App.SteamClientRoots = func() []string { return []string{steam} }
	dry, err := e.App.Workshop(steamworks.Resubscribe, []string{"ws:8100", "ws:8200"}, true)
	if err != nil || dry.Items[0].Reason != knownDenied || dry.Items[1].Reason != "" || len(*calls) != 0 {
		t.Fatalf("dry run: %+v %v %v", dry, err, *calls)
	}
	op, why := resubscribeBoth(t, e)
	if op.Items[0].Reason != knownDenied || why[0] != knownDenied || op.Items[1].Result != "ok" {
		t.Fatalf("real run: %+v %v", op, why)
	}
	for _, c := range *calls {
		if slices.Contains(c[2:], "8100") {
			t.Fatalf("asked Steam about the denied item: %v", c)
		}
	}
	if _, err := os.Stat(filepath.Join(e.Workshop, "8100", "About", "About.xml")); err != nil {
		t.Fatalf("the denied item's copy was touched: %v", err)
	}
	out := e.MustRun("workshop", "resubscribe", "ws:8100", "--dry-run")
	if !strings.Contains(out, "not resubscribed: "+knownDenied) {
		t.Fatalf("CLI dry run:\n%s", out)
	}
}

// An item whose unsubscribe Steam refused (15) was never unsubscribed: it keeps its copy and
// its plain result, and is no "refused to subscribe again" in the task or in Can it run
// (review of VM round 1.1.9 V3).
func TestResubscribeUnsubscribeRefusedIsNoRefusal(t *testing.T) {
	t.Parallel()
	e, calls := refusalFixture(t, "ok")
	sub := e.App.SteamWorker
	e.App.SteamWorker = func(dir string, args []string) (string, error) {
		if args[0] != steamworks.Unsubscribe {
			return sub(dir, args)
		}
		*calls = append(*calls, append([]string{dir}, args...))
		var out []string
		for _, id := range args[1:] {
			if id == "8100" {
				out = append(out, steamworks.ItemLine(8100, "failed:15", steamworks.ItemSubscribed|steamworks.ItemInstalled))
			} else {
				out = append(out, steamworks.ItemLine(8200, "ok", 0))
			}
		}
		return strings.Join(append(out, steamworks.DoneLine(args[0], len(args)-1)), "\n"), nil
	}
	op, why := resubscribeBoth(t, e)
	if op.Items[0].Result != "failed:15" || op.Items[0].Reason != "" || strings.Contains(why[0], "refused to subscribe") || op.Items[1].Result != "ok" {
		t.Fatalf("items %+v, task %q", op.Items, why[0])
	}
	scanNow(t, e)
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	if r := e.App.RefusedResubscribes(st); len(r) != 0 {
		t.Fatalf("recorded as refused: %+v", r)
	}
	for _, n := range canItRun(t, e) {
		if strings.Contains(n.Title, "Gone") {
			t.Fatalf("Can it run: %+v", n)
		}
	}
}

// A refusal the player never dismissed leaves Can it run after 30 days.
func TestRefusedResubscribeExpires(t *testing.T) {
	t.Parallel()
	e, _ := refusalFixture(t, "failed:15")
	resubscribeBoth(t, e)
	scanNow(t, e)
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	now := e.App.Now()
	e.App.Now = func() time.Time { return now.Add(29 * 24 * time.Hour) }
	if r := e.App.RefusedResubscribes(st); len(r) != 1 {
		t.Fatalf("day 29: %+v", r)
	}
	e.App.Now = func() time.Time { return now.Add(31 * 24 * time.Hour) }
	if r := e.App.RefusedResubscribes(st); len(r) != 0 {
		t.Fatalf("day 31: %+v", r)
	}
}
