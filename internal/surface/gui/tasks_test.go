//go:build windows || cgo

package gui

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

func endedTask(t *testing.T, api *API, kind string) view.TaskRow {
	t.Helper()
	for deadline := time.Now().Add(workLimit); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		for _, r := range api.Tasks().Rows {
			if r.Kind == kind && r.Group != "run" && r.Group != "queue" {
				return r
			}
		}
	}
	t.Fatalf("no %s task ended", kind)
	return view.TaskRow{}
}

// Mod library's actions on folders are background tasks (16 §2.16): queued, one item at a time,
// one failure does not stop the rest, every item keeps its result.
func TestLibraryActionIsATask(t *testing.T) {
	t.Parallel()
	_, api, _ := fixture(t)
	// neither copy is hidden: unhide fails on each, and says why
	text, err := api.LibraryDo(view.LibUnhide, []string{"pkg:tester.b", "no.such.mod"})
	if err != nil || !strings.Contains(text, "queue") && !strings.Contains(text, "队列") {
		t.Fatalf("submit: %q %v", text, err)
	}
	r := endedTask(t, api, view.LibUnhide)
	if r.State != app.TaskFailed || len(r.Items) != 2 {
		t.Fatalf("task %+v", r)
	}
	for _, it := range r.Items {
		if it.State != app.ItemFail || it.Why == "" {
			t.Fatalf("item %+v", it)
		}
	}
	if !hasAct(r, "retry") || !hasAct(r, "forget") || hasAct(r, "stop") {
		t.Fatalf("acts %+v", r.Acts)
	}
	if _, err := api.TaskAct("retry", []string{r.ID}, r.Items[0].Ref); err != nil {
		t.Fatal(err)
	}
	if n := len(api.Tasks().Rows); n != 2 {
		t.Fatalf("%d tasks after a retry of one item", n)
	}
	for deadline := time.Now().Add(workLimit); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if p := api.Tasks(); p.Running+p.Queued == 0 {
			break
		}
	}
	if p := api.Tasks(); p.Unseen != 1 { // the retry failed again; the first one was looked at by retrying it
		for _, x := range p.Rows {
			t.Logf("%s %s %s seen=%v %s", x.ID, x.Kind, x.State, x.Seen, x.Line)
		}
		t.Fatalf("%d failures are news", p.Unseen)
	}
	api.TasksSeen()
	if _, err := api.TaskAct("forget", []string{r.ID}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := api.TaskAct("undo", nil, ""); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, x := range api.Tasks().Rows {
		found = found || x.ID == r.ID
	}
	if !found {
		t.Fatal("undo did not put the task back")
	}
}

// The window's own jobs are recorded too: a scan that cannot start is a failed task.
func TestScanIsATask(t *testing.T) {
	t.Parallel()
	_, api, _ := fixture(t)
	api.Exe = t.TempDir() + "/none.exe"
	api.Scan()
	r := endedTask(t, api, view.TaskScan)
	if r.State != app.TaskFailed || r.Line == "" || hasAct(r, "stop") || !hasAct(r, "retry") {
		t.Fatalf("scan task %+v", r)
	}
}

func hasAct(r view.TaskRow, id string) bool {
	for _, a := range r.Acts {
		if a.ID == id {
			return true
		}
	}
	return false
}

// move to the recycle bin runs as one batch (16 §2.16): every item checked, the folders moved together,
// one failure kept on its item, and the library rescanned once at the end.
func TestTrashBatch(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	var mu sync.Mutex
	var moved []string
	e.App.TrashFunc = func(p string) error {
		mu.Lock()
		defer mu.Unlock()
		moved = append(moved, p)
		return os.RemoveAll(p)
	}
	if _, err := api.LibraryDo(view.LibDelete, []string{"pkg:tester.b", "no.such.mod"}); err != nil {
		t.Fatal(err)
	}
	r := endedTask(t, api, view.LibDelete)
	if r.State != app.TaskPartial || len(moved) != 1 {
		t.Fatalf("state %s, moved %v", r.State, moved)
	}
	if r.Items[0].State != app.ItemOK || r.Items[1].State != app.ItemFail || r.Items[1].Why == "" {
		t.Fatalf("items %+v", r.Items)
	}
	// the scan after the batch: the mod is gone from the library
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	if m, err := st.Ix.ResolveOne("pkg:tester.b"); err == nil && m.Status == "live" {
		t.Fatal("the library was not rescanned")
	}
}

