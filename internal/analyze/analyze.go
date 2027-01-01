// Package analyze builds the Def and Patch layers (05 §2, §5.1, §5.2): Def facts from each
// mod's effective Defs, and a load-order simulation of every PatchOperation against the
// merged Defs document. It runs in the `archo analyze` child process; it knows nothing of
// the store — the caller supplies the mods and persists the Output.
package analyze

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/content"
	"github.com/ToumanLin/RimArcho/internal/harmony"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/xdoc"
)

// Version of the analyzers; facts written by another version are rebuilt (05 §2).
const Version = 12 // 12: unresolved content classification fields (12 §2).

// PatchVersion versions the patch facts alone: it is in the run key (app.AnalysisKey), so
// lists are simulated again, but not in the Def and assembly fact keys, which stay. 1:
// succeeded operations reached only through a guard are marked (ReasonGuarded, Stats.Guards).
// 2: touches under <success>Always</success> count as guarded (they cannot fail). 3: a
// target only in a conditional load folder that does not load is folder-inactive. 4: broken
// references (def.refs-missing).
const PatchVersion = 4

// Mod is one installed instance.
type Mod struct {
	Instance string
	Lineage  string
	SnapID   int64
	SnapHash []byte
	Dir      string
	Pkg      string // lower case packageId without _steam
	Name     string // display name (FindMod matches it; DLCs use their folder name)
	Decl     scan.Decl
	Pos      int // 1-based load position; 0 = inactive
}

// DefFact is one top-level Def (05 §2).
type DefFact struct {
	Instance string `json:"-"`
	Type     string `json:"t"`
	DefName  string `json:"d,omitempty"`
	Name     string `json:"n,omitempty"`
	Parent   string `json:"p,omitempty"`
	Abstract bool   `json:"a,omitempty"`
	File     string `json:"f"` // relative to the mod root
	Line     int    `json:"l"`
	// MayRequire / MayRequireAnyOf on the def: the game skips it unless they are active.
	MayRequire    string      `json:"mr,omitempty"`
	MayRequireAny string      `json:"mra,omitempty"`
	Content       *DefContent `json:"content,omitempty"`
}

// Loaded reports whether the game loads the def with the given packages active.
func (f *DefFact) Loaded(active func(string) bool) bool {
	return mayRequireOK(f.MayRequire, f.MayRequireAny, active)
}

func mayRequireOK(all, any string, active func(string) bool) bool {
	for _, p := range splitPkgs(all) {
		if !active(p) {
			return false
		}
	}
	if anyOf := splitPkgs(any); len(anyOf) > 0 {
		for _, p := range anyOf {
			if active(p) {
				return true
			}
		}
		return false
	}
	return true
}

