package analyze

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// testClock moves only when a test moves it.
type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *testClock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// defLibrary is an enabled Mod with n Def files named 0.xml and on, and the disabled Mods q
// and r, with one Def file each.
func defLibrary(t *testing.T, n int) []*Mod {
	root := t.TempDir()
	mod := func(name string, pos int) *Mod {
		return &Mod{Instance: name, Pkg: "test." + name, Name: name, Pos: pos, Dir: filepath.Join(root, name), SnapHash: []byte(name)}
	}
	p, q, r := mod("p", 1), mod("q", 0), mod("r", 0)
	for i := range n {
		write(t, filepath.Join(p.Dir, "Defs", "Sub", fmt.Sprintf("%d.xml", i)), defs(fmt.Sprintf(`<ThingDef><defName>T%d</defName></ThingDef>`, i)))
	}
	write(t, filepath.Join(q.Dir, "Defs", "Q.xml"), defs(`<ThingDef><defName>Q</defName></ThingDef>`))
	write(t, filepath.Join(r.Dir, "Defs", "R.xml"), defs(`<ThingDef><defName>R</defName></ThingDef>`))
	return []*Mod{p, q, r}
}

func mustRun(t *testing.T, in Input) Stats {
	t.Helper()
	out, err := Run(in)
	if err != nil {
		t.Fatal(err)
	}
	return out.Stats
}

// steps are the Def phase's own steps, and the wait for the disabled Mods' facts.
func (t *DefTimes) steps() time.Duration {
	return t.Folders + t.DLLs + t.List + t.Files + t.Waited
}

// offSteps are the disabled Mods' steps, beside the later layers.
func (t *DefTimes) offSteps() time.Duration { return t.Cached + t.DisabledList + t.DisabledFiles }

// Each moment of the Def phase is in one step: the time the reads and the cache take (the
// clock moves nowhere else) is exactly the steps', and the builder's two parts fill Files.
// The disabled Mods' steps are apart: Total has only the part Run waited for.
func TestDefTimesSteps(t *testing.T) {
	c := &testClock{t: time.Unix(1000, 0)}
	in := Input{Mods: defLibrary(t, 5), MM: "1.6", Workers: 3, now: c.now,
		read: func(path string, now func() time.Time) fileRead {
			c.add(time.Second)
			return timedRead(path, now)
		},
		Cached: func(instance, _ string) ([]DefFact, bool) {
			c.add(10 * time.Second)
			return nil, instance == "q"
		}}
	st := mustRun(t, in)
	d := st.DefTimes
	if d.Files != 5*time.Second || d.Cached != 20*time.Second || d.DisabledFiles != time.Second || d.Folders+d.DLLs+d.List+d.DisabledList != 0 {
		t.Errorf("steps %+v", d)
	}
	if d.Inactive != 21*time.Second || d.offSteps() != d.Inactive || d.Waited > d.Inactive {
		t.Errorf("disabled steps %+v", d)
	}
	if d.Total != 5*time.Second+d.Waited || d.steps() != d.Total || st.DefsMs != d.Total.Milliseconds() {
		t.Errorf("total %v, steps %v, DefsMs %d", d.Total, d.steps(), st.DefsMs)
	}
	if d.Enabled.Wait+d.Enabled.Build != d.Files || d.Disabled.Wait+d.Disabled.Build != d.DisabledFiles {
		t.Errorf("builder %+v %+v", d.Enabled, d.Disabled)
	}
	if d.Lookups != 2 || st.CachedMods != 1 || d.CPU != nil {
		t.Errorf("lookups %d, cached %d, CPU %v", d.Lookups, st.CachedMods, d.CPU)
	}
}

// With the real clock and files the steps leave only a small remainder, never less than 0,
// and the CPU time is the difference over the phase.
func TestDefTimesRealRun(t *testing.T) {
	var calls []time.Duration
	st := mustRun(t, Input{Mods: defLibrary(t, 50), MM: "1.6", CPU: func() (time.Duration, bool) {
		calls = append(calls, time.Duration(len(calls))*7*time.Second)
		return calls[len(calls)-1], true
	}})
	d := st.DefTimes
	if rest := d.Total - d.steps(); rest < 0 || st.DefsMs != d.Total.Milliseconds() || d.Inactive-d.offSteps() < 0 {
		t.Errorf("rest %v of %+v", rest, d)
	}
	if len(calls) != 2 || d.CPU == nil || *d.CPU != 7*time.Second {
		t.Errorf("CPU %v after %d calls", d.CPU, len(calls))
	}
	if e := d.Enabled; e.Files != 50 || e.Dirs != 2 || e.Failed != 0 || e.Bytes == 0 || d.Disabled.Files != 2 || d.Disabled.Dirs != 2 || d.Lookups != 0 {
		t.Errorf("enabled %+v, disabled %+v", e, d.Disabled)
	}
}

