package analyze_test

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"runtime/pprof"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/analyze"
	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/harmony"
	"github.com/ToumanLin/RimArcho/internal/machine"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
	"github.com/ToumanLin/RimArcho/internal/xdoc"
)

// TestRealListCheck times the Mod check of a real list in place, phase by phase: a first
// check (empty store and Harmony fact cache), then two repeats (18 §2, "Mod check of a
// 720-Mod list"). Opt-in and read-only: it reads the Mods where they are and writes only to
// the test's temporary folder (set TMP under D:\RimArcho-test on the host; real lists
// belong in the VM unless the player agrees, 17 §4).
//
//	RIMARCHO_REALCHECK_LIST      file of "position|kind|folder[|link target]" lines, kind
//	                             "official" for Core and DLCs (load order = position)
//	RIMARCHO_REALCHECK_INACTIVE  a folder whose other subfolders are disabled Mods (optional)
//	RIMARCHO_REALCHECK_MM        game version, default 1.7
//	RIMARCHO_REALCHECK_BACKGROUND=1  as an automatic check (app.SetAnalyzeBackground); a number
//	                             above 1 is the thread count instead of app.BackgroundWorkers
//	RIMARCHO_REALCHECK_OUT       folder for CPU profiles and the results as JSON (optional)
//	RIMARCHO_REALCHECK_VERIFY    a file: one run that evaluates every XPath with both the
//	                             document's own evaluator and the engine (05 §5.2) and writes
//	                             the disagreements and the expressions outside the subset
//	RIMARCHO_REALCHECK_ALLXPATHS a folder (Workshop content): with VERIFY, also every <xpath>
//	                             written in its Patches folders, on the final document
//	RIMARCHO_REALCHECK_ENGINE=1  every XPath through the engine (the comparison run)
//	RIMARCHO_REALCHECK_NOPACKS=1 without the Mods' packs and the DLLs' sums (as up to 1.2.1)
//	RIMARCHO_REALCHECK_BEFORE    a command run before each check, such as one that empties the
//	                             system's file cache, so that every check is a cold one
//	RIMARCHO_REALCHECK_READERS   files opened, or Mods listed, at once (Input.Readers)
//	RIMARCHO_REALCHECK_LIMIT_MB  the memory limit instead of app.AnalyzeMemoryLimit's
//
// Like the `archo analyze` child it sets app.AnalyzeMemoryLimit. The store has an instance
// row per Mod, so stored facts are kept between the runs as in a real data folder.
func TestRealListCheck(t *testing.T) {
	list := os.Getenv("RIMARCHO_REALCHECK_LIST")
	if list == "" {
		t.Skip("set RIMARCHO_REALCHECK_LIST to time the check of a real list (read-only)")
	}
	mm := os.Getenv("RIMARCHO_REALCHECK_MM")
	if mm == "" {
		mm = "1.7"
	}
	mods := realMods(t, list, os.Getenv("RIMARCHO_REALCHECK_INACTIVE"))
	defer debug.SetMemoryLimit(debug.SetMemoryLimit(app.AnalyzeMemoryLimit(machine.TotalRAM())))
	workers := 0
	if os.Getenv("RIMARCHO_REALCHECK_BACKGROUND") != "" {
		workers = app.BackgroundWorkers(runtime.NumCPU(), false)
		if n, _ := strconv.Atoi(os.Getenv("RIMARCHO_REALCHECK_BACKGROUND")); n > 1 {
			workers = n
		}
		defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(workers))
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "archo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	st.MM = mm
	for _, m := range mods {
		if _, err := st.DB.Exec(`INSERT INTO instance(id,game_id,lineage_id,source_id,rel_path,status,first_seen,last_seen) VALUES(?,'g',?,'s',?,'live',0,0)`, m.Instance, m.Lineage, m.Dir); err != nil {
			t.Fatal(err)
		}
	}
	cache := &dirCache{dir: filepath.Join(t.TempDir(), "harmony")}
	out := os.Getenv("RIMARCHO_REALCHECK_OUT")
	runs := []string{"first", "repeat", "repeat2"}
	if f := os.Getenv("RIMARCHO_REALCHECK_VERIFY"); f != "" {
		runs = runs[:1]
		defer verifyXPaths(t, f)()
		if root := os.Getenv("RIMARCHO_REALCHECK_ALLXPATHS"); root != "" {
			var all analyze.AllXPaths
			analyze.SetVerifyAll(root, &all)
			defer func() {
				analyze.SetVerifyAll("", nil)
				b, _ := json.MarshalIndent(all, "", " ")
				os.WriteFile(f+".all.json", b, 0o644)
				t.Logf("every <xpath> under %s: %d files, %d distinct, %d the engine does not compile; own evaluator %d, index and engine %d, engine alone %d; not compared (engine too slow) %d; disagreements %d",
					root, all.Files, all.Distinct, all.CompileErrors, all.Own, all.Keyed, all.EngineOnly, all.TooSlow, len(all.Disagree))
				if len(all.Disagree) > 0 {
					t.Errorf("the evaluators disagree on %d expressions: see %s.all.json", len(all.Disagree), f)
				}
			}()
		}
	}
	analyze.SetEngineOnly(os.Getenv("RIMARCHO_REALCHECK_ENGINE") != "")
	defer analyze.SetEngineOnly(false)
	if mb, _ := strconv.Atoi(os.Getenv("RIMARCHO_REALCHECK_LIMIT_MB")); mb > 0 {
		debug.SetMemoryLimit(int64(mb) << 20)
	}
	for _, name := range runs {
		if c := os.Getenv("RIMARCHO_REALCHECK_BEFORE"); c != "" {
			if b, err := hide.Cmd(exec.Command("cmd", "/c", c)).CombinedOutput(); err != nil {
				t.Fatalf("%s: %v\n%s", c, err, b)
			}
		}
		var phases []string
		t0 := time.Now()
		last := t0
		in := analyze.Input{Mods: mods, MM: mm, Workers: workers, Cached: st.CachedDefs,
			Progress: func(l string) {
				if strings.Contains(l, "/") && strings.Contains(l, "operations") || strings.HasPrefix(l, "defs: ") && strings.Contains(l, "/") {
					return // the per-500-files and per-1000-operations lines
				}
				now := time.Now()
				phases = append(phases, fmt.Sprintf("%6d ms (+%5d) %s", now.Sub(t0).Milliseconds(), now.Sub(last).Milliseconds(), l))
				last = now
			}}
		if in.Assemblies = cache; os.Getenv("RIMARCHO_REALCHECK_NOPACKS") == "" {
			in.Assemblies, in.Files = packedCache{cache}, cache
		}
		in.Readers, _ = strconv.Atoi(os.Getenv("RIMARCHO_REALCHECK_READERS"))
		stop := profile(t, out, name)
		c0 := cpuTime()
		o, err := analyze.Run(in)
		if err != nil {
			t.Fatal(err)
		}
		runWall, runCPU := time.Since(t0), cpuTime()-c0
		s0, sc := time.Now(), cpuTime()
		if _, err := st.SaveAnalysisContext(context.Background(), "g", "set", "run", mm, nil, o, t0, time.Now()); err != nil {
			t.Fatal(err)
		}
		st.TruncateWAL()
		saveWall, saveCPU := time.Since(s0), cpuTime()-sc
		stop()
		hits, misses := cache.counts()
		t.Logf("%s: check %v (CPU %v), save %v (CPU %v); Defs %d ms, Patch %d ms, Harmony %d ms (DLL facts: %d cached, %d read); inactive Mods cached %d; peak heap %d MB",
			name, runWall.Round(time.Millisecond), runCPU.Round(time.Millisecond), saveWall.Round(time.Millisecond), saveCPU.Round(time.Millisecond),
			o.Stats.DefsMs, o.Stats.PatchMs, o.Stats.HarmonyMs, hits, misses, o.Stats.CachedMods, o.Stats.PeakHeapMB)
		for _, p := range phases {
			t.Log("  " + p)
		}
		dt := o.Stats.DefTimes
		t.Logf("  listing: folders %v, DLLs %v, Def files %v", dt.Folders.Round(time.Millisecond), dt.DLLs.Round(time.Millisecond), dt.List.Round(time.Millisecond))
		e := dt.Enabled
		t.Logf("  enabled Def files: %d, %d from packs; opening %v, reading %v summed", e.Files, e.Packed, e.Open.Round(time.Millisecond), e.Read.Round(time.Millisecond))
		t.Logf("  patches: read %d ms, simulation %d ms; %d XPath evaluations, %d by the engine, index built %d times; %d nodes",
			o.Stats.PatchParseMs, o.Stats.PatchSimMs, o.Stats.Evaluations, o.Stats.EngineEvals, o.Stats.IndexRebuilds, o.Stats.Nodes)
		for _, op := range o.Stats.SlowestOps {
			t.Logf("  slow: %7.1f ms (inner %.1f, %d ops) %s %s | slowest inside %.1f ms %s", float64(op.Dur.Microseconds())/1000,
				float64(op.Inner.Microseconds())/1000, op.Ops, op.Class, clipped(op.XPath), float64(op.SlowDur.Microseconds())/1000, clipped(op.SlowXPath))
		}
		if out != "" {
			b, _ := json.Marshal(struct {
				Findings []*analyze.Finding
				Patches  []*analyze.PatchFact
			}{o.Findings, o.Patches})
			os.WriteFile(filepath.Join(out, name+".json"), b, 0o644)
		}
	}
}

