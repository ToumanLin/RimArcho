//go:build windows || cgo

package gui

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRuleAPIBulkSubscribeAsksBatch: docs/api/steam-credit.md "Subscribe all": import's get
// all, a followed collection's missing Mods, a save's missing Mods and the bulk subscribe of
// Can it run first ask the download method (Steam or SteamCMD), then call
// Subscribe({kind:"workshop", url: ids.join(" "), steamcmd, batch:true}).
func TestRuleAPIBulkSubscribeAsksBatch(t *testing.T) {
	call := regexp.MustCompile(`api\.Subscribe\(\{[^}]*\}`)
	files, err := filepath.Glob(filepath.Join("assets", "js", "*.js"))
	if err != nil {
		t.Fatal(err)
	}
	bulk := map[string]int{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range call.FindAllString(string(b), -1) {
			if !strings.Contains(c, `.join(" ")`) {
				continue // one request built elsewhere (subscribe.js's form)
			}
			bulk[filepath.Base(f)]++
			if !strings.Contains(c, `kind: "workshop"`) || !strings.Contains(c, "batch: true") || !strings.Contains(c, "steamcmd") {
				t.Errorf("%s: a bulk subscribe without batch:true or the chosen method: %s", filepath.Base(f), c)
			}
		}
		// the method is asked first: the choices are the credit dialog's two
		if bulk[filepath.Base(f)] > 0 && filepath.Base(f) != "sortsteps.js" && !strings.Contains(string(b), "getChoices()") {
			t.Errorf("%s subscribes in bulk without asking Steam or SteamCMD", filepath.Base(f))
		}
	}
	for _, f := range []string{"exchange.js", "saves.js", "screens.js", "sortsteps.js"} {
		if bulk[f] == 0 {
			t.Errorf("%s no longer subscribes in bulk: %v", f, bulk)
		}
	}
}

// TestRuleAPICreditProgressCountsTerminalItems: docs/api/steam-credit.md "Background task":
// progress is terminal items (done, retained, failed) / every recorded item, no byte
// percentages; items are wait, run, ok (done or retained) and fail; a failure keeps its
// EResult and the Workshop page.
func TestRuleAPICreditProgressCountsTerminalItems(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	st := e.App.Store
	items := []store.CreditItem{{WorkshopID: "8100", InstanceID: "i1", Name: "A"}, {WorkshopID: "8200", InstanceID: "i2", Name: "B"},
		{WorkshopID: "8300", InstanceID: "i3", Name: "C"}, {WorkshopID: "8400", InstanceID: "i4", Name: "D"}, {WorkshopID: "8500", InstanceID: "i5", Name: "E"}}
	batch, err := st.CreateCreditBatch(e.Now(), items)
	if err != nil {
		t.Fatal(err)
	}
	page := "https://steamcommunity.com/sharedfiles/filedetails/?id=8300"
	for _, it := range []store.CreditItem{
		{BatchID: batch, WorkshopID: "8100", State: "done"},
		{BatchID: batch, WorkshopID: "8200", State: "retained", Result: "retained: still used by a pack"},
		{BatchID: batch, WorkshopID: "8300", State: "failed", Result: "failed:15; SteamCMD copy retained; " + page},
		{BatchID: batch, WorkshopID: "8400", State: "subscribed", Result: "waiting for Steam installation"},
	} {
		if err := st.SaveCreditItem(it); err != nil {
			t.Fatal(err)
		}
	}
	id := api.tasks.Begin(view.TaskCreditReplace, "SteamCMD mods", nil)
	active := store.CreditItem{BatchID: batch, WorkshopID: "8400", State: "subscribed"}
	if _, done, failed, err := api.creditProgress(e.App, id, map[int64]bool{batch: true}, &active); err != nil || done != 3 || failed != 1 {
		t.Fatalf("done %d failed %d %v", done, failed, err)
	}
	var row *view.TaskRow
	for _, r := range api.Tasks().Rows {
		if r.ID == id {
			row = &r
		}
	}
	if row == nil {
		t.Fatal("no task row")
	}
	if row.Count != "3 / 5" || row.Pct != 60 || !row.Bar {
		t.Fatalf("progress %q %d%% bar %v, want 3 / 5 and 60%%", row.Count, row.Pct, row.Bar)
	}
	states := map[string]string{}
	for _, it := range row.Items {
		states[it.Ref] = it.State
		if it.Ref == "i3" && (!strings.Contains(it.Why, "failed:15") || !strings.Contains(it.Why, page)) {
			t.Errorf("failure lost its EResult or page: %q", it.Why)
		}
		if it.Bytes != 0 || it.Got != 0 || it.DownloadSize != 0 {
			t.Errorf("invented byte progress: %+v", it)
		}
	}
	want := map[string]string{"i1": app.ItemOK, "i2": app.ItemOK, "i3": app.ItemFail, "i4": app.ItemRun, "i5": app.ItemWait}
	for ref, s := range want {
		if states[ref] != s {
			t.Errorf("item %s is %q, want %q (%v)", ref, states[ref], s, states)
		}
	}
}

