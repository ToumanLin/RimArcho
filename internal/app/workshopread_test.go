package app

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestRule11VersionPages: 11 §1 history is paged by Steam change offset,
// not deduplicated manifest IDs. Only confirmed pages are cached for 15 minutes.
func TestRule11VersionPages(t *testing.T) {
	root := t.TempDir()
	now := time.Unix(1700000000, 0).UTC()
	calls := 0
	read := func(offset uint32, refresh bool) WorkshopHistoryPage {
		t.Helper()
		p, err := historyPage(context.Background(), root, "42", offset, refresh, now, func(ctx context.Context, emit func(connectorEvent)) error {
			calls++
			if ctx.Value(historyOffsetKey{}) != offset {
				t.Fatal("offset")
			}
			for n := offset; n < offset+30 && n < 633; n++ {
				emit(connectorEvent{Stage: "revision", ID: 42, Version: uint64(n), Manifest: 87, Notes: "note"})
			}
			emit(connectorEvent{Stage: "history", ID: 42, Manifest: 99, Total: 633})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	if p := read(0, false); p.Cached || len(p.Rows) != 30 || p.Next != 30 || p.Total != 633 {
		t.Fatal(p)
	}
	if p := read(0, false); !p.Cached || calls != 1 || p.Rows[0].Notes != "note" {
		t.Fatal(p)
	}
	if p := read(630, false); p.Cached || len(p.Rows) != 3 || p.Next != 0 || p.Rows[0].Current {
		t.Fatal(p)
	}
	if read(0, true).Cached || calls != 3 {
		t.Fatal("refresh")
	}
	now = now.Add(15 * time.Minute)
	if read(0, false).Cached || calls != 4 {
		t.Fatal("stale")
	}
	if err := os.WriteFile(filepath.Join(root, "42", "0.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if read(0, false).Cached || calls != 5 {
		t.Fatal("corrupt")
	}
	_, err := historyPage(context.Background(), root, "42", 30, false, now, func(ctx context.Context, emit func(connectorEvent)) error {
		emit(connectorEvent{Stage: "revision", ID: 42, Manifest: 99})
		return nil
	})
	if err == nil {
		t.Fatal("accepted partial page")
	}
}

// TestRule11SessionIsolation: 11 §1 anonymous batch jobs stop at their own
// receipt. A failed item cannot consume or authorize the next item's writes.
func TestRule11SessionIsolation(t *testing.T) {
	ctx, closeBatch := withVerifySession(context.Background(), 2)
	defer closeBatch()
	nested, closeNested := withVerifySession(ctx, 1)
	defer closeNested()
	if ctx.Value(verifySessionKey{}) == nil || nested != ctx {
		t.Fatal("lost shared session")
	}
	var rows []connectorEvent
	read := func(s *bufio.Scanner, id uint64) (int, bool) {
		return readSessionReceipt(s, id, func(e connectorEvent) { rows = append(rows, e) }, func() {})
	}
	events := "{\"stage\":\"login\"}\n{\"stage\":\"end\",\"id\":7,\"code\":3}\n{\"stage\":\"verified\",\"id\":8}\n{\"stage\":\"end\",\"id\":8,\"code\":0}\n"
	s := bufio.NewScanner(strings.NewReader(events))
	if code, ok := read(s, 7); !ok || code != 3 || len(rows) != 0 {
		t.Fatal(rows)
	}
	if code, ok := read(s, 8); !ok || code != 0 || len(rows) != 1 || rows[0].ID != 8 {
		t.Fatal(rows)
	}
	for _, bad := range []string{"", "not json", "{\"stage\":\"end\",\"id\":7}", "{\"stage\":\"verified\",\"id\":8}"} {
		if _, ok := read(bufio.NewScanner(strings.NewReader(bad)), 8); ok {
			t.Fatal(bad)
		}
	}
}

// TestRule11WorkshopSearchIndex accepts complete Steam history across page boundaries,
// never another item's rows or incomplete results (11 §2.4).
func TestRule11WorkshopSearchIndex(t *testing.T) {
	const pin = 4748309606693150493
	read := func(item uint64, count uint32) (WorkshopHistoryPage, error) {
		return readWorkshopIndex(42, func(emit func(connectorEvent)) error {
			emit(connectorEvent{Stage: "login"})
			for i := 0; i < 632; i++ {
				emit(connectorEvent{Stage: "revision", ID: item, Version: uint64(1700000000 - i), Manifest: pin, Notes: "Winter"})
			}
			emit(connectorEvent{Stage: "history", ID: 42, Manifest: pin, Total: count})
			return nil
		})
	}
	p, err := read(42, 632)
	if err != nil || len(p.Rows) != 632 || p.Rows[631].Manifest != "4748309606693150493" || p.Rows[631].Notes != "Winter" {
		t.Fatal(err, len(p.Rows))
	}
	if _, err := read(42, 633); err == nil {
		t.Fatal("partial history")
	}
	if _, err := read(43, 632); err == nil {
		t.Fatal("wrong item")
	}
}

// TestRule11BatchHistory: 11 §1 an explicit refresh shares only anonymous history
// requests, deduplicates IDs, and keeps other results if an item fails.
func TestRule11BatchHistory(t *testing.T) {
	var first *historyWindow
	var calls []string
	run := func(ctx context.Context, id string) (WorkshopHistoryPage, error) {
		s, ok := ctx.Value(historySessionKey{}).(*historyWindow)
		if !ok || s == nil || ctx.Value(verifySessionKey{}) != nil {
			t.Fatal("not an isolated history session")
		}
		if first == nil {
			first = s
		} else if first != s {
			t.Fatal("second session")
		}
		calls = append(calls, id)
		if id == "8" {
			return WorkshopHistoryPage{}, os.ErrNotExist
		}
		return WorkshopHistoryPage{Item: id, Indexed: id != "9", Total: 33}, nil
	}
	refs := []string{"ws:7", "https://steamcommunity.com/sharedfiles/filedetails/?id=7", "8", "9", "10"}
	got, err := historyBatch(context.Background(), refs, run)
	if err != nil || strings.Join(calls, ",") != "7,8,9,10" || len(got) != 4 || got[0].Err != nil || got[1].Err != os.ErrNotExist || got[2].Err == nil || got[3].Err != nil || got[3].Total != 33 {
		t.Fatal(got, err)
	}
	calls = nil
	if _, err = historyBatch(context.Background(), []string{"7", "bad"}, run); err == nil || len(calls) != 0 {
		t.Fatal("partial invalid batch")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = historyBatch(ctx, refs, run); err != context.Canceled || len(calls) != 0 {
		t.Fatal("canceled batch started")
	}
}

// TestRule11WarmSteam: 11 §1 only anonymous reads and staged downloads
// share a pipe. Interleaved history responses stay bound to their own ID.
func TestRule11WarmSteam(t *testing.T) {
	in, err := os.CreateTemp(t.TempDir(), "requests")
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	wire := `{"stage":"login"}
{"stage":"revision","id":8}
{"stage":"end","id":7,"code":3}
{"stage":"history","id":8,"total":1}
{"stage":"end","id":8,"code":0}
{"stage":"batch-end","code":0}
{"stage":"details","id":9}
{"stage":"batch-end","code":0}
{"stage":"complete","id":9}
{"stage":"batch-end","code":0}
`
	w := new(warmSteam)
	w.worker = anonymousSession{cmd: &exec.Cmd{Path: "fixture"}, cancel: func() {}, in: in, out: bufio.NewScanner(strings.NewReader(wire))}
	var events []connectorEvent
	emit := func(e connectorEvent) { events = append(events, e) }
	jobs := []warmJob{{Op: "history", Items: []uint64{7, 8}, Offset: 30}, {Op: "details", Items: []uint64{9}}, {Op: "download", Items: []uint64{9}, Output: "stage", Reuse: true}}
	for _, j := range jobs {
		if err := w.run(context.Background(), "fixture", j, emit); err != nil {
			t.Fatal(err)
		}
	}
	if len(events) != 6 || events[0].ID != 8 || events[1].Code != 3 || events[5].Stage != "complete" {
		t.Fatal(events)
	}
	for _, op := range []string{"verify", "collection-create", "account-download", "snapshot"} {
		if w.run(context.Background(), "fixture", warmJob{Op: op, Items: []uint64{1}}, emit) == nil {
			t.Fatal(op)
		}
	}
	if _, err = in.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(in)
	for _, job := range jobs {
		var msg warmJob
		if err := dec.Decode(&msg); err != nil || msg.Op != job.Op || !msg.Warm || msg.Offset != job.Offset || msg.Output != job.Output || msg.Reuse != job.Reuse {
			t.Fatal(err, msg)
		}
	}
	w.close()
	if w.worker.cmd != nil || w.idle != nil || w.run(context.Background(), "fixture", jobs[0], emit) != context.Canceled {
		t.Fatal("reused after shutdown")
	}
}

func TestWarmReceiptIsolation(t *testing.T) {
	for _, wire := range []string{
		`{"stage":"batch-end"}`,
		`{"stage":"revision","id":12}`,
		"{\"stage\":\"end\",\"id\":7}\n{\"stage\":\"revision\",\"id\":7}",
	} {
		s := anonymousSession{out: bufio.NewScanner(strings.NewReader(wire))}
		if warmReceipt(&s, warmJob{Op: "history", Items: []uint64{7}}, func(connectorEvent) {}, func() {}) != errSessionLost {
			t.Fatal(wire)
		}
	}
}

func TestHistoryReconnectOnlyOnce(t *testing.T) {
	var calls []string
	results, err := historyBatch(context.Background(), []string{"6", "7", "8"}, func(_ context.Context, id string) (WorkshopHistoryPage, error) {
		calls = append(calls, id)
		if id == "7" || len(calls) == 1 {
			return WorkshopHistoryPage{}, errSessionLost
		}
		if id == "8" {
			return WorkshopHistoryPage{}, os.ErrPermission
		}
		return WorkshopHistoryPage{Item: id, Indexed: true}, nil
	})
	if err != nil || strings.Join(calls, ",") != "6,6,7,7,8" || len(results) != 3 || results[0].Err != nil || results[1].Err != errSessionLost || results[2].Err != os.ErrPermission {
		t.Fatal(calls, results, err)
	}
}

func TestWarmWindowFailuresAreLocal(t *testing.T) {
	group := &historyWindow{started: time.Now(), pages: map[uint64][]connectorEvent{
		7: {{ID: 7, Stage: "revision"}, {ID: 7, Stage: "end", Code: 3}},
		8: {{ID: 8, Stage: "revision"}, {ID: 8, Stage: "history"}, {ID: 8, Stage: "end"}},
	}}
	a := new(App)
	ctx := context.WithValue(context.Background(), historySessionKey{}, group)
	var got []string
	emit := func(e connectorEvent) {
		if e.ID != 8 {
			t.Fatal(e)
		}
		got = append(got, e.Stage)
	}
	if a.warmHistory(ctx, 7, 0, false, group.started, emit) == nil {
		t.Fatal("accepted rejected history")
	}
	if err := a.warmHistory(ctx, 8, 0, false, group.started, emit); err != nil || strings.Join(got, ",") != "revision,history" || len(group.pages) != 0 {
		t.Fatal(err, got)
	}
	if _, err := readWorkshopIndex(7, func(func(connectorEvent)) error { return errSessionLost }); err != errSessionLost {
		t.Fatal(err)
	}
}

// TestRule11WarmReaders: detached readers and snapshots borrow one anonymous
// pipe across reads and staged downloads; only their root shuts it down (11 §1).
func TestRule11WarmReaders(t *testing.T) {
	root, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	in, err := os.CreateTemp(t.TempDir(), "requests")
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	wire := `{"stage":"details","id":42}
{"stage":"batch-end"}
{"stage":"failed","id":42}
{"stage":"batch-end"}
`
	w := root.workshopSession()
	w.worker = anonymousSession{cmd: &exec.Cmd{Path: "fixture"}, cancel: func() {}, in: in, out: bufio.NewScanner(strings.NewReader(wire))}
	first, err := root.ReadSession()
	if err != nil {
		t.Fatal(err)
	}
	snapshot := &App{Store: root.Store}
	snapshot.ReadOptions(first)
	ids := []string{"42"}
	err = first.warmTransfer(context.Background(), "fixture", "", ids, "details", func(connectorEvent) {})
	first.Close()
	if err != nil || w.idle == nil {
		t.Fatal("reader did not park the helper", err)
	}
	next, err := snapshot.ReadSession()
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	d := workshopDownload{a: next, base: t.TempDir(), ids: ids}
	if err = d.connectorBatch(next.warmTransfer, "fixture", ids, workshopObserver(nil), map[string]workshopOutcome{}); err != nil {
		t.Fatal(err)
	}
	if _, err = in.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(in)
	var read, download warmJob
	if dec.Decode(&read) != nil || dec.Decode(&download) != nil || read.Op != "details" || download.Op != "download" || !download.Reuse || filepath.Dir(download.Output) != d.base {
		t.Fatal(read, download)
	}
	if _, err = os.Stat(download.Output); !os.IsNotExist(err) {
		t.Fatal("staging survived", err)
	}
	if err = next.Store.SetMeta("cfg:network.research", ResearchOn); err != nil {
		t.Fatal(err)
	}
	root.CloseWorkshopSession()
	if w.worker.cmd != nil || w.idle != nil {
		t.Fatal("helper still parked")
	}
	if _, err = d.runProviders("", "anonymous", workshopObserver(nil)); err != context.Canceled {
		t.Fatal("shutdown reached fallback", err)
	}
}

// Shutdown interrupts a blocked receipt and rejects queued jobs without
// reporting a retryable pipe loss.
func TestWarmShutdownDuringReceipt(t *testing.T) {
	w := new(warmSteam)
	w.init()
	in, err := os.CreateTemp(t.TempDir(), "requests")
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	r, out := io.Pipe()
	defer r.Close()
	defer out.Close()
	w.worker = anonymousSession{cmd: &exec.Cmd{Path: "fixture"}, cancel: func() {}, in: in, out: bufio.NewScanner(r)}
	go func() { <-w.life.Done(); out.Close() }()
	results := make(chan error, 2)
	run := func() {
		results <- w.run(context.Background(), "fixture", warmJob{Op: "details", Items: []uint64{42}}, func(connectorEvent) {})
	}
	go run()
	if _, err = io.WriteString(out, "{\"stage\":\"login\"}\n"); err != nil {
		t.Fatal(err)
	}
	go run()
	w.close()
	for range 2 {
		if err = <-results; err != context.Canceled {
			t.Fatal(err)
		}
	}
}

// TestRule17WarmBlockOptIn: 17 §2.2. The legacy download wire format
// must not implicitly opt a warm session into anonymous HTTP cache reads.
func TestRule17WarmBlockOptIn(t *testing.T) {
	j := warmJob{Op: "download", Items: []uint64{42}}
	b, e := json.Marshal(j)
	if e != nil || strings.Contains(string(b), "publicBlocks") {
		t.Fatal(string(b), e)
	}
	j.PublicBlocks = true
	b, e = json.Marshal(j)
	if e != nil || !strings.Contains(string(b), `"publicBlocks":true`) {
		t.Fatal(string(b), e)
	}
}
