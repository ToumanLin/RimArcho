package analyze

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/metrics"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestDefPhaseScale is opt-in (RIMARCHO_DEFS_BENCH=<folder>, kept between runs): the Def
// phase of the two #34 reports' shapes on synthetic files, four workers.
//
//   - enabled: 363 enabled Mods with 9,356 Def files, nothing disabled (17:34 report)
//   - disabled: 36 enabled Mods with 2,001 files, 642 disabled Mods not in the cache with
//     13,844 files, 4,697 disabled Mods from the cache (10:23 report)
//
// RIMARCHO_DEFS_OPEN_DELAY (a duration, such as 4ms) waits that long in each file's
// opening, as an antivirus that scans files as they open; RIMARCHO_DEFS_READERS sets
// Input.Readers; RIMARCHO_DEFS_ROUNDS the rounds (3); RIMARCHO_DEFS_PACKS=1 keeps the enabled
// Mods' packs (Input.Files), so the rounds after the first read from them.
func TestDefPhaseScale(t *testing.T) {
	root := os.Getenv("RIMARCHO_DEFS_BENCH")
	if root == "" {
		t.Skip("set RIMARCHO_DEFS_BENCH to a folder for the synthetic Def phase measurement")
	}
	delay, _ := time.ParseDuration(os.Getenv("RIMARCHO_DEFS_OPEN_DELAY"))
	readers, _ := strconv.Atoi(os.Getenv("RIMARCHO_DEFS_READERS"))
	var packs *memPacks
	if os.Getenv("RIMARCHO_DEFS_PACKS") != "" {
		packs = &memPacks{m: map[string][]byte{}}
	}
	rounds, _ := strconv.Atoi(os.Getenv("RIMARCHO_DEFS_ROUNDS"))
	if rounds <= 0 {
		rounds = 3
	}
	shapes := []struct {
		name                    string
		enabled, enabledFiles   int
		disabled, disabledFiles int
		cached                  int
	}{
		{"enabled", 363, 9356, 0, 0, 0},
		{"disabled", 36, 2001, 642, 13844, 4697},
	}
	if only := os.Getenv("RIMARCHO_DEFS_SHAPE"); only != "" {
		shapes = slicesFilter(shapes, func(s string) bool { return s == only }, func(x struct {
			name                    string
			enabled, enabledFiles   int
			disabled, disabledFiles int
			cached                  int
		}) string {
			return x.name
		})
	}
	for _, sh := range shapes {
		dir := filepath.Join(root, sh.name)
		var mods []*Mod
		mk := func(prefix string, n, files, pos0 int) {
			for i := range n {
				id := fmt.Sprintf("%s%04d", prefix, i)
				m := &Mod{Instance: id, Pkg: "bench." + id, Name: id, Dir: filepath.Join(dir, id), SnapHash: []byte(id)}
				if pos0 > 0 {
					m.Pos = pos0 + i
				}
				mods = append(mods, m)
				k := files / n
				if i < files%n {
					k++
				}
				for f := range k {
					p := filepath.Join(m.Dir, "Defs", fmt.Sprintf("D%03d.xml", f))
					if _, err := os.Stat(p); err == nil {
						continue
					}
					var b strings.Builder
					for d := range 6 { // about 7–8 KB a file, as in the reports
						fmt.Fprintf(&b, "<ThingDef ParentName=\"BaseThing\"><defName>%s_%d_%d</defName><label>%s</label><description>%s</description><statBases><MarketValue>%d</MarketValue><Mass>1</Mass></statBases><comps><li Class=\"CompProperties_Forbiddable\"/></comps></ThingDef>\n",
							id, f, d, id, strings.Repeat("A synthetic description. ", 40), d)
					}
					if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(p, []byte(defs(b.String())), 0o644); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
		mk("e", sh.enabled, sh.enabledFiles, 1)
		if sh.disabled > 0 {
			mk("d", sh.disabled, sh.disabledFiles, 0)
		}
		cachedFacts := []DefFact{{Type: "ThingDef", DefName: "Cached", File: "Defs/C.xml", Line: 3}}
		for i := range sh.cached {
			id := fmt.Sprintf("c%04d", i)
			mods = append(mods, &Mod{Instance: id, Pkg: "bench." + id, Name: id, Dir: filepath.Join(dir, id), SnapHash: []byte(id)})
		}
		var mu sync.Mutex
		var opens int
		read := func(path string, now func() time.Time) fileRead {
			if delay > 0 {
				mu.Lock()
				opens++
				mu.Unlock()
				f := timedRead(path, now)
				// in the opening, as an antivirus: f.open counts it
				time.Sleep(delay)
				f.open += delay
				return f
			}
			return timedRead(path, now)
		}
		var walls, defsMs []time.Duration
		var last DefTimes
		var later string
		var peaks []uint64
		for range rounds {
			in := Input{Mods: mods, MM: "1.6", Workers: 4, read: read,
				Cached: func(inst, _ string) ([]DefFact, bool) {
					if strings.HasPrefix(inst, "c") {
						fs := make([]DefFact, 40) // its own, as the store returns
						for k := range fs {
							fs[k] = cachedFacts[0]
							fs[k].DefName = fmt.Sprintf("%s_%d", inst, k)
						}
						return fs, true
					}
					return nil, false
				}}
			setBenchReaders(&in, readers)
			if packs != nil {
				in.Files = packs
			}
			runtime.GC()
			stop, peak := samplePeak()
			t0 := time.Now()
			out, err := Run(in)
			if err != nil {
				t.Fatal(err)
			}
			walls = append(walls, time.Since(t0))
			peaks = append(peaks, stop()/(1<<20))
			_ = peak
			later = benchFinish(out, walls[len(walls)-1])
			defsMs = append(defsMs, time.Duration(out.Stats.DefsMs)*time.Millisecond)
			last = out.Stats.DefTimes
		}
		sort.Slice(walls, func(i, j int) bool { return walls[i] < walls[j] })
		sort.Slice(defsMs, func(i, j int) bool { return defsMs[i] < defsMs[j] })
		dis := FileTimes{}
		if last.Disabled != nil {
			dis = *last.Disabled
		}
		t.Logf("DEFS shape=%s delay=%v readers=%d run median %v (%v–%v) defs median %v (%v–%v) | enabled files %d wait %v open %v parse %v | disabled files %d wait %v open %v | steps files %v disabled_files %v | peak heap MiB %v%s",
			sh.name, delay, readers, walls[len(walls)/2].Round(time.Millisecond), walls[0].Round(time.Millisecond), walls[len(walls)-1].Round(time.Millisecond),
			defsMs[len(defsMs)/2], defsMs[0], defsMs[len(defsMs)-1],
			last.Enabled.Files, last.Enabled.Wait.Round(time.Millisecond), last.Enabled.Open.Round(time.Millisecond), last.Enabled.Parse.Round(time.Millisecond),
			dis.Files, dis.Wait.Round(time.Millisecond), dis.Open.Round(time.Millisecond),
			last.Files.Round(time.Millisecond), last.DisabledFiles.Round(time.Millisecond), peaks, later)
	}
}

func slicesFilter[T any](xs []T, keep func(string) bool, name func(T) string) []T {
	var out []T
	for _, x := range xs {
		if keep(name(x)) {
			out = append(out, x)
		}
	}
	return out
}

// samplePeak samples the live heap objects every millisecond until stop, which returns
// the largest.
func samplePeak() (stop func() uint64, peak *uint64) {
	var max uint64
	done := make(chan struct{})
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		sm := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
		tk := time.NewTicker(time.Millisecond)
		defer tk.Stop()
		for {
			metrics.Read(sm)
			if v := sm[0].Value.Uint64(); v > max {
				max = v
			}
			select {
			case <-done:
				return
			case <-tk.C:
			}
		}
	}()
	return func() uint64 { close(done); <-ended; return max }, &max
}
