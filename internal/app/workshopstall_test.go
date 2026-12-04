package app_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
	stallText   = "Steam did not download it; check Steam (no download progress for 2 minutes)"
	removedText = "removed from the Workshop (the author deleted it or made it private)"
	deniedText  = "access denied by Steam: the author may have removed it from the Workshop or made it private"
	binNote     = "; the previous copy is in the recycle bin"
)

// stallFixture: four Workshop copies (8401 is an unsubscribed leftover) whose resubscribe
// downloads all stall, a fake Workshop API answering results, and a Steam folder with log.
func stallFixture(t *testing.T, results map[string]int, log logAt) (*testkit.Env, *[]string, map[int]string) {
	t.Helper()
	return stallFixtureLogs(t, results, map[string]logAt{"workshop_log.txt": log})
}

// logAt is a log's text, its lines stamped from now: the time Steam writes it.
type logAt func(now time.Time) string

// stallFixtureLogs writes logs (file name in Steam/logs → text) while the watch runs, as
// Steam does. Their times come from the clock at that moment, never from before the
// fixture's setup: under load the setup outlasted the 2 s the log reader allows, and a
// refusal stamped earlier counted as older than the watch.
func stallFixtureLogs(t *testing.T, results map[string]int, logs map[string]logAt) (*testkit.Env, *[]string, map[int]string) {
	t.Helper()
	steam := filepath.Join(t.TempDir(), "Steam")
	e := setup(t, false)
	for _, id := range []string{"8101", "8201", "8301", "8401"} {
		e.AddWorkshop(id, testkit.Sample("tester.m"+id, "M"+id))
	}
	e.Unsubscribe("8401")
	scanNow(t, e)
	steamDLL(e)
	e.App.TrashFunc = os.RemoveAll
	var calls [][]string
	e.App.SteamWorker = fakeSteamWorker(&calls)
	e.App.SteamWorkerStream = func(ctx context.Context, _ string, args []string, line func(string)) error {
		now := time.Now()
		for name, log := range logs {
			if log == nil {
				continue
			}
			if text := log(now); text != "" {
				e.WriteFile(filepath.Join(steam, "logs", name), text)
			}
		}
		for _, id := range args[1:] {
			var n uint64
			fmt.Sscan(id, &n)
			line(steamworks.ItemLine(n, "failed:download-stalled", 0))
		}
		line(steamworks.DoneLine(steamworks.Watch, len(args)-1))
		return nil
	}
	var mu sync.Mutex
	requests := &[]string{}
	if results != nil {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := r.ParseForm(); err != nil {
				t.Error(err)
			}
			mu.Lock()
			*requests = append(*requests, r.Form.Get("itemcount"))
			mu.Unlock()
			if results["fail"] != 0 {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			var parts []string
			for i := 0; ; i++ {
				id := r.Form.Get(fmt.Sprintf("publishedfileids[%d]", i))
				if id == "" {
					break
				}
				parts = append(parts, fmt.Sprintf(`{"publishedfileid":%q,"result":%d,"consumer_app_id":294100}`, id, results[id]))
			}
			fmt.Fprintf(w, `{"response":{"publishedfiledetails":[%s]}}`, strings.Join(parts, ","))
		}))
		t.Cleanup(srv.Close)
		e.App.SteamAPI = srv.URL
	}
	e.App.SteamClientRoots = func() []string { return []string{steam} }
	return e, requests, map[int]string{}
}

func resubscribeStalled(t *testing.T, e *testkit.Env, why map[int]string) *app.WorkshopOp {
	t.Helper()
	var mu sync.Mutex
	op, err := e.App.Workshop(steamworks.Resubscribe, []string{"ws:8101", "ws:8201", "ws:8301", "ws:8401"}, false, app.BatchCalls{
		Done: func(i int, err error) {
			mu.Lock()
			defer mu.Unlock()
			if _, twice := why[i]; twice {
				t.Errorf("item %d reported twice", i)
			}
			why[i] = fmt.Sprint(err)
		},
	})
	if err == nil || op == nil {
		t.Fatalf("stalled resubscribe: %+v %v", op, err)
	}
	return op
}

// wsLog is a line of Steam's workshop_log.txt as a real client writes it.
func wsLog(at time.Time, text string) string {
	return at.Format("[2006-01-02 15:04:05]") + " [AppID 294100] " + text
}