// What the workers measure is summed over them and is no part of the elapsed steps; the
// counts, the bytes and the longest read are over every worker's files.
func TestDefTimesReads(t *testing.T) {
	ms := time.Millisecond
	took := map[string]fileRead{ // opening and reading
		"0.xml": {open: 99 * ms},
		"1.xml": {open: 60 * ms, read: 40 * ms}, // 100 ms: slow
		"2.xml": {open: 500 * ms, read: 499 * ms},
		"3.xml": {read: time.Second},                            // stalled
		"4.xml": {open: 7 * time.Second, read: 2 * time.Second}, // the longest
		"5.xml": {open: 3 * time.Second, err: errors.New("device not ready")},
	}
	c := &testClock{t: time.Unix(1000, 0)}
	mods := defLibrary(t, 6)
	in := Input{Mods: mods, MM: "1.6", Workers: 4, now: c.now,
		read: func(path string, now func() time.Time) fileRead {
			f := took[filepath.Base(path)]
			if f.err == nil {
				f.b, f.err = os.ReadFile(path)
			}
			return f
		}}
	st := mustRun(t, in)
	d, e := st.DefTimes, st.DefTimes.Enabled
	size := func(name string) int64 {
		fi, err := os.Stat(filepath.Join(mods[0].Dir, "Defs", "Sub", name))
		if err != nil {
			t.Fatal(err)
		}
		return fi.Size()
	}
	want := FileTimes{Dirs: 2, Files: 6, Failed: 1, Open: 10659 * ms, Read: 3539 * ms,
		Longest: 9 * time.Second, LongestBytes: size("4.xml"), Slow: 5, Stalled: 3}
	for i := range 5 {
		want.Bytes += size(fmt.Sprintf("%d.xml", i))
	}
	if e != want {
		t.Errorf("enabled\n%+v\nwant\n%+v", e, want)
	}
	if d.Total != 0 || d.steps() != 0 {
		t.Errorf("the workers' sums reached the elapsed times: %+v", d)
	}
	if st.ParseErrors != 1 || st.Defs != 5 {
		t.Errorf("parse errors %d, defs %d: the failed file must count as before", st.ParseErrors, st.Defs)
	}
	if *d.Disabled != (FileTimes{Dirs: 2, Files: 2, Bytes: d.Disabled.Bytes, LongestBytes: d.Disabled.LongestBytes}) || d.Disabled.Bytes == 0 {
		t.Errorf("disabled %+v", d.Disabled)
	}
}

// No Def files: measured zeros. Disabled is nil when no disabled Mod was read, and zeros
// when one was and has no files.
func TestDefTimesNoFiles(t *testing.T) {
	empty := &Mod{Instance: "p", Pkg: "test.p", Pos: 1, Dir: t.TempDir()}
	off := &Mod{Instance: "q", Pkg: "test.q", Dir: t.TempDir()}
	cached := func(string, string) ([]DefFact, bool) { return nil, true }
	if d := mustRun(t, Input{Mods: []*Mod{empty, off}, MM: "1.6", Cached: cached}).DefTimes; d.Enabled.Files != 0 || d.Enabled.Longest != 0 || d.Disabled != nil || d.Lookups != 1 {
		t.Errorf("from the cache: %+v", d)
	}
	if d := mustRun(t, Input{Mods: []*Mod{empty, off}, MM: "1.6"}).DefTimes; d.Disabled == nil || d.Disabled.Files != 0 || d.Lookups != 0 {
		t.Errorf("from files: %+v", d)
	}
	if d := mustRun(t, Input{MM: "1.6"}).DefTimes; d.Disabled != nil || d.Enabled.Files != 0 {
		t.Errorf("no Mods: %+v", d)
	}
}

// timedRead reads what os.ReadFile reads and fails as it fails.
func TestTimedReadIsReadFile(t *testing.T) {
	dir := t.TempDir()
	paths := []string{dir, filepath.Join(dir, "missing.xml")}
	for _, n := range []int{0, 1, 511, 512, 513, 4096, 100_000} {
		p := filepath.Join(dir, fmt.Sprintf("%d.xml", n))
		if err := os.WriteFile(p, bytes.Repeat([]byte("ab\r\n"), n/4+1)[:n], 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
	}
	for _, p := range paths {
		want, wantErr := os.ReadFile(p)
		got := timedRead(p, time.Now)
		if !bytes.Equal(got.b, want) || cap(got.b) != cap(want) || fmt.Sprint(got.err) != fmt.Sprint(wantErr) {
			t.Errorf("%s: %d bytes of %d, %v; os.ReadFile: %d bytes of %d, %v", filepath.Base(p), len(got.b), cap(got.b), got.err, len(want), cap(want), wantErr)
		}
	}
	// the opening ends at the first lap, the reading at the second
	c := &testClock{t: time.Unix(0, 0)}
	n := 0
	got := timedRead(paths[2], func() time.Time {
		n++
		c.add(time.Duration(n) * time.Second)
		return c.now()
	})
	if got.open != 2*time.Second || got.read != 3*time.Second {
		t.Errorf("open %v, read %v", got.open, got.read)
	}
}