// verifyXPaths compares the two XPath evaluators on every evaluation of the runs that
// follow; the returned function writes what it found to file and fails on a disagreement.
func verifyXPaths(t *testing.T, file string) func() {
	type diff struct {
		XPath     string
		One       bool
		Got, Want int
		GotErr    string `json:",omitempty"`
		WantErr   string `json:",omitempty"`
		N         int
	}
	var res struct {
		Evaluations, Fast int
		Disagree          []*diff
		NotFast           map[string]int
	}
	res.NotFast = map[string]int{}
	seen := map[string]*diff{}
	analyze.SetVerify(func(expr string, one bool, got, want []xdoc.Ref, gotErr, wantErr error) {
		res.Evaluations++
		if analyze.IsNotFast(gotErr) {
			res.NotFast[expr]++
			return
		}
		res.Fast++
		if gotErr == nil && wantErr == nil && fmt.Sprint(got) == fmt.Sprint(want) {
			return
		}
		d := seen[expr]
		if d == nil {
			d = &diff{XPath: expr, One: one, Got: len(got), Want: len(want)}
			if gotErr != nil {
				d.GotErr = gotErr.Error()
			}
			if wantErr != nil {
				d.WantErr = wantErr.Error()
			}
			seen[expr] = d
			res.Disagree = append(res.Disagree, d)
		}
		d.N++
	})
	return func() {
		analyze.SetVerify(nil)
		b, _ := json.MarshalIndent(res, "", " ")
		os.WriteFile(file, b, 0o644)
		t.Logf("XPath evaluations %d: own evaluator %d, outside the subset %d (%d distinct), disagreements %d",
			res.Evaluations, res.Fast, res.Evaluations-res.Fast, len(res.NotFast), len(res.Disagree))
		if len(res.Disagree) > 0 {
			t.Errorf("the evaluators disagree on %d expressions: see %s", len(res.Disagree), file)
		}
	}
}