// Input to Run.
type Input struct {
	Mods []*Mod // any order; Pos gives the load order
	MM   string // game major.minor
	// Cached returns stored Def facts of an instance for an effective-content key, if any.
	Cached func(instance, key string) ([]DefFact, bool)
	// CachedMany, if set, is Cached for every disabled Mod at once (instance → key; the
	// found ones): the store answers many lookups faster in a few transactions (#34)
	CachedMany func(keys map[string]string) map[string][]DefFact
	// Progress receives one line per phase step (may be nil).
	Progress func(string)
	Workers  int
	// Readers: Def and Patch files opened and read, or Mods listed, at once, by every
	// pipeline together, beside the Workers that parse them: opening waits on the system, not the CPU (0:
	// DefaultReaders).
	Readers int
	// HarmonySkip lists library DLLs (globs) whose Harmony facts are skipped; nil = default.
	HarmonySkip []string
	// Assemblies keeps Harmony facts by DLL content between checks; nil reads every DLL.
	Assemblies AssemblyCache
	// Files keeps the enabled Mods' Def and patch files between checks, one pack per Mod;
	// nil opens every file.
	Files FileCache
	// Managed is the game's Managed folder: the enabled Mods' DLLs are bound against it
	// (05 §5.3 "Missing game API"); "" skips that check (another game version is analysed)
	Managed string
	// APIs keeps that check's result by DLL content and game build; nil checks every DLL
	APIs APICache
	// CPU is this process's CPU time so far, for DefTimes.CPU (nil: not measured).
	CPU func() (time.Duration, bool)
	// AfterSimulation is called with the merged document still live (diagnostics).
	AfterSimulation func()
	// BrokenRefs hears every broken reference, those the findings group, and the Defs
	// (Type/defName) a missing class keeps from loading (diagnostics)
	BrokenRefs func(all, kept []*BrokenRef, lost map[string]bool)
	// BeforeDLLs, when set, is called once before the Harmony layer reads the enabled Mods'
	// DLLs: from there to the end of Run come the DLLs, the game API check and the disabled
	// Mods' facts (tests: an app test holds this phase).
	BeforeDLLs func()

	now  func() time.Time                                 // nil: time.Now (tests replace it)
	read func(path string, now func() time.Time) fileRead // nil: timedRead (tests replace it)
	// opens holds one token per file being opened and read, or Mod being listed: the Readers budget, shared by
	// the disabled Mods' job and the pipeline beside it (Run makes it)
	opens chan struct{}
	// listing, if set, is called as eachMod begins with a Mod (tests)
	listing func(step string, m *Mod)
	packs   *filePacks // the enabled Mods' packs (Files); nil without a cache
}

// FactKey is the key of the instance's Def fact set (DefKey, else Key).
func (c *ContentState) FactKey() string {
	if c.DefKey != "" {
		return c.DefKey
	}
	return c.Key
}

// ContentState is the effective content of one instance.
type ContentState struct {
	Key string
	// DefKey names the Def fact set: Key without the folders only a condition loads that
	// hold no facts (content.Resolved.DefKey; "" is Key). Key stays the version view's key,
	// which decides whether a disabled Mod keeps its DLL view (05 §1 "Cache key").
	DefKey      string
	AssemblyKey string // snapshot, effective DLL files, analyzer and skip policy
	Folders     []string
	DefFiles    int
	PatchFiles  int
	ParseErrors []string
}

// Output of Run.
type Output struct {
	Content map[string]*ContentState // by instance
	NewDefs map[string][]DefFact     // instances whose facts were (re)built
	// PatchTargets are the Defs each instance in NewDefs addresses in its Patches XML,
	// saved with its Def facts.
	PatchTargets map[string][]PatchTarget
	Patches      []*PatchFact
	Assemblies   []*AssemblyFacts
	Findings     []*Finding
	Stats        Stats
}

// Stats summarise a run.
type Stats struct {
	ActiveMods, InstalledMods int
	DefFiles, PatchFiles      int
	Defs, TopOps, UnknownOps  int
	// SlowOps: operations not simulated because an XPath evaluation went past the step
	// budget (patch.too-slow, 05 §5.2); SlowestOp and SlowestMs: the operation that took
	// longest ("file:line", for the feedback report's Mod check line)
	SlowOps                  int    `json:",omitempty"`
	SlowestOp                string `json:",omitempty"`
	SlowestMs                int64  `json:",omitempty"`
	Failed                   int
	ParseErrors              int
	Nodes, TextMB            int
	IndexHits, IndexRebuilds int
	Evaluations              int
	// EngineEvals: evaluations outside the document's own XPath subset, done by the
	// engine (05 §5.2)
	EngineEvals int `json:",omitempty"`
	// ReusedEvals: evaluations answered by the previous result of the same expression,
	// the document unchanged since; EvalSteps: the nodes visited and navigator moves of
	// all the others (what the step budget counts, 05 §5.2)
	ReusedEvals                int   `json:",omitempty"`
	EvalSteps                  int64 `json:",omitempty"`
	DefsMs, PatchMs, TotalMs   int64
	CachedMods                 int
	PeakHeapMB, LiveHeapMB     int
	Assemblies, AssemblyErrors int
	HarmonyPatches, Types      int
	HarmonyMs                  int64
	// APIMs: the missing game API check (05 §5.3); APIDLLs DLLs checked, APICached of them
	// from the cache, APIFlagged with a reference that binds nowhere
	APIMs                          int64 `json:",omitempty"`
	APIDLLs, APICached, APIFlagged int   `json:",omitempty"`
	// Guards: the run marks guarded operations (PatchVersion ≥ 1); the app's quick patch
	// check between runs trusts only such runs (05 §4.4 "Between checks")
	Guards bool `json:",omitempty"`

	// For the slow-check report (16 §2.14 "Slow checks"), not stored: the patch layer's
	// reading and simulation (the rest of PatchMs builds facts and findings), its slowest
	// operations and the Harmony layer's slowest DLLs (slowest first), how many DLLs came
	// from the assembly cache, how many methods the static patches target, and where
	// DefsMs went.
	PatchParseMs, PatchSimMs int64     `json:"-"`
	SlowestOps               []OpTime  `json:"-"`
	SlowestDLLs              []DLLTime `json:"-"`
	DLLsCached               int       `json:"-"`
	HarmonyTargets           int       `json:"-"`
	DefTimes                 DefTimes  `json:"-"`
}