// ruleAPIEvents collects the events that arrive within d.
func ruleAPIEvents(events chan string, d time.Duration) []string {
	var out []string
	deadline := time.After(d)
	for {
		select {
		case ev := <-events:
			out = append(out, ev)
		case <-deadline:
			return out
		}
	}
}

// TestRuleAPICreditTaskEvents: docs/api/steam-credit.md "Background task": task events reuse
// "tasks": a change sends {} at most once per tick (500 ms) however many changes came in it;
// an ended credit task sends at once, with ended.ok true only for done; there is no
// credit-progress event.
func TestRuleAPICreditTaskEvents(t *testing.T) {
	t.Parallel()
	_, api, events := fixture(t)
	ruleAPIEvents(events, 50*time.Millisecond) // the fixture's own
	for range 20 {
		api.tasksChanged()
	}
	evs := ruleAPIEvents(events, taskTick+200*time.Millisecond)
	if n := strings.Count(strings.Join(evs, "\n"), "tasks {}"); n != 1 {
		t.Fatalf("20 changes in one tick sent %d events: %q", n, evs)
	}

	part := api.tasks.Begin(view.TaskCreditReplace, "SteamCMD mods", nil)
	done := api.tasks.Begin(view.TaskCreditReplace, "SteamCMD mods", nil)
	api.tasks.Finish(part, app.TaskPartial, "some failed")
	api.tasks.Finish(done, app.TaskDone, "replaced")
	evs = ruleAPIEvents(events, 80*time.Millisecond) // well inside a tick: ended is not held back
	ended := map[string]string{}
	for _, ev := range evs {
		if strings.Contains(ev, "credit-progress") {
			t.Errorf("a credit-progress event: %s", ev)
		}
		for _, id := range []string{part, done} {
			if strings.HasPrefix(ev, "tasks ") && strings.Contains(ev, `"ended"`) && strings.Contains(ev, `"id":"`+id+`"`) {
				ended[id] = ev
			}
		}
	}
	if !strings.Contains(ended[part], `"ok":false`) || !strings.Contains(ended[part], view.TaskCreditReplace) {
		t.Errorf("partly done credit task: %q", ended[part])
	}
	if !strings.Contains(ended[done], `"ok":true`) {
		t.Errorf("done credit task: %q", ended[done])
	}
}

// TestRuleAPIFrontendGuards runs testdata/ruleAPI-credit.mjs (the credit question's frontend).
func TestRuleAPIFrontendGuards(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", "testdata/ruleAPI-credit.mjs")).CombinedOutput(); err != nil {
		t.Fatalf("ruleAPI-credit.mjs: %v\n%s", err, out)
	}
}

// TestRuleAPICreditAcceptanceSharesTask: docs/api/steam-credit.md "Query and answer": an
// acceptance is stored before the task starts (a failed start keeps it for the next launch),
// and acceptances while one replacement runs share its task ID.
func TestRuleAPICreditAcceptanceSharesTask(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	batch, _ := guiCreditBatch(t, e)
	e.WriteFile(filepath.Join(e.Game, steamworks.LibName), "fake DLL")
	started, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	e.App.SteamWorker = func(string, []string) (string, error) {
		once.Do(func() { close(started) })
		<-release
		return "ITEM 8100 ok 1\nDONE subscribe 1", nil
	}
	defer close(release)

	api.mu.Lock()
	api.creditClosed = true // the task cannot start
	api.mu.Unlock()
	if _, err := api.CreditAnswer([]int64{batch}, true); err == nil {
		t.Fatal("the task started in a closing window")
	}
	if bs, _ := e.App.Store.CreditBatches("replacing"); len(bs) != 1 || bs[0].ID != batch {
		t.Fatalf("the acceptance was not kept: %+v", bs)
	}
	api.mu.Lock()
	api.creditClosed = false
	api.mu.Unlock()

	first, err := api.CreditAnswer([]int64{batch}, true)
	if err != nil || first.TaskID == "" {
		t.Fatalf("%+v %v", first, err)
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("Steam call did not start")
	}
	again, err := api.CreditAnswer([]int64{batch}, true)
	if err != nil || again.TaskID != first.TaskID {
		t.Fatalf("a second acceptance did not share the running task: %+v %v (first %s)", again, err, first.TaskID)
	}
	if _, err := api.TaskAct("stop", []string{first.TaskID}, ""); err != nil {
		t.Fatal(err)
	}
}