func clipped(s string) string {
	if s = strings.Join(strings.Fields(s), " "); len(s) > 160 {
		s = s[:160] + "…"
	}
	return s
}

// realMods reads the list file and the disabled Mods' folders.
func realMods(t *testing.T, list, inactive string) []*analyze.Mod {
	f, err := os.Open(list)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var mods []*analyze.Mod
	seen := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		p := strings.Split(sc.Text(), "|")
		if len(p) < 3 {
			continue
		}
		pos, err := strconv.Atoi(p[0])
		if err != nil {
			t.Fatalf("%s: %q", list, sc.Text())
		}
		dir := p[2]
		if len(p) > 3 && p[3] != "" {
			dir = p[3] // a link's target
		}
		dir = filepath.Clean(dir)
		seen[strings.ToLower(dir)] = true
		mods = append(mods, realMod(dir, p[1] == "official", pos+1))
	}
	if inactive != "" {
		es, err := os.ReadDir(inactive)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range es {
			if d := filepath.Join(inactive, e.Name()); e.IsDir() && !seen[strings.ToLower(d)] {
				mods = append(mods, realMod(d, false, 0))
			}
		}
	}
	return mods
}

func realMod(dir string, official bool, pos int) *analyze.Mod {
	d := scan.ReadDecl(dir, official)
	h := sha256.Sum256([]byte(dir))
	name := d.Name
	if official {
		name = filepath.Base(dir)
	}
	return &analyze.Mod{Instance: fmt.Sprintf("%x", h[:8]), Lineage: d.PackageID, SnapID: 1, SnapHash: h[:], Dir: dir,
		Pkg: strings.TrimSuffix(strings.ToLower(d.PackageID), "_steam"), Name: name, Decl: d, Pos: pos}
}