// DefaultReaders is how many files a check opens at once with workers parsing them: more
// readers than parsers, as an antivirus makes opening slow while the CPU waits (18 §2),
// and no more than 16, past which opening got slower (fsscan, 18 §2).
func DefaultReaders(workers int) int { return min(16, max(8, 2*workers)) }

// SlowestOpsKept and SlowestDLLsKept: how many of each Stats keeps.
const (
	SlowestOpsKept  = 10
	SlowestDLLsKept = 5
)

// OpTime is one top-level patch operation and how long the simulation spent on it.
type OpTime struct {
	Instance, Pkg string
	File          string // the patch file, relative to the Mod's folder
	Class         string // PatchOperationAdd, or a Mod's own class
	XPath         string // the operation's (a sequence's first); the one past the step budget when TooSlow
	TooSlow       bool   // patch.too-slow (05 §5.2)
	Dur           time.Duration
	// Inner: the part of Dur spent in the operations nested in this one (a Sequence's,
	// a Conditional's or a FindMod's); Ops: how many operations ran, this one included
	Inner time.Duration
	Ops   int
	// SlowXPath: the XPath whose single evaluation took longest (SlowDur), when it is
	// not XPath
	SlowXPath string
	SlowDur   time.Duration
}

// DLLTime is one DLL the Harmony layer read and how long it took.
type DLLTime struct {
	Instance, Pkg string
	File          string // relative to the Mod's folder
	Cached        bool   // its facts came from the assembly cache
	Dur           time.Duration
}

// ProgressEvery is the longest the Patch simulation goes without a progress line while it
// is still moving (05 §3).
var ProgressEvery = 2 * time.Second

func (in *Input) progress(f string, a ...any) {
	if in.Progress != nil {
		in.Progress(fmt.Sprintf(f, a...))
	}
}

// fileJob is one content file of a Mod to parse.
type fileJob struct {
	mod   *Mod
	asset content.Asset
}

// run is the state Run's steps share: the input, the output being filled, the active Mods
// in load order and the merged Defs document.
type run struct {
	in       *Input
	out      *Output
	active   []*Mod
	isActive func(string) bool
	folders  map[string][]string
	requires map[string]map[string][]string
	skipped  map[string][]content.Skipped // conditional folders that do not load, by instance
	names    *xdoc.Names
	doc      *xdoc.Doc
	root     int32
	allDefs  map[string][]DefFact
	origin   map[int32]defLoc // top-level node -> where the def came from
	laps     lapClock         // the Def phase's steps (DefTimes)
	dlls     func() dllFacts  // the Harmony layer's reading, started once (startDLLs)
	unread   bool             // an enabled Mod's Def or patch file could not be read
	codes    chan *listCode   // what startCode reads; nil: no check of references
	refs     []*BrokenRef     // what xmlRefs found, one a Mod and missing thing
	code     *xmlWorld        // the classes refs was checked against, while there are any
	off      *inactiveJob     // the disabled Mods' Def facts, read beside the other layers
}

