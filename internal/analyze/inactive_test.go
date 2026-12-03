package analyze

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// outputJSON is everything a check saves or shows of out, without times.
func outputJSON(t *testing.T, out *Output) string {
	t.Helper()
	st := out.Stats
	st.DefsMs, st.PatchMs, st.TotalMs, st.HarmonyMs, st.PeakHeapMB, st.LiveHeapMB = 0, 0, 0, 0, 0, 0
	st.SlowestOp, st.SlowestMs = "", 0
	b, err := json.Marshal(struct {
		Content  map[string]*ContentState
		NewDefs  map[string][]DefFact
		Patches  []*PatchFact
		Findings []*Finding
		Stats    Stats
	}{out.Content, out.NewDefs, out.Patches, out.Findings, st})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// With InactiveLater, a reason that needs a disabled Mod's Defs waits for them inside Run,
// and once FinishInactive has run, the output is the one Run gives without it.
func TestInactiveLaterSameOutput(t *testing.T) {
	f := newFixture(t)
	want, err := Run(f.in)
	if err != nil {
		t.Fatal(err)
	}
	in := f.in
	in.InactiveLater = true
	got, err := Run(in)
	if err != nil {
		t.Fatal(err)
	}
	if p := patchBySeq(got, "modb", 2); p == nil || !strings.Contains(strings.Join(p.Reasons, " "), ReasonTargetInactive) {
		t.Fatalf("the reason did not wait for the disabled Mod's Defs: %+v", p)
	}
	if _, ok := got.NewDefs["modx"]; ok {
		t.Error("the disabled Mod's facts are in the output before FinishInactive")
	}
	got.FinishInactive()
	got.FinishInactive() // again: nothing
	if a, b := outputJSON(t, want), outputJSON(t, got); a != b {
		t.Errorf("output differs\nRun:\n%s\nInactiveLater:\n%s", a, b)
	}
	if got.Stats.DefTimes.Lookups != want.Stats.DefTimes.Lookups || got.Stats.CachedMods != want.Stats.CachedMods {
		t.Errorf("lookups %d / %d", got.Stats.DefTimes.Lookups, want.Stats.DefTimes.Lookups)
	}
}

// Without a failed operation that needs them, Run returns while the disabled Mods' files
// are still being read; FinishInactive waits for them and counts the wait in the Def phase.
func TestInactiveLaterDoesNotWait(t *testing.T) {
	mods := defLibrary(t, 3)
	release := make(chan struct{})
	in := Input{Mods: mods, MM: "1.6", InactiveLater: true,
		read: func(path string, now func() time.Time) fileRead {
			if !strings.Contains(filepath.ToSlash(path), "/p/") {
				<-release // a disabled Mod's file: held until the test lets it go
			}
			return timedRead(path, now)
		}}
	done := make(chan *Output)
	go func() {
		out, err := Run(in)
		if err != nil {
			t.Error(err)
		}
		done <- out
	}()
	var out *Output
	select {
	case out = <-done:
	case <-time.After(10 * time.Second):
		close(release)
		t.Fatal("Run waited for the disabled Mods' files")
	}
	if len(out.NewDefs["q"])+len(out.NewDefs["r"]) != 0 || out.Stats.DefTimes.Disabled != nil {
		t.Error("disabled facts before they were read")
	}
	go func() { time.Sleep(50 * time.Millisecond); close(release) }()
	w := out.FinishInactive()
	d := out.Stats.DefTimes
	if len(out.NewDefs["q"]) != 1 || len(out.NewDefs["r"]) != 1 || d.Disabled == nil || d.Disabled.Files != 2 {
		t.Errorf("after FinishInactive: %v %+v", out.NewDefs, d.Disabled)
	}
	if w < 40*time.Millisecond || d.Waited != w || out.Stats.DefsMs != d.Total.Milliseconds() || d.Total < w {
		t.Errorf("waited %v, DefTimes %+v", w, d)
	}
}

// The files are opened by more readers than there are parsing workers, never more than
// Readers at once, and in the same order for the builder.
func TestReadersOutnumberWorkers(t *testing.T) {
	const n = 64
	mods := defLibrary(t, n)
	var cur, peak atomic.Int32
	var mu sync.Mutex
	in := Input{Mods: mods[:1], MM: "1.6", Workers: 2, Readers: 8,
		read: func(path string, now func() time.Time) fileRead {
			c := cur.Add(1)
			mu.Lock()
			peak.Store(max(peak.Load(), c))
			mu.Unlock()
			time.Sleep(4 * time.Millisecond) // an antivirus scanning the file as it opens
			cur.Add(-1)
			return timedRead(path, now)
		}}
	out, err := Run(in)
	if err != nil {
		t.Fatal(err)
	}
	if p := peak.Load(); p <= 2 || p > 8 {
		t.Errorf("%d reads at once with 2 workers and 8 readers", p)
	}
	fs := out.NewDefs["p"]
	if len(fs) != n {
		t.Fatalf("%d defs", len(fs))
	}
	// the builder adds files in path order: 0.xml, 1.xml, 10.xml …
	for i := 1; i < n; i++ {
		if fs[i-1].File >= fs[i].File {
			t.Fatalf("files out of order: %s before %s", fs[i-1].File, fs[i].File)
		}
	}
	if got := fmt.Sprint(out.Stats.DefTimes.Enabled.Files); got != fmt.Sprint(n) {
		t.Errorf("files %s", got)
	}
}