// dirCache is the app's Harmony fact cache without pruning (app/asmcache.go), counting.
type dirCache struct {
	dir          string
	mu           sync.Mutex
	hits, misses int
	sums         sync.Map
}

func (c *dirCache) Get(key string) (*harmony.Assembly, bool) {
	var a harmony.Assembly
	b, err := os.ReadFile(filepath.Join(c.dir, key+".json"))
	ok := err == nil && json.Unmarshal(b, &a) == nil
	c.mu.Lock()
	if ok {
		c.hits++
	} else {
		c.misses++
	}
	c.mu.Unlock()
	return &a, ok
}

func (c *dirCache) Put(key string, a *harmony.Assembly) {
	b, _ := json.Marshal(a)
	os.MkdirAll(c.dir, 0o755)
	os.WriteFile(filepath.Join(c.dir, key+".json"), b, 0o644)
}

// The Mods' packs and the DLLs' sums, as the app keeps them (app/filepacks.go, dllpack.go).
func (c *dirCache) LoadPack(inst string) []byte {
	b, _ := os.ReadFile(filepath.Join(c.dir, inst+".pack"))
	return b
}

func (c *dirCache) SavePack(inst string, b []byte) {
	os.MkdirAll(c.dir, 0o755)
	os.WriteFile(filepath.Join(c.dir, inst+".pack"), b, 0o644)
}

type packedCache struct{ *dirCache }

func sumName(f analyze.DLLFile) string {
	return fmt.Sprintf("%s|%s|%x|%d|%d", f.Instance, f.Rel, f.Snap, f.Size, f.MTime)
}

func (c packedCache) Sum(f analyze.DLLFile) (string, bool) {
	v, ok := c.sums.Load(sumName(f))
	s, _ := v.(string)
	return s, ok
}

func (c packedCache) PutSum(f analyze.DLLFile, sum string) { c.sums.Store(sumName(f), sum) }

func (c *dirCache) counts() (int, int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	h, m := c.hits, c.misses
	c.hits, c.misses = 0, 0
	return h, m
}

func profile(t *testing.T, out, name string) func() {
	if out == "" {
		return func() {}
	}
	f, err := os.Create(filepath.Join(out, name+".cpu.prof"))
	if err != nil {
		t.Fatal(err)
	}
	pprof.StartCPUProfile(f)
	return func() { pprof.StopCPUProfile(); f.Close() }
}

// cpuTime is the process's user and kernel time.
func cpuTime() time.Duration {
	h, _ := syscall.GetCurrentProcess()
	var c, e, k, u syscall.Filetime
	syscall.GetProcessTimes(h, &c, &e, &k, &u)
	return time.Duration(k.Nanoseconds() + u.Nanoseconds())
}