// Run performs the analysis.
func Run(in Input) (*Output, error) {
	t0 := time.Now()
	if in.Workers <= 0 {
		in.Workers = min(max(2, runtime.NumCPU()), 8)
	}
	if in.now == nil {
		in.now = time.Now
	}
	if in.read == nil {
		in.read = timedRead
	}
	if in.Readers <= 0 {
		in.Readers = DefaultReaders(in.Workers)
	}
	in.opens = make(chan struct{}, in.Readers)
	cpu0, cpuKnown := in.cpu()
	start := in.now()
	r, inactive := newRun(&in)
	in.packs = newPacks(in.Files, r.active, time.Now())
	r.laps = lapClock{now: in.now, last: start}
	r.resolveContent()

	// Def layer: active mods into the merged document, in load order.
	r.activeDefs()
	r.endDefs(start, cpu0, cpuKnown)
	// Inactive mods: facts only (cached by effective-content key), read beside the other
	// layers: only some patch reasons need them before the facts are saved.
	r.off = r.startInactive(inactive)
	if testInactiveFirst {
		r.off.wait()
	}

	// Patch layer.
	t1 := time.Now()
	sim := newSim(r.doc, r.root, r.active, in.MM, r.folders)
	sim.skippedOf, sim.packs = r.skipped, in.packs
	tops := r.parsePatches()
	r.startCode()
	t1s := time.Now()
	r.out.Stats.PatchParseMs = t1s.Sub(t1).Milliseconds()
	r.simulate(sim, tops)
	r.out.Stats.PatchSimMs = time.Since(t1s).Milliseconds()
	if in.AfterSimulation != nil {
		in.AfterSimulation()
	}

	// Facts and findings.
	r.patchFindings(sim, tops)
	// the last file is read: new packs are written beside the Harmony layer
	packed := make(chan struct{})
	go func() {
		defer close(packed)
		in.packs.save()
	}()
	// a reason that waited for the disabled Mods' facts: the wait is the Def phase's
	r.out.Stats.PatchMs = (time.Since(t1) - r.off.waitedIn).Milliseconds()
	r.out.Stats.DefTimes.Waited += r.off.waitedIn
	r.out.Stats.DefTimes.Total += r.off.waitedIn
	r.out.Stats.DefsMs = r.out.Stats.DefTimes.Total.Milliseconds()
	// The merged document (most of the heap) is not needed by the Harmony layer: freed
	// before it, the child's soft memory limit (app.AnalyzeMemoryLimit) does not make the
	// collector run without pause while the DLLs are read (18 §2).
	r.doc = nil

	// Harmony layer (independent of the others).
	t2 := time.Now()
	r.readAssemblies()
	out := r.out
	out.Stats.HarmonyMs = time.Since(t2).Milliseconds()
	t3 := time.Now()
	r.checkAPI()
	out.Stats.APIMs = time.Since(t3).Milliseconds()
	// the rest of the disabled Mods' facts: before Run returns, so that nothing of the job
	// runs beside the check's security scan (05 §5.7)
	r.finishInactive()
	<-packed
	out.Stats.TotalMs = time.Since(t0).Milliseconds()
	in.progress("done: %d failed operations, %d findings, %v", out.Stats.Failed, len(out.Findings), time.Since(t0).Round(time.Millisecond))
	return out, nil
}