func TestLibraryResubscribeSteamQueue(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	e.App.TrashFunc = os.RemoveAll
	refs := []string{"ws:1001"} // already enabled in the current list
	for n := 0; n < 50; n++ {
		id := fmt.Sprint(9000 + n)
		e.AddWorkshop(id, testkit.Sample("tester.m"+id, "Mod "+id))
		refs = append(refs, "ws:"+id)
	}
	e.MustRun("scan")
	e.WriteFile(filepath.Join(e.Game, steamworks.LibName), "fake")
	var calls [][]string
	var mu sync.Mutex
	e.App.SteamWorker = func(_ string, args []string) (string, error) {
		mu.Lock()
		calls = append(calls, append([]string{}, args...))
		mu.Unlock()
		var lines []string
		for _, id := range args[1:] {
			if args[0] == steamworks.Subscribe {
				if _, err := os.Lstat(filepath.Join(e.Workshop, id)); !os.IsNotExist(err) {
					return "", fmt.Errorf("Subscribe before folder cleanup: %s: %v", id, err)
				}
			}
			n, _ := strconv.ParseUint(id, 10, 64)
			lines = append(lines, steamworks.ItemLine(n, "ok", 1))
		}
		return strings.Join(append(lines, steamworks.DoneLine(args[0], len(args)-1)), "\n"), nil
	}
	p, err := api.LibraryPreview(view.LibResub, refs[:1])
	if err != nil || !p.Apply || !strings.Contains(strings.Join(p.Lines, " "), "local edits") {
		t.Fatalf("preview: %+v %v", p, err)
	}
	if text, err := api.LibraryDo(view.LibResub, refs); err != nil || !strings.Contains(text, "queue") {
		t.Fatalf("queue: %s %v", text, err)
	}
	r := endedTask(t, api, view.LibResub)
	if r.State != app.TaskDone || len(r.Items) != 51 {
		t.Fatalf("task: %+v", r)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(calls) != 6 {
		t.Fatalf("calls: %v", calls)
	}
	for n, want := range []string{"unsubscribe", "subscribe", "watch", "unsubscribe", "subscribe", "watch"} {
		size := 51
		if n >= 3 {
			size = 2
		}
		if calls[n][0] != want || len(calls[n]) != size {
			t.Fatalf("call %d: %v", n, calls[n])
		}
	}
}

func TestSteamWatchTaskLiveProgressAndStop(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	e.App.TrashFunc = os.RemoveAll
	e.WriteFile(filepath.Join(e.Game, steamworks.LibName), "fake")
	e.App.SteamWorker = func(_ string, args []string) (string, error) { return "ITEM 1001 ok 1\nDONE " + args[0] + " 1", nil }
	sampled := make(chan struct{})
	cancelled := make(chan struct{})
	e.App.SteamWorkerStream = func(ctx context.Context, _ string, args []string, line func(string)) error {
		line("PROGRESS 1001 45 100 21")
		close(sampled)
		<-ctx.Done()
		close(cancelled)
		return ctx.Err()
	}
	if _, err := api.LibraryDo(view.LibResub, []string{"no.such.mod", "ws:1001"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-sampled:
	case <-time.After(5 * time.Second):
		t.Fatal("no live progress")
	}
	row := api.Tasks().Rows[0]
	if row.Items[1].Got != 45 || row.Items[1].DownloadSize != 100 || row.Items[1].State != app.ItemRun || row.Pct != 72 {
		t.Fatalf("%+v", row)
	}
	data, _ := json.Marshal(row.Items[1])
	if !strings.Contains(string(data), `"got":45`) || !strings.Contains(string(data), `"downloadSize":100`) {
		t.Fatalf("%s", data)
	}
	if _, err := api.TaskAct("stop", []string{row.ID}, ""); err != nil {
		t.Fatal(err)
	}
	select {
	case <-cancelled:
	case <-time.After(3 * time.Second):
		t.Fatal("stop did not cancel watch")
	}
	end := endedTask(t, api, view.LibResub)
	if end.State != app.TaskStopped || end.Items[1].State != app.ItemSkip || end.Items[0].State != app.ItemFail {
		t.Fatalf("%+v", end)
	}
}

// A backup confirmed while an earlier backup of the same Mod still waits does what its
// confirmation said: the current list uses it, not the earlier one (07 §5.2; VM round 13,
// finding 6: the list stayed on the first, while the game loads the second from Mods/). One
// queued once the list already uses a backup leaves the list as it is, as its preview says.
func TestRule07SecondQueuedBackupIsUsed(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	inList := func() string {
		t.Helper()
		st, err := locked(api, e.App.Loadout)
		if err != nil {
			t.Fatal(err)
		}
		for _, en := range st.List {
			if m := st.Ix.ByID[en.Instance]; m != nil && m.PackageID == "tester.a" {
				return filepath.ToSlash(m.RealPath)
			}
		}
		return ""
	}
	ix, err := locked(api, e.App.Index)
	if err != nil {
		t.Fatal(err)
	}
	ref := ""
	for _, m := range ix.Mods {
		if m.PackageID == "tester.a" {
			ref = ix.Ref(m.ID)
		}
	}
	ended := func(n int) {
		t.Helper()
		for deadline := time.Now().Add(workLimit); ; time.Sleep(10 * time.Millisecond) {
			done := 0
			for _, r := range api.tasks.List() {
				if r.State == app.TaskDone {
					done++
				} else if r.Ended() {
					t.Fatalf("task %+v", r)
				}
			}
			if done >= n {
				return
			}
			if time.Now().After(deadline) {
				t.Fatal("the backups did not end")
			}
		}
	}
	api.filesMu.Lock() // the first backup waits
	for _, kind := range []string{view.LibPin, view.LibPinMods} {
		if _, err := api.LibraryDo(kind, []string{ref}); err != nil {
			t.Fatal(err)
		}
	}
	api.filesMu.Unlock()
	ended(2)
	second := inList()
	if !strings.HasSuffix(second, "/RimWorld/Mods/Alpha-1001") {
		t.Fatalf("the list uses %s, not the second backup", second)
	}
	if _, err := api.LibraryDo(view.LibPin, []string{ref}); err != nil {
		t.Fatal(err)
	}
	ended(3)
	if got := inList(); got != second {
		t.Fatalf("a backup of a copy the list does not use changed the list to %s", got)
	}
}

// 16 §2.14, §2.16: the upload has a background task, but a retry is only
// offered for an accepted report whose attachment is still in this session.
func TestSuspectUploadTask(t *testing.T) {
	e, api, events := fixture(t)
	t.Setenv("RIMARCHO_SUSPECT_URL", "http://127.0.0.1:1/suspect")
	p, err := api.SuspectPreview("1001", "")
	if err != nil || p.Files == nil || p.CanUpload {
		t.Fatalf("preview %+v %v", p, err)
	}
	stale := strings.Replace(p.Body, "1001", "1002", 1)
	if _, err := api.SuspectSend("1001", "private note", stale); err == nil || !strings.Contains(err.Error(), view.T("Source data changed. Preview it again.")) {
		t.Fatalf("unchecked stale preview: %v", err)
	}
	id, err := api.SuspectUpload("1001", "private note", stale)
	if err != nil || id == "" {
		t.Fatal(id, err)
	}
	waitSettingEnd(t, events, id)
	row := endedTask(t, api, view.TaskSuspectUpload)
	if row.ID != id || row.State != app.TaskFailed || hasAct(row, "retry") {
		t.Fatalf("changed preview: %+v", row)
	}
	find := func(id string) view.TaskRow {
		for _, r := range api.Tasks().Rows {
			if r.ID == id {
				return r
			}
		}
		t.Fatal("missing task", id)
		return view.TaskRow{}
	}
	for _, n := range []int{0, 14} {
		id = api.beginSelf(view.TaskSuspectUpload, "ws:1001", func() error { return nil })
		api.tasks.Update(id, func(t *app.Task) { t.Frac = .5 })
		if r := find(id); r.Pct != 50 || !hasAct(r, "stop") {
			t.Fatalf("progress: %+v", r)
		}
		api.finishSuspectUpload(id, e.App.Home, view.SuspectRetry{}, &app.SuspectUploadError{Number: n})
		waitSettingEnd(t, events, id)
		if r := find(id); r.State != app.TaskPartial || hasAct(r, "retry") != (n > 0) {
			t.Fatalf("accepted %d: %+v", n, r)
		}
		if _, err := api.TaskAct("retry", []string{id}, ""); (err == nil) != (n > 0) {
			t.Fatalf("retry %d: %v", n, err)
		}
		if _, err := api.TaskAct("retry", []string{id}, ""); err == nil {
			t.Fatal("duplicate retry")
		}
	}
	retryID := api.tasks.List()[0].ID
	if retryID == id {
		t.Fatal("missing retry task")
	}
	waitSettingEnd(t, events, retryID)
	if r := find(retryID); r.State != app.TaskPartial || hasAct(r, "retry") {
		t.Fatalf("missing attachment: %+v", r)
	}
	data, err := os.ReadFile(filepath.Join(e.App.Home, "tasks.json"))
	if err != nil || strings.Contains(string(data), "private note") || strings.Contains(string(data), "workshop\\\"") {
		t.Fatalf("private task data: %s %v", data, err)
	}
}

// A failed replacement offers no Undo and keeps the rows available for retry.
func TestTaskHistoryClearWriteFailure(t *testing.T) {
	e, api, _ := fixture(t)
	id := api.tasks.Begin(view.TaskScan, "main", nil)
	api.tasks.Finish(id, app.TaskDone, "done")
	e.MkdirAll(filepath.Join(e.Home, "tasks.json.tmp"))
	for _, act := range []string{"clear", "forget"} {
		if text, err := api.TaskAct(act, []string{id}, ""); err == nil || text != "" {
			t.Errorf("%s: %q, %v", act, text, err)
		}
		if len(api.Tasks().Rows) == 0 {
			t.Fatal("lost row after failed edit")
		}
	}
}
