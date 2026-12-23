package analyze

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/harmony"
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

// The output does not depend on when the disabled Mods' job ends: done before the Patch
// layer (as when the Def phase read them, before 1.1.9), or late, with a reason waiting
// for a disabled Mod's Defs (target-inactive) and the rest at the end of Run.
func TestInactiveJobSameOutput(t *testing.T) {
	f := newFixture(t)
	in := f.in
	testInactiveFirst = true
	t.Cleanup(func() { testInactiveFirst = false })
	want, err := Run(in)
	testInactiveFirst = false
	if err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	in = f.in
	in.read = func(path string, now func() time.Time) fileRead {
		if strings.Contains(filepath.ToSlash(path), "/modx/") {
			<-release // the disabled Mod's file: read only once the Patch layer runs
		}
		return timedRead(path, now)
	}
	in.Progress = func(l string) {
		if strings.HasPrefix(l, "patches: ") && strings.Contains(l, "operations") && strings.Contains(l, "/") {
			select {
			case <-release:
			default:
				close(release)
			}
		}
	}
	got, err := Run(in)
	if err != nil {
		t.Fatal(err)
	}
	if p := patchBySeq(got, "modb", 2); p == nil || !strings.Contains(strings.Join(p.Reasons, " "), ReasonTargetInactive) {
		t.Fatalf("the reason did not wait for the disabled Mod's Defs: %+v", p)
	}
	if a, b := outputJSON(t, want), outputJSON(t, got); a != b {
		t.Errorf("output differs\nfirst:\n%s\nlate:\n%s", a, b)
	}
	if got.Stats.DefTimes.Lookups != want.Stats.DefTimes.Lookups || got.Stats.CachedMods != want.Stats.CachedMods || len(got.NewDefs["modx"]) != 1 {
		t.Errorf("lookups %d / %d, modx %v", got.Stats.DefTimes.Lookups, want.Stats.DefTimes.Lookups, got.NewDefs["modx"])
	}
}

// The Patch and Harmony layers run while the disabled Mods' files are still being read;
// Run waits for them before it returns and counts the wait in the Def phase. The files are
// let go only once Run has begun to wait, and each moves the test's clock by a second.
func TestInactiveJobBesidePatches(t *testing.T) {
	mods := defLibrary(t, 3)
	write(t, filepath.Join(mods[0].Dir, "Patches", "P.xml"), patch(`<Operation Class="PatchOperationAdd"><xpath>Defs/ThingDef[defName="T0"]</xpath><value><a/></value></Operation>`))
	release := make(chan struct{})
	var patched, early atomic.Bool
	testWaiting = func() {
		early.Store(!patched.Load())
		close(release)
	}
	t.Cleanup(func() { testWaiting = nil })
	c := &testClock{t: time.Unix(1000, 0)}
	in := Input{Mods: mods, MM: "1.6", now: c.now,
		read: func(path string, now func() time.Time) fileRead {
			if !strings.Contains(filepath.ToSlash(path), "/p/") {
				<-release // a disabled Mod's file: held until Run waits for it
				c.add(time.Second)
			}
			return timedRead(path, now)
		},
		Progress: func(l string) {
			if strings.HasPrefix(l, "patches: 1/1") {
				patched.Store(true)
			}
		}}
	out, err := Run(in)
	if err != nil {
		t.Fatal(err)
	}
	d := out.Stats.DefTimes
	if early.Load() || !patched.Load() || len(out.NewDefs["q"]) != 1 || len(out.NewDefs["r"]) != 1 || d.Disabled == nil || d.Disabled.Files != 2 {
		t.Errorf("waited before the patches %v, patched %v, %v %+v", early.Load(), patched.Load(), out.NewDefs, d.Disabled)
	}
	if d.Waited != 2*time.Second || d.Total != d.Files+d.Waited || out.Stats.DefsMs != d.Total.Milliseconds() {
		t.Errorf("DefTimes %+v", d)
	}
}