// newRun splits the Mods into active (in load order) and inactive ones and starts the output.
func newRun(in *Input) (*run, []*Mod) {
	var active, inactive []*Mod
	for _, m := range in.Mods {
		if m.Pos > 0 {
			active = append(active, m)
		} else {
			inactive = append(inactive, m)
		}
	}
	sort.SliceStable(active, func(i, j int) bool { return active[i].Pos < active[j].Pos })
	activePkg := map[string]bool{}
	for _, m := range active {
		activePkg[m.Pkg] = true
	}
	r := &run{in: in, active: active,
		isActive: func(p string) bool { return activePkg[strings.TrimSuffix(strings.ToLower(p), "_steam")] }}
	r.out = &Output{Content: map[string]*ContentState{}, NewDefs: map[string][]DefFact{}, PatchTargets: map[string][]PatchTarget{}}
	r.out.Stats.ActiveMods, r.out.Stats.InstalledMods = len(active), len(in.Mods)
	r.out.Stats.Guards = true
	return r, inactive
}

// resolveContent resolves every Mod's load folders and records its content state. The
// Mods are resolved several at once (each reads its LoadFolders.xml and lists its folder,
// a few thousand system calls on a large library, before anything else can start; #34),
// then recorded in their order.
func (r *run) resolveContent() {
	r.folders = map[string][]string{}
	r.requires = map[string]map[string][]string{}
	r.skipped = map[string][]content.Skipped{}
	t := &r.out.Stats.DefTimes
	type resolved struct {
		res         content.Resolved
		key, defKey string
	}
	all := make([]resolved, len(r.in.Mods))
	r.in.eachMod("folders", r.in.Mods, func(i int, m *Mod) {
		res := content.Resolve(m.Dir, m.Decl.LoadFolders, r.in.MM, r.isActive)
		all[i] = resolved{res, res.Key(m.SnapHash, r.in.MM) + DefKeySuffix(), res.DefKey(m.SnapHash, content.HasFactFolders) + DefKeySuffix()}
	})
	for i, m := range r.in.Mods {
		res := all[i].res
		r.folders[m.Instance] = res.Folders
		r.requires[m.Instance] = res.Requires
		r.skipped[m.Instance] = res.Skipped
		r.out.Content[m.Instance] = &ContentState{Key: all[i].key, DefKey: all[i].defKey, Folders: res.Folders}
	}
	r.laps.lap(&t.Folders)
	keys := make([]string, len(r.active))
	r.in.eachMod("dlls", r.active, func(i int, m *Mod) {
		keys[i] = AssemblyKey(m, r.folders[m.Instance], r.in.HarmonySkip)
	})
	for i, m := range r.active {
		r.out.Content[m.Instance].AssemblyKey = keys[i]
	}
	r.laps.lap(&t.DLLs)
}

// eachMod calls f for every Mod, Readers of them at once, and waits for them: listing a
// Mod's folders waits on the system as opening its files does (#34, 1.2.1: over 5 s in 40
// of 136 slow checks, one Mod after another). f holds one of the run's tokens (opens), so a
// listing beside another pipeline stays within the Readers budget. step names the listing
// for a test's hook.
func (in *Input) eachMod(step string, mods []*Mod, f func(i int, m *Mod)) {
	each(len(mods), in.Readers, func(i int) {
		in.opens <- struct{}{}
		defer func() { <-in.opens }()
		if in.listing != nil {
			in.listing(step, mods[i])
		}
		f(i, mods[i])
	})
}

// assetJobs lists the files of kind (Defs, Patches) in the Mods' load folders, with their
// paths and how many folders it listed.
func (r *run) assetJobs(mods []*Mod, kind string) (jobs []fileJob, paths []string, dirs int) {
	type listed struct {
		as   []content.Asset
		dirs int
	}
	all := make([]listed, len(mods))
	r.in.eachMod(kind, mods, func(i int, m *Mod) {
		all[i].as, all[i].dirs = content.AssetsListed(m.Dir, r.folders[m.Instance], kind)
	})
	for i, m := range mods {
		dirs += all[i].dirs
		r.in.packs.list(m, all[i].as)
		for _, a := range all[i].as {
			jobs = append(jobs, fileJob{m, a})
		}
	}
	paths = make([]string, len(jobs))
	for i, j := range jobs {
		paths[i] = j.asset.Path
	}
	return jobs, paths, dirs
}

