package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/deps"
)

// Synthetic SteamCMD logs, written as SteamCMD 2026-12 writes them (Workshop IDs 8100 and
// 8101 are made up): console_log.txt says only which item it is on, bootstrap_log.txt its own
// update check, content_log.txt each item's stages and size.
const (
	fixtureBootstrap = "[2026-12-01 10:00:00] Checking for available updates...\n" +
		"[2026-12-01 10:00:00] Downloading manifest: https://client-update.example/steam_cmd_win64\n" +
		"[2026-12-01 10:00:01] Verifying installation...\n"
	fixtureLogin = "[2026-12-01 10:00:02] Loading Steam API...\n[2026-12-01 10:00:02] OK\n" +
		"[2026-12-01 10:00:02] Connecting anonymously to Steam Public...\n[2026-12-01 10:00:03] OK\n" +
		"[2026-12-01 10:00:03] Waiting for client config...\n[2026-12-01 10:00:03] OK\n"
	fixtureItem = "[2026-12-01 10:00:04] Downloading item 8100 ...\n"
	// content_log.txt, stamped the same second as the console line: it sorts after it
	fixturePrepare = "[2026-12-01 10:00:04] AppID 294100 Workshop update changed : Running Update,Reconfiguring,\n" +
		"[2026-12-01 10:00:04] AppID 294100 Workshop update changed : Running Update,Preallocating,\n" +
		"[2026-12-01 10:00:04] AppID 294100 preallocated 3 files (1 MB) \n"
	fixtureStarted = "[2026-12-01 10:00:05] AppID 294100 update started : download 0/1200000, store 0/0, reuse 0/0, delta 0/0, stage 0/1500000 \n" +
		"[2026-12-01 10:00:05] AppID 294100 Workshop update changed : Running Update,Downloading,Staging,\n" +
		"[2026-12-01 10:00:05] Downloading 9 chunks for depot 294100 (123)\n"
	fixtureCommit = "[2026-12-01 10:00:09] AppID 294100 Workshop update changed : Running Update,\n" +
		"[2026-12-01 10:00:09] AppID 294100 Workshop update changed : Running Update,Committing,\n"
	fixtureDone = "[2026-12-01 10:00:10] Success. Downloaded item 8100 to \"x:\\steamapps\\workshop\\content\\294100\\8100\" (1500000 bytes) \n"
)