// 11 §2.3: a stalled resubscribe asks the Workshop API once for all stalled items; result 9
// says removed, Steam's log "Access Denied" says refused, the rest keeps the stall text.
// Items whose old folder went to the recycle bin say so; a leftover had none.
func TestResubscribeStallNamesRemovedAndDenied(t *testing.T) {
	t.Parallel()
	log := func(now time.Time) string {
		return strings.Join([]string{
			wsLog(now.Add(-time.Hour), "Download item 8101 result : Access Denied"), // before this call
			wsLog(now, "Download item 8301 requested by app"),
			wsLog(now, "Get details for item 8301 failed : Access Denied"),
			wsLog(now, "Download item 8301 result : Access Denied"),
			wsLog(now, "Download item 8401 result : Access Denied"),
		}, "\r\n")
	}
	e, requests, why := stallFixture(t, map[string]int{"8101": 1, "8201": 9, "8301": 1, "8401": 9}, log)
	op := resubscribeStalled(t, e, why)
	if len(*requests) != 1 || (*requests)[0] != "4" {
		t.Fatalf("want one request for the 4 stalled items: %v", *requests)
	}
	want := map[string]string{
		"8101": stallText,             // public, and its refusal in the log is older
		"8201": removedText + binNote, // result 9
		"8301": deniedText + binNote,  // public, refused in the log
		"8401": removedText,           // 9 wins over the log; a leftover had no folder to recycle
	}
	for i, it := range op.Items {
		if it.Result != want[it.WorkshopID] || why[i] != want[it.WorkshopID] {
			t.Errorf("%s: result %q, reported %q; want %q", it.WorkshopID, it.Result, why[i], want[it.WorkshopID])
		}
	}
	// the window shows them translated, whole
	view.SetLang("zh")
	defer view.SetLang("en")
	for _, s := range []string{removedText + binNote, deniedText + binNote, removedText} {
		if got := view.Text(s); got == s || strings.Contains(got, "the ") {
			t.Errorf("%q: %q", s, got)
		}
	}
}

// A failed request or no log leaves the stall text as it was; a later OK in the log
// clears an earlier refusal.
func TestResubscribeStallUnknownKeepsText(t *testing.T) {
	t.Parallel()
	log := func(now time.Time) string {
		return wsLog(now, "Download item 8101 result : Access Denied") + "\n" + wsLog(now, "Download item 8101 result : OK") + "\n"
	}
	e, requests, why := stallFixture(t, map[string]int{"fail": 1}, log)
	op := resubscribeStalled(t, e, why)
	if len(*requests) != 1 {
		t.Fatalf("requests: %v", *requests)
	}
	for i, it := range op.Items {
		if it.Result != stallText || why[i] != stallText {
			t.Errorf("%s: %q %q", it.WorkshopID, it.Result, why[i])
		}
	}
}

// A stall is reported while the other downloads go on: shortly after it, not at the end.
func TestResubscribeStallReportedWhileOthersDownload(t *testing.T) {
	t.Parallel()
	e, requests, why := stallFixture(t, map[string]int{"8101": 9}, nil)
	reported := make(chan string, 4)
	e.App.SteamWorkerStream = func(ctx context.Context, _ string, args []string, line func(string)) error {
		line(steamworks.ItemLine(8101, "failed:download-stalled", 0))
		select {
		case got := <-reported:
			if got != removedText+binNote {
				t.Errorf("reported %q", got)
			}
		case <-time.After(5 * time.Second):
			t.Error("the stall was not reported while the watch went on")
		}
		for _, id := range []uint64{8201, 8301, 8401} {
			line(steamworks.ItemLine(id, "ok", 5))
		}
		line(steamworks.DoneLine(steamworks.Watch, len(args)-1))
		return nil
	}
	op, err := e.App.Workshop(steamworks.Resubscribe, []string{"ws:8101", "ws:8201", "ws:8301", "ws:8401"}, false, app.BatchCalls{
		Done: func(i int, err error) {
			if err != nil {
				why[i] = err.Error()
				reported <- err.Error()
			}
		},
	})
	if err == nil || op.Items[0].Result != removedText+binNote || len(*requests) != 1 || len(why) != 1 {
		t.Fatalf("%+v %v %v %v", op, err, *requests, why)
	}
}