// parseFailed records a file that could not be parsed; count adds it to the run's total.
func (r *run) parseFailed(j fileJob, err error, count bool) {
	cs := r.out.Content[j.mod.Instance]
	cs.ParseErrors = append(cs.ParseErrors, j.asset.Rel+": "+err.Error())
	if count {
		var pe *fs.PathError
		r.unread = r.unread || errors.As(err, &pe)
		r.out.Stats.ParseErrors++
	}
}

// activeDefs builds the merged Defs document from the active Mods' Def files, in load order.
func (r *run) activeDefs() {
	r.names = xdoc.NewNames()
	r.doc = xdoc.New(r.names)
	r.root = r.doc.NewElement("Defs")
	r.doc.AppendChild(r.doc.Root(), r.root)
	r.allDefs = map[string][]DefFact{}
	r.origin = map[int32]defLoc{}
	t := &r.out.Stats.DefTimes
	jobs, paths, dirs := r.assetJobs(r.active, "Defs")
	r.laps.lap(&t.List)
	r.in.packs.load(r.in.Readers)
	done := 0
	t.Enabled = r.in.parseOrdered(paths, r.in.Workers, func(i int, evs []xdoc.Event, err error) {
		j := jobs[i]
		r.out.Content[j.mod.Instance].DefFiles++
		if err != nil {
			r.parseFailed(j, err, true)
			return
		}
		tops, lines := r.doc.Build(r.root, evs, true, false)
		for k, t := range tops {
			f := defFact(r.doc, t, j.asset.Rel, int(lines[k]))
			r.allDefs[j.mod.Instance] = append(r.allDefs[j.mod.Instance], f)
			r.origin[t] = defLoc{mod: j.mod, fact: f}
		}
		done++
		if done%500 == 0 {
			r.in.progress("defs: %d/%d files", done, len(jobs))
		}
	})
	t.Enabled.Dirs = dirs
	r.laps.lap(&t.Files)
	r.out.Stats.DefFiles = len(jobs)
	for _, m := range r.active {
		r.out.NewDefs[m.Instance] = r.allDefs[m.Instance]
		r.out.Stats.Defs += len(r.allDefs[m.Instance])
	}
	r.in.progress("defs: %d files, %d defs from %d active mods", len(jobs), r.out.Stats.Defs, len(r.active))
}

// parsePatches reads the active Mods' top-level patch operations, in load order.
func (r *run) parsePatches() []*topOp {
	jobs, paths, _ := r.assetJobs(r.active, "Patches")
	var tops []*topOp
	r.in.parseOrdered(paths, r.in.Workers, func(i int, evs []xdoc.Event, err error) {
		j := jobs[i]
		r.out.Content[j.mod.Instance].PatchFiles++
		if err != nil {
			r.parseFailed(j, err, true)
			return
		}
		pd := xdoc.New(r.names)
		pd.Build(pd.Root(), evs, false, true)
		de := pd.DocElement()
		if de == xdoc.None || pd.Name(de) != "Patch" {
			return
		}
		for _, c := range pd.Children(de) {
			if pd.Name(c) == "Operation" {
				tops = append(tops, &topOp{mod: j.mod, file: j.asset.Rel, op: parseOp(pd, c), folderReq: folderRequires(r.requires[j.mod.Instance], j.asset.Path)})
			}
		}
	})
	r.out.Stats.PatchFiles = len(jobs)
	byMod := map[string][]*Op{}
	for _, t := range tops {
		byMod[t.mod.Instance] = append(byMod[t.mod.Instance], t.op)
	}
	for inst, ops := range byMod {
		r.out.PatchTargets[inst] = patchTargets(ops)
	}
	r.in.progress("patches: %d files, %d operations", len(jobs), len(tops))
	return tops
}