// 11 §1: SteamCMD's console reports no bytes, so a Workshop download's running item takes
// its step from SteamCMD's bootstrap, console and content logs, and its bytes from what the
// process wrote since content_log.txt's "update started" line, out of that line's staged
// bytes (GitHub #75).
func TestRule11SteamCMDProgressSteps(t *testing.T) {
	for line, want := range map[string]string{
		"[2026-12-01 10:00:00] Checking for available updates...":                                        SteamCMDUpdate,
		"[  0%] Checking for available updates...":                                                       SteamCMDUpdate,
		"[ 42%] Downloading update (12,345 of 29,000 KB)...":                                             SteamCMDUpdate,
		"Logging in user 'fixture-player' [U:1:0] to Steam Public...":                                    SteamCMDLogin,
		"Waiting for user info...OK":                                                                     SteamCMDLogin,
		"Downloading item 8100 ...":                                                                      SteamCMDPrepare,
		"AppID 294100 Workshop update changed : Running Update,Reconfiguring,":                           SteamCMDPrepare,
		"AppID 294100 update started : download 0/10, store 0/0, reuse 0/0, delta 0/0, stage 0/20":       SteamCMDDownload,
		"AppID 294100 Workshop update changed : Running Update,Downloading,Staging,":                     SteamCMDDownload,
		"AppID 294100 Workshop update changed : Running Update,Verifying Installed,":                     SteamCMDVerify,
		"Validating active workshop item 8100 ...":                                                       SteamCMDVerify,
		"AppID 294100 Workshop update changed : Running Update,Committing,":                              SteamCMDCommit,
		"AppID 294100 Workshop update changed : Running Update,":                                         "",
		"AppID 294100 Workshop update changed : None":                                                    "",
		"AppID 228980 Workshop update changed : Running Update,Downloading,":                             "", // another app
		"Downloading 9 chunks for depot 294100 (123)":                                                    "",
		"HTTP/2 (SteamCache,1) - cache.example: depot/294100/manifest/1/5/2 - manifest request received": "",
	} {
		if got := steamCMDStepOf(line); got != want {
			t.Errorf("%q: step %q, want %q", line, got, want)
		}
	}
	if got := steamCMDStage("[x] AppID 294100 update started : download 0/1200000, store 0/0, reuse 0/0, delta 0/0, stage 0/1500000"); got != 1500000 {
		t.Errorf("stage %d", got)
	}
	if got := steamCMDStage("AppID 294100 update started : download 0/700, store 0/0, reuse 0/0, delta 0/0, stage 0/0"); got != 700 {
		t.Errorf("a download that stages nothing: %d", got)
	}

	// Two items in one run, the logs read as runWorkshopSteamCMD reads them.
	dir := t.TempDir()
	clock := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	var published [][]TaskItem
	w := &workshopTransfer{ctx: context.Background(), now: func() time.Time { return clock },
		items:   []TaskItem{{Ref: "ws:8100", Name: "Fixture A", State: ItemWait}, {Ref: "ws:8101", Name: "Fixture B", State: ItemWait}},
		changed: func(items []TaskItem) { published = append(published, items) }}
	var stepped []string
	w.step = func(id string, it TaskItem) { stepped = append(stepped, id+" "+it.Step) }
	console := filepath.Join(dir, "console_log.txt")
	logs := steamCMDLogs(filepath.Join(dir, "steamcmd.exe"), console, 0)
	add := func(name, text string) {
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		f.WriteString(text)
		f.Close()
	}
	read := func() {
		for _, l := range readSteamCMDLogs(logs) {
			if l.console {
				w.line(l.text)
			}
			w.note(l.text)
		}
	}
	running := func() TaskItem {
		t.Helper()
		last := published[len(published)-1]
		for _, it := range last {
			if it.State == ItemRun {
				return it
			}
		}
		t.Fatalf("no running item in %+v", last)
		return TaskItem{}
	}
	w.line("Downloading item 8100") // runWorkshopBatches names the batch's first item
	w.setStep(SteamCMDStart)
	if it := running(); it.Ref != "ws:8100" || it.Step != SteamCMDStart {
		t.Fatalf("started: %+v", it)
	}
	add("bootstrap_log.txt", fixtureBootstrap)
	read()
	if it := running(); it.Step != SteamCMDUpdate {
		t.Fatalf("SteamCMD's update: %+v", it)
	}
	add("console_log.txt", fixtureLogin)
	read()
	if it := running(); it.Step != SteamCMDLogin {
		t.Fatalf("login: %+v", it)
	}
	// the console line and the content log's first stages arrive in one read
	add("content_log.txt", fixturePrepare)
	add("console_log.txt", fixtureItem)
	read()
	if it := running(); it.Step != SteamCMDPrepare || it.Size != 0 {
		t.Fatalf("prepare: %+v", it)
	}
	w.sample(5000) // logs and SteamCMD's own files before the item's download
	add("content_log.txt", fixtureStarted)
	read()
	if it := running(); it.Step != SteamCMDDownload || it.Size != 1500000 || it.Got != 0 {
		t.Fatalf("download started: %+v", it)
	}
	clock = clock.Add(time.Second)
	w.sample(5000 + 600000)
	if it := running(); it.Got != 600000 || it.Moved != clock.UnixMilli() {
		t.Fatalf("40%%: %+v", it)
	}
	w.sample(5000 + 650000) // within half a second: not published, but kept
	if it := running(); it.Got != 600000 {
		t.Fatalf("published bytes twice within %s: %+v", steamCMDProgressEvery, it)
	}
	clock = clock.Add(time.Second)
	w.sample(5000 + 9000000) // log writes and the like: never past the item's size
	if it := running(); it.Got != 1500000 {
		t.Fatalf("capped: %+v", it)
	}
	// nothing new for a while: the items publish again, the step and bytes unchanged
	n := len(published)
	clock = clock.Add(steamCMDQuietEvery - time.Second)
	w.quiet()
	if len(published) != n {
		t.Fatal("published again before the quiet interval")
	}
	clock = clock.Add(time.Second)
	w.quiet()
	if it := running(); len(published) != n+1 || it.Got != 1500000 || it.Step != SteamCMDDownload {
		t.Fatalf("quiet: %d %+v", len(published)-n, it)
	}
	add("content_log.txt", fixtureCommit)
	read()
	if it := running(); it.Step != SteamCMDCommit {
		t.Fatalf("commit: %+v", it)
	}
	add("console_log.txt", fixtureDone)
	read()
	last := published[len(published)-1]
	if last[0].State != ItemOK || last[0].Step != "" || last[1].State != ItemRun || last[1].Step != SteamCMDPrepare || last[1].Size != 0 {
		t.Fatalf("next item: %+v", last)
	}
	// the second item's download counts from the bytes written when it starts
	add("console_log.txt", "[2026-12-01 10:00:11] Downloading item 8101 ...\n")
	add("content_log.txt", "[2026-12-01 10:00:11] AppID 294100 update started : download 0/100, store 0/0, reuse 0/0, delta 0/0, stage 0/200 \n")
	read()
	clock = clock.Add(time.Second)
	w.sample(5000 + 9000000 + 50)
	if it := running(); it.Ref != "ws:8101" || it.Step != SteamCMDDownload || it.Got != 50 || it.Size != 200 {
		t.Fatalf("second item: %+v", it)
	}
	if !slices.Contains(stepped, "8100 "+SteamCMDCommit) || !slices.Contains(stepped, "8101 "+SteamCMDDownload) {
		t.Fatalf("step calls: %v", stepped)
	}
}