// The files are opened by more readers than there are parsing workers, never more than
// Readers at once over every pipeline of the run (the disabled Mods' job and the Patch
// layer's together), and in the same order for the builder.
func TestReadersShareOneBudget(t *testing.T) {
	const n = 64
	mods := defLibrary(t, 4)
	root := filepath.Dir(mods[0].Dir)
	for i := range n {
		write(t, filepath.Join(mods[0].Dir, "Patches", "P"+strings.Repeat("x", i%7)+string(rune('a'+i%26))+string(rune('a'+i/26))+".xml"),
			patch(`<Operation Class="PatchOperationAdd"><xpath>Defs/ThingDef[defName="T0"]</xpath><value><a/></value></Operation>`))
	}
	for i := range n {
		m := &Mod{Instance: "off" + string(rune('a'+i%26)) + string(rune('a'+i/26)), Pkg: "test.off", Name: "off", Dir: filepath.Join(root, "off", string(rune('a'+i%26))+string(rune('a'+i/26))), SnapHash: []byte{byte(i)}}
		write(t, filepath.Join(m.Dir, "Defs", "D.xml"), defs(`<ThingDef><defName>D</defName></ThingDef>`))
		mods = append(mods, m)
	}
	var cur, peak atomic.Int32
	var mu sync.Mutex
	in := Input{Mods: mods, MM: "1.6", Workers: 2, Readers: 6,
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
	if p := peak.Load(); p <= 2 || p > 6 {
		t.Errorf("%d reads at once with 2 workers and 6 readers", p)
	}
	fs := out.NewDefs["p"]
	for i := 1; i < len(fs); i++ {
		if fs[i-1].File >= fs[i].File {
			t.Fatalf("files out of order: %s before %s", fs[i-1].File, fs[i].File)
		}
	}
	if out.Stats.PatchFiles != n || out.Stats.DefTimes.Disabled == nil || out.Stats.DefTimes.Disabled.Files != n+2 {
		t.Errorf("patch files %d, disabled %+v", out.Stats.PatchFiles, out.Stats.DefTimes.Disabled)
	}
}

// TestRule18FoldersListedTogether: every listing of a check (load folders, DLLs, Def and patch
// files, the disabled Mods' too) works on several Mods at once, never on more than Readers,
// and what the check finds does not depend on how many (18 §2, #34).
func TestRule18FoldersListedTogether(t *testing.T) {
	root := t.TempDir()
	var mods []*Mod
	for i := range 24 {
		n := string(rune('a' + i))
		m := &Mod{Instance: n, Pkg: "test." + n, Name: n, Pos: 24 - i, Dir: filepath.Join(root, n), SnapHash: []byte(n)}
		if i%3 == 0 {
			m.Pos = 0
		}
		write(t, filepath.Join(m.Dir, "Defs", "Sub", "D.xml"), defs(`<ThingDef><defName>Same</defName></ThingDef><ThingDef><defName>D`+n+`</defName></ThingDef>`))
		write(t, filepath.Join(m.Dir, "Patches", "P.xml"), patch(`<Operation Class="PatchOperationAdd"><xpath>Defs/ThingDef[defName="D`+string(rune('a'+(i+1)%24))+`"]</xpath><value><a/></value></Operation>`))
		write(t, filepath.Join(m.Dir, "Assemblies", n+".dll"), "not a DLL")
		mods = append(mods, m)
	}
	run := func(readers int, hook func(string, *Mod)) string {
		out, err := Run(Input{Mods: mods, MM: "1.6", Workers: 2, Readers: readers, listing: hook})
		if err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal([]any{out.Content, out.Findings, out.Patches, out.NewDefs, out.PatchTargets, out.Assemblies, out.Stats.DefTimes.Enabled.Dirs, out.Stats.DefTimes.Disabled.Dirs})
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	one := run(1, nil)

	var mu sync.Mutex
	seen := map[string]int{}
	both := map[string]chan struct{}{}
	many := run(6, func(step string, m *Mod) {
		if step != "folders" && m.Pos == 0 {
			step += ", disabled"
		}
		mu.Lock()
		if both[step] == nil {
			both[step] = make(chan struct{})
		}
		if seen[step]++; seen[step] == 2 {
			close(both[step])
		}
		c := both[step]
		mu.Unlock()
		select { // the first Mod waits for the second
		case <-c:
		case <-time.After(10 * time.Second):
			t.Errorf("%s: one Mod at a time", step)
		}
	})
	want := map[string]int{"folders": 24, "dlls": 16, "Defs": 16, "Patches": 16, "read dlls": 16, "Defs, disabled": 8, "Patches, disabled": 8}
	if !maps.Equal(seen, want) {
		t.Errorf("listed %v, want %v", seen, want)
	}
	if one != many {
		t.Errorf("one reader found\n%s\nsix\n%s", one, many)
	}

	in := Input{Readers: 3, opens: make(chan struct{}, 3)}
	var cur, peak atomic.Int32
	var wg sync.WaitGroup
	for range 2 { // two pipelines share the budget
		wg.Add(1)
		go func() {
			defer wg.Done()
			in.eachMod("", mods, func(int, *Mod) {
				c := cur.Add(1)
				mu.Lock()
				peak.Store(max(peak.Load(), c))
				mu.Unlock()
				time.Sleep(time.Millisecond)
				cur.Add(-1)
			})
		}()
	}
	wg.Wait()
	if p := peak.Load(); p > 3 {
		t.Errorf("%d Mods listed at once with 3 readers", p)
	}
}

// The builder's clock starts before any reader runs: a read that moves the clock is in the
// builder's wait, never before it (TestDefTimesSteps failed about once in 200 runs). A
// guard only: the old order failed here only when the scheduler ran a reader first.
func TestBuilderClockStartsFirst(t *testing.T) {
	for range 50 {
		c := &testClock{t: time.Unix(1000, 0)}
		in := Input{Mods: defLibrary(t, 1)[:1], MM: "1.6", Workers: 4, now: c.now,
			read: func(path string, now func() time.Time) fileRead {
				c.add(time.Second)
				return timedRead(path, now)
			}}
		d := mustRun(t, in).DefTimes
		if d.Enabled.Wait+d.Enabled.Build != d.Files || d.Files != time.Second {
			t.Fatalf("files %v, wait %v + build %v", d.Files, d.Enabled.Wait, d.Enabled.Build)
		}
	}
}

// CachedMany, when the input has it, answers every disabled Mod's lookup in one call, and
// the output is the one the per-Mod Cached gives (#34).
func TestInactiveCachedMany(t *testing.T) {
	f := newFixture(t)
	first, err := Run(f.in)
	if err != nil {
		t.Fatal(err)
	}
	store := map[string][]DefFact{}
	keys := map[string]string{}
	for inst, fs := range first.NewDefs {
		store[inst], keys[inst] = fs, first.Content[inst].FactKey()
	}
	one := f.in
	one.Cached = func(inst, key string) ([]DefFact, bool) {
		fs, ok := store[inst]
		return fs, ok && keys[inst] == key
	}
	want, err := Run(one)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	many := one
	many.CachedMany = func(want map[string]string) map[string][]DefFact {
		calls++
		out := map[string][]DefFact{}
		for inst, key := range want {
			if fs, ok := one.Cached(inst, key); ok {
				out[inst] = fs
			}
		}
		return out
	}
	got, err := Run(many)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || got.Stats.CachedMods == 0 || got.Stats.CachedMods != want.Stats.CachedMods || got.Stats.DefTimes.Lookups != want.Stats.DefTimes.Lookups {
		t.Fatalf("CachedMany: %d calls, cached %d (per Mod %d), lookups %d (%d)", calls, got.Stats.CachedMods, want.Stats.CachedMods, got.Stats.DefTimes.Lookups, want.Stats.DefTimes.Lookups)
	}
	if outputJSON(t, got) != outputJSON(t, want) {
		t.Errorf("output differs from the per-Mod lookups")
	}
}

// While a failed patch's reason waits for the disabled Mods' files, the check reads its DLLs,
// once, and the result is the same (05 §5.2, #34: 27 of 136 slow checks waited over 5 s
// there with nothing else to do).
func TestDLLsReadWhileWaitingForDisabledMods(t *testing.T) {
	mods := defLibrary(t, 3)
	dll, err := os.ReadFile(filepath.Join("..", "..", "testdata", "dotnet", "bin", "ModA.dll"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(mods[0].Dir, "Assemblies", "ModA.dll"), string(dll))
	write(t, filepath.Join(mods[0].Dir, "Patches", "P.xml"), patch(`<Operation Class="PatchOperationAdd"><xpath>Defs/ThingDef[defName="Nowhere"]</xpath><value><a/></value></Operation>`))
	run := func(in Input) string {
		in.Mods, in.MM = mods, "1.6"
		out, err := Run(in)
		if err != nil {
			t.Fatal(err)
		}
		if len(out.Assemblies) != 1 {
			t.Fatalf("%d assemblies", len(out.Assemblies))
		}
		return outputJSON(t, out)
	}
	want := run(Input{})
	var reads, starts atomic.Int32
	dllRead := make(chan struct{})
	old := readDLL
	readDLL = func(p string, skip bool) (*harmony.Assembly, error) {
		if reads.Add(1) == 1 {
			close(dllRead)
		}
		return old(p, skip)
	}
	t.Cleanup(func() { readDLL = old })
	got := run(Input{BeforeDLLs: func() { starts.Add(1) },
		read: func(path string, now func() time.Time) fileRead {
			if !strings.Contains(filepath.ToSlash(path), "/p/") { // a disabled Mod's file: held until a DLL is read
				select {
				case <-dllRead:
				case <-time.After(20 * time.Second):
					t.Error("no DLL read while the check waited for a disabled Mod")
				}
			}
			return timedRead(path, now)
		}})
	if got != want {
		t.Errorf("another result:\n%s\nwant\n%s", got, want)
	}
	if reads.Load() != 1 || starts.Load() != 1 {
		t.Errorf("%d DLL reads, BeforeDLLs %d times; want 1 and 1", reads.Load(), starts.Load())
	}
}