// simulate runs the operations against the merged document and records the run's size.
func (r *run) simulate(sim *sim, tops []*topOp) {
	seq := map[string]int{}
	st := &r.out.Stats
	last := time.Now()
	slow := slowest[*topOp]{n: SlowestOpsKept}
	for k, t := range tops {
		seq[t.mod.Instance]++
		t.seq = seq[t.mod.Instance]
		t0 := time.Now()
		sim.run(t)
		now := time.Now()
		slow.add(t, now.Sub(t0))
		if d := now.Sub(t0).Milliseconds(); d > st.SlowestMs {
			st.SlowestMs, st.SlowestOp = d, fmt.Sprintf("%s %s:%d", t.mod.Name, t.file, t.op.Line)
		}
		// every 1000 operations, and at least every ProgressEvery while operations are
		// slow: the window's elapsed time moves only with these lines (05 §3)
		if (k+1)%1000 == 0 || k+1 == len(tops) || now.Sub(last) >= ProgressEvery {
			r.in.progress("patches: %d/%d operations", k+1, len(tops))
			last = now
		}
	}
	st.TopOps = len(tops)
	if testAfterSim != nil {
		testAfterSim(sim)
	}
	for i, t := range slow.items {
		ot := OpTime{Instance: t.mod.Instance, Pkg: t.mod.Pkg, File: t.file,
			Class: t.op.Class, XPath: t.reportXPath(), TooSlow: t.slow, Dur: slow.durs[i], Inner: t.innerDur, Ops: t.ops}
		if t.worstExpr != ot.XPath {
			ot.SlowXPath, ot.SlowDur = t.worstExpr, t.worstDur
		}
		st.SlowestOps = append(st.SlowestOps, ot)
	}
	st.IndexHits, st.IndexRebuilds, st.Evaluations = sim.ix.Hits, sim.ix.Builds, sim.evals
	st.EngineEvals, st.ReusedEvals, st.EvalSteps = sim.engineEvals, sim.memoHits, sim.steps
	st.Nodes, st.TextMB = r.doc.Len(), r.doc.TextBytes()>>20
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	st.PeakHeapMB = int(ms.HeapInuse >> 20)
	sim.release()
	runtime.GC()
	runtime.ReadMemStats(&ms)
	st.LiveHeapMB = int(ms.HeapInuse >> 20)
}

// patchFindings builds the patch facts and the Def, parent and patch findings.
func (r *run) patchFindings(sim *sim, tops []*topOp) {
	out := r.out
	kb := newKnowledge(r.in.Mods, r.allDefs, func() map[string][]DefFact {
		select {
		case <-r.off.done:
		default:
			// a wait for files of disabled Mods (up to 115 s in #34): the DLLs, which need
			// nothing of this layer, are read meanwhile
			r.startDLLs()
		}
		w := r.off.wait()
		r.off.waitedIn = w
		return r.off.defs
	})
	out.Patches = sim.facts(tops, kb)
	for i, p := range out.Patches {
		if p.Result == ResultFailed {
			out.Stats.Failed++
		}
		if p.Result == ResultUnknown {
			out.Stats.UnknownOps++
		}
		if tops[i].slow {
			out.Stats.SlowOps++
		}
	}
	out.Findings = append(out.Findings, defFindings(r.active, r.allDefs, r.isActive)...)
	out.Findings = append(out.Findings, sim.parentFindings(r.origin, tops, r.isActive)...)
	out.Findings = append(out.Findings, sim.findings(tops, out.Patches)...)
	r.xmlRefs(sim, tops)
	r.origin = nil // not needed by the Harmony layer; free it as the unsplit Run did
}

// dllFacts is what harmonyLayer returns.
type dllFacts struct {
	facts []*AssemblyFacts
	times []DLLTime
}

// startDLLs starts reading the active Mods' DLLs, once; r.dlls waits for them.
func (r *run) startDLLs() {
	if r.dlls != nil {
		return
	}
	if r.in.BeforeDLLs != nil {
		r.in.BeforeDLLs()
	}
	skip := r.in.HarmonySkip
	if skip == nil {
		skip = harmony.DefaultSkip
	}
	c := make(chan dllFacts, 1)
	go func() {
		fs, ts := r.in.harmonyLayer(r.active, r.folders, skip)
		c <- dllFacts{fs, ts}
	}()
	r.dlls = func() dllFacts { return <-c }
}