// The log lines one read gains sort by time stamp, and within a second the bootstrap log
// (SteamCMD's updater) first, then the console log, then the content log;
// a log without stamps (Linux SteamCMD's console output) sorts before the stamped ones.
func TestReadSteamCMDLogsOrder(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) { os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600) }
	write("bootstrap_log.txt", "[2026-12-01 10:00:04] Verifying installation...\n")
	write("console_log.txt", "[2026-12-01 10:00:04] Connecting anonymously to Steam Public...\n[2026-12-01 10:00:05] Downloading item 8101 ...\n")
	write("content_log.txt", "[2026-12-01 10:00:04] AppID 294100 Workshop update changed : Running Update,Committing,\n[2026-12-01 10:00:05] AppID 294100 update started : x\ncontinued\n")
	logs := steamCMDLogs(filepath.Join(dir, "steamcmd.exe"), filepath.Join(dir, "console_log.txt"), 0)
	for i := range logs {
		logs[i].tail.off = 0 // these files were written before the run "started"
	}
	var got []string
	for _, l := range readSteamCMDLogs(logs) {
		got = append(got, strings.TrimPrefix(l.text, l.stamp))
	}
	want := []string{"Verifying installation...", "Connecting anonymously to Steam Public...", "AppID 294100 Workshop update changed : Running Update,Committing,",
		"Downloading item 8101 ...", "AppID 294100 update started : x", "continued"}
	if !slices.Equal(got, want) {
		t.Fatalf("order %q", got)
	}
	dir = t.TempDir()
	write("console_log.txt", "Downloading item 8101 ...\n")
	write("content_log.txt", "[2026-12-01 10:00:05] AppID 294100 update started : x\n")
	logs = steamCMDLogs(filepath.Join(dir, "steamcmd"), filepath.Join(dir, "console_log.txt"), 0)
	for i := range logs {
		logs[i].tail.off = 0
	}
	if l := readSteamCMDLogs(logs); len(l) != 2 || !l[0].console {
		t.Fatalf("unstamped console log: %+v", l)
	}
}

// scriptedSteamCMD is a fake SteamCMD run: it writes each stage's log lines and bytes, then
// waits until the observer has seen that stage's step before the next.
type scriptedSteamCMD struct {
	t       *testing.T
	logs    string
	mu      sync.Mutex
	written int64
	stages  []scriptedStage
	seen    func(step string, got int64) bool
	dump    func() any
}

type scriptedStage struct {
	file, text string
	written    int64
	step       string // the step the run waits to be published ("" none)
	got        int64  // and the item's bytes so far (0: any)
}

func (p *scriptedSteamCMD) Written() (int64, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.written, true
}