// readAssemblies reads the active Mods' assemblies and adds the Harmony findings.
func (r *run) readAssemblies() {
	out := r.out
	r.startDLLs()
	d := r.dlls()
	out.Assemblies = d.facts
	times := d.times
	targets := map[string]bool{}
	for _, a := range out.Assemblies {
		out.Stats.Assemblies++
		out.Stats.HarmonyPatches += len(a.Patches)
		out.Stats.Types += len(a.Types)
		if a.Err != "" {
			out.Stats.AssemblyErrors++
		}
		for _, p := range a.Patches {
			if p.TargetType != "" && p.TargetMethod != "" {
				targets[p.TargetType+"."+p.TargetMethod+p.Args] = true
			}
		}
	}
	out.Stats.HarmonyTargets = len(targets)
	slow := slowest[DLLTime]{n: SlowestDLLsKept}
	for _, t := range times {
		if t.Cached {
			out.Stats.DLLsCached++
		}
		slow.add(t, t.Dur)
	}
	out.Stats.SlowestDLLs = slow.items
	out.Findings = append(out.Findings, harmonyFindings(r.active, out.Assemblies)...)
	out.Findings = append(out.Findings, asmDuplicates(r.active, out.Assemblies)...)
}

// slowest keeps the n items that took longest, slowest first. Adding costs one comparison
// unless the item is among them (the slow-check report's cheap collection, 16 §2.14).
type slowest[T any] struct {
	n     int
	items []T
	durs  []time.Duration
}

func (s *slowest[T]) add(x T, d time.Duration) {
	if len(s.items) == s.n && d <= s.durs[len(s.durs)-1] {
		return
	}
	i := len(s.items)
	if i == s.n {
		i--
	} else {
		var zero T
		s.items, s.durs = append(s.items, zero), append(s.durs, 0)
	}
	for i > 0 && s.durs[i-1] < d {
		s.items[i], s.durs[i] = s.items[i-1], s.durs[i-1]
		i--
	}
	s.items[i], s.durs[i] = x, d
}

// reportXPath is the expression the report names: the one past the step budget, the
// operation's own, or for a sequence or a conditional the first inside it.
func (t *topOp) reportXPath() string {
	if t.slowXPath != "" {
		return t.slowXPath
	}
	return firstXPath(t.op)
}

func firstXPath(o *Op) string {
	if o == nil {
		return ""
	}
	if o.XPath != "" {
		return o.XPath
	}
	for _, c := range o.ops {
		if x := firstXPath(c); x != "" {
			return x
		}
	}
	if x := firstXPath(o.match); x != "" {
		return x
	}
	return firstXPath(o.nomatch)
}

func defFact(d *xdoc.Doc, t int32, file string, line int) DefFact {
	f := DefFact{Type: d.Name(t), File: file, Line: line}
	f.Content = extractDefContent(d, t)
	if c := d.Child(t, "defName"); c != xdoc.None {
		f.DefName = strings.Clone(strings.TrimSpace(d.InnerText(c))) // detach from the doc's text pages
	}
	f.Name, _ = d.Attr(t, "Name")
	f.Parent, _ = d.Attr(t, "ParentName")
	f.MayRequire, _ = d.Attr(t, "MayRequire")
	f.MayRequireAny, _ = d.Attr(t, "MayRequireAnyOf")
	if a, ok := d.Attr(t, "Abstract"); ok && strings.EqualFold(strings.TrimSpace(a), "true") {
		f.Abstract = true
	}
	return f
}

// folderRequires returns the packages a conditional load folder containing path requires.
func folderRequires(req map[string][]string, path string) []string {
	var out []string
	lp := strings.ToLower(path)
	for f, pkgs := range req {
		if strings.HasPrefix(lp, strings.ToLower(f)+string(os.PathSeparator)) {
			out = append(out, pkgs...)
		}
	}
	return out
}