func (p *scriptedSteamCMD) Wait() error {
	for _, s := range p.stages {
		if s.text != "" {
			f, err := os.OpenFile(filepath.Join(p.logs, s.file), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
			if err != nil {
				return err
			}
			f.WriteString(s.text)
			f.Close()
		}
		p.mu.Lock()
		p.written = max(p.written, s.written)
		p.mu.Unlock()
		deadline := time.Now().Add(5 * time.Second)
		for s.step != "" && !p.seen(s.step, s.got) {
			if time.Now().After(deadline) {
				p.t.Errorf("step %s never published: %+v", s.step, p.dump())
				return nil
			}
			time.Sleep(2 * time.Millisecond)
		}
	}
	return nil
}

// A real run's loop publishes SteamCMD's steps and the item's share as they come: what a
// Workshop download task shows (GitHub #75).
func TestWorkshopRunPublishesSteamCMDSteps(t *testing.T) {
	base := t.TempDir()
	exe := filepath.Join(base, deps.SteamCMDExecutable())
	logs := filepath.Join(base, "logs")
	os.MkdirAll(logs, 0o755)
	// an earlier run's lines are not this run's
	os.WriteFile(filepath.Join(logs, "content_log.txt"), []byte(fixtureStarted+fixtureCommit), 0o600)
	var mu sync.Mutex
	var snapshots []TaskItem
	w := &workshopTransfer{ctx: context.Background(), items: []TaskItem{{Ref: "ws:8100", Name: "Fixture A", State: ItemWait}},
		changed: func(items []TaskItem) {
			mu.Lock()
			snapshots = append(snapshots, items[0])
			mu.Unlock()
		}}
	seen := func(step string, got int64) bool {
		mu.Lock()
		defer mu.Unlock()
		// the latest state: a later stage waits until the observer has caught up
		it := snapshots[len(snapshots)-1]
		return it.Step == step && (got == 0 || it.Got == got)
	}
	proc := &scriptedSteamCMD{t: t, logs: logs, seen: seen, dump: func() any { mu.Lock(); defer mu.Unlock(); return slices.Clone(snapshots) }, stages: []scriptedStage{
		{file: "bootstrap_log.txt", text: fixtureBootstrap, written: 1000, step: SteamCMDUpdate},
		{file: "console_log.txt", text: fixtureLogin, written: 2000, step: SteamCMDLogin},
		{file: "console_log.txt", text: fixtureItem, step: SteamCMDPrepare},
		{file: "content_log.txt", text: fixtureStarted + fixtureSources, step: SteamCMDDownload},
		{written: 2000 + 750000, step: SteamCMDDownload, got: 750000},
		{file: "content_log.txt", text: fixtureCommit, written: 2000 + 1500000, step: SteamCMDCommit},
		{file: "console_log.txt", text: fixtureDone},
	}}
	a := &App{SteamCMDPoll: time.Millisecond}
	a.SteamCMDStart = func(string, []string, bool) (SteamCMDProc, error) { return proc, nil }
	w.line("Downloading item 8100")
	w.rec = newSteamCMDRecorder("anonymous", 1, 1) // the run's record follows the same loop (17 §2.2)
	out, err := a.runWorkshopSteamCMD(exe, []string{"+quit"}, false, w)
	if err != nil {
		t.Fatal(err)
	}
	if rec := w.rec.record(time.Now(), "ok"); rec.CDN != "valve" || rec.Pop != "hkg1" || rec.Size != "lt16m" ||
		rec.Download == "none" || rec.FirstByte == "none" || rec.FirstByte == "never" || rec.Rate == "zero" || !w.rec.counter {
		t.Fatalf("record of the run: %+v", rec)
	}
	if !strings.Contains(out, "Success. Downloaded item 8100") || strings.Contains(out, "update started") {
		t.Fatalf("console output: %q", out)
	}
	mu.Lock()
	defer mu.Unlock()
	var steps []string
	half := false
	for _, it := range snapshots {
		if len(steps) == 0 || steps[len(steps)-1] != it.Step {
			steps = append(steps, it.Step)
		}
		half = half || it.Step == SteamCMDDownload && it.Size == 1500000 && it.Got == 750000
	}
	// runWorkshopBatches names the batch's first item before SteamCMD starts: it prepares
	want := []string{SteamCMDPrepare, SteamCMDQueued, SteamCMDStart, SteamCMDUpdate, SteamCMDLogin, SteamCMDPrepare, SteamCMDDownload, SteamCMDCommit, ""}
	if !slices.Equal(steps, want) {
		t.Fatalf("steps %q, want %q", steps, want)
	}
	if !half {
		t.Fatalf("no 50%% reading in %+v", snapshots)
	}
	if last := snapshots[len(snapshots)-1]; last.State != ItemOK {
		t.Fatalf("last: %+v", last)
	}
}

// An update of subscriptions (a batch task) takes SteamCMD's step and bytes per item as a
// subscription task does: the bar moves within the item, the phase stays the item's name
// (not "Steam is downloading"), and the step goes when the item is done. A subscription task
// counts the running item's share the same way (SetWorkshopProgress).
func TestSteamCMDStepInTasks(t *testing.T) {
	ts := OpenTasks("")
	hold, reported := make(chan struct{}), make(chan struct{})
	ts.Batch = func(_ string, _ []string, b BatchCalls) bool {
		b.Start(0)
		b.Step(0, SteamCMDDownload, 50, 200, 1234)
		close(reported)
		<-hold
		b.Done(0, nil)
		return true
	}
	sub := ts.Submit("subscription-update", LaneFiles, "2 mods", items("a", "b"))
	<-reported
	running := ts.List()[0]
	if it := running.Items[0]; it.Step != SteamCMDDownload || it.Got != 50 || it.Size != 200 || it.Moved != 1234 || running.Frac != 0.125 || running.Phase != "mod a" {
		t.Fatalf("%+v", running)
	}
	close(hold)
	if ended := waitEnded(t, ts, sub.ID); ended.Items[0].Step != "" {
		t.Fatalf("step kept after the item: %+v", ended.Items[0])
	}
	var task Task
	task.SetWorkshopProgress([]TaskItem{{Ref: "ws:1", State: ItemRun, Step: SteamCMDDownload, Got: 300, Size: 1000}, {Ref: "ws:2", State: ItemWait, Size: 1000}})
	if task.Frac != 0.15 {
		t.Fatalf("subscription share: %v", task.Frac)
	}
}
