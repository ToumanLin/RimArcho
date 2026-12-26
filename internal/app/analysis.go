package app

import (
	"bufio"
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/analyze"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/fsscan"
	"github.com/ToumanLin/RimArcho/internal/machine"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// AnalyzeMemoryLimit is the soft memory limit of the `archo analyze` child on a computer
// with ram bytes of physical memory (0: unknown), 05 §3. A big list's merged document
// alone is past a small limit (6 million nodes are 260 MiB before their text), and then
// the collector runs without pause for the whole check (18 §2). The limit caps what the
// child may keep, not what it uses: a small list stays small under any of them.
func AnalyzeMemoryLimit(ram int64) int64 {
	const gib = 1 << 30
	switch {
	case ram < 7*gib+gib/2: // under 8 GB as sold, and unknown
		return 512 << 20
	case ram < 30*gib:
		return 1 << 30
	}
	return 1536 << 20
}

// ModDir is where an instance's files are (links resolved).
func (ix *Index) ModDir(m *store.Mod) string {
	if m.RealPath != "" {
		return m.RealPath
	}
	if s := ix.Source(m.SourceID); s != nil {
		return filepath.Join(s.Root, m.Rel)
	}
	return m.Rel
}

// ModIsLink checks the registered entry before resolving it to its target.
// ModDir normally returns RealPath, which no longer identifies a junction itself.
func (ix *Index) ModIsLink(m *store.Mod) bool { return ix.LinkEntry(m) != "" }

// LinkEntry is the link a linked copy is seen through (the entry in its source, such as
// Mods/_Link_<id>), "" when the copy is a real folder.
func (ix *Index) LinkEntry(m *store.Mod) string {
	entry := ""
	if s := ix.Source(m.SourceID); s != nil {
		if entry = filepath.Join(s.Root, m.Rel); source.IsLink(entry) {
			return entry
		}
	}
	// the folder itself, when it is not the entry just looked at (a copy's real path is
	// usually its entry: one look, not two, for each of thousands of copies)
	if p := ix.ModDir(m); env.PathKey(p) != env.PathKey(entry) && source.IsLink(p) {
		return p
	}
	return ""
}

// LinkMaker names the tool a link's name says made it: RimCrow for `_Link_`, RimArcho for
// its own prefixes (09 §3), "" when the name says nothing.
func LinkMaker(link string) string {
	n := strings.ToLower(filepath.Base(link))
	switch {
	case strings.HasPrefix(n, "_link_"):
		return "RimCrow"
	case strings.HasPrefix(n, "_archo_"), strings.HasPrefix(n, "!archopack_"):
		return "RimArcho"
	}
	return ""
}

// analysisMods: the enabled list in order, plus every other live instance the list could
// load: registered, or deployable through a link on save (SteamCMD and extra folders).
// Inactive ones are definers for no-match reasons and the missing-parent provider index
// (05 §4.3). pos is 1-based; 0 = inactive.
func analysisMods(st *LoadoutState) ([]*store.Mod, map[string]int) {
	pos := map[string]int{}
	for i, e := range st.List {
		if e.Instance != "" {
			if _, dup := pos[e.Instance]; !dup {
				pos[e.Instance] = i + 1
			}
		}
	}
	var all []*store.Mod
	for _, m := range st.Ix.Mods {
		if !m.TombstoneAt.IsZero() || m.SnapID == 0 {
			continue
		}
		if pos[m.ID] == 0 && (m.Residue || m.Unloadable != "" || !st.Reg.Loadable(m.ID) && !st.Deployable(m)) {
			continue
		}
		all = append(all, m)
	}
	// The player's names for Mods (aliases) are no part of a check: neither its order nor
	// what a patch's mod names match (analysisName) changes with them.
	names := make(map[string]string, len(all))
	for _, m := range all {
		names[m.ID] = strings.ToLower(analysisName(m))
	}
	slices.SortStableFunc(all, func(a, b *store.Mod) int {
		return cmp.Or(cmp.Compare(names[a.ID], names[b.ID]), cmp.Compare(a.SourceLabel, b.SourceLabel), cmp.Compare(a.ID, b.ID))
	})
	return all, pos
}

// analysisName is the Mod's own name, the one the game and PatchOperationFindMod know.
func analysisName(m *store.Mod) string {
	if m.Name != "" {
		return m.Name
	}
	return m.Rel
}

// AnalysisKey identifies what an analysis depends on: analyzer and Def content versions
// (a change to the stored content fields alone runs it again), game version, and
// every included instance with its snapshot and position, and whether its source was
// missing. Cheap (no declarations loaded).
func (a *App) AnalysisKey(st *LoadoutState, mm string) string {
	if mm == "" {
		mm = st.GameMM()
	}
	all, pos := analysisMods(st)
	h := sha256.New()
	fmt.Fprintf(h, "v%d|c%d|p%d|%s\n", analyze.Version, analyze.DefContentVersion, analyze.PatchVersion, mm)
	if mm == env.MajorMinor(st.Ix.Env.GameVersion) {
		// the missing game API check binds against this build (05 §5.3)
		fmt.Fprintf(h, "game %s a%d\n", st.Ix.Env.GameVersion, analyze.APICacheVersion)
	}
	// A Mod whose source was missing (a game folder moved away) could not be read: a check
	// then is not the check of the folder found again, so the scan that finds it makes the
	// result stale (VM round W2 2026-12-11: 221 false parent-missing errors with Core's Data
	// away stayed the list's result). Nothing is added while every source is there.
	missing := map[string]bool{}
	for _, s := range st.Ix.Sources {
		if s.Status == source.StatusMissing {
			missing[s.ID] = true
		}
	}
	for _, m := range all {
		if missing[m.SourceID] {
			fmt.Fprintf(h, "%s %x %d missing\n", m.ID, m.SnapHash, pos[m.ID])
			continue
		}
		fmt.Fprintf(h, "%s %x %d\n", m.ID, m.SnapHash, pos[m.ID])
	}
	return fmt.Sprintf("%x", h.Sum(nil))[:24]
}

// AnalyzeInput builds the analysis input from the workspace. mm overrides the game version
// ("" = the environment's).
func (a *App) AnalyzeInput(st *LoadoutState, mm string) (analyze.Input, string, error) {
	if mm == "" {
		mm = st.GameMM()
	}
	in := analyze.Input{MM: mm}
	all, pos := analysisMods(st)
	if err := a.Store.LoadDecls(all); err != nil {
		return in, "", err
	}
	for _, m := range all {
		in.Mods = append(in.Mods, &analyze.Mod{
			Instance: m.ID, Lineage: m.LineageID, SnapID: m.SnapID, SnapHash: m.SnapHash,
			Dir: st.Ix.ModDir(m), Pkg: strings.TrimSuffix(strings.ToLower(m.PackageID), "_steam"),
			Name: analysisName(m), Decl: m.Decl(), Pos: pos[m.ID],
		})
	}
	in.Cached = a.Store.CachedDefs
	in.CachedMany = a.Store.CachedDefsMany
	in.Workers = a.AnalyzeWorkers
	in.Readers = a.AnalyzeReaders
	if in.Readers <= 0 {
		in.Readers = AnalyzeReaders(fsscan.DiskType(st.Ix.Env.GameRoot), in.Workers)
	}
	return in, a.AnalysisKey(st, mm), nil
}

// AnalyzeReaders is how many Def and Patch files a check opens at once on a disk of the
// given type ("ssd", "hdd", "" unknown) with workers parsing them (0: analyze.Run's
// default). Opening waits on the system, so more readers than workers (18 §2 "Def files
// opened at once"); a hard disk keeps one per worker, as it seeks between them.
func AnalyzeReaders(disk string, workers int) int {
	if workers <= 0 {
		workers = min(max(2, runtime.NumCPU()), 8) // analyze.Run's default
	}
	switch disk {
	case "hdd":
		return workers
	case "ssd":
		return 16
	}
	return analyze.DefaultReaders(workers)
}

// AnalyzeReport is the outcome of Analyze.
type AnalyzeReport struct {
	ID    int64
	Key   string
	MM    string
	Stats analyze.Stats
}

// Analyze runs the Def and Patch layers in this process and stores the result. It is what
// the `archo analyze` child does (05 §3); other callers go through EnsureAnalysis.
func (a *App) Analyze(progress func(string)) (*AnalyzeReport, error) {
	return a.AnalyzeContext(context.Background(), progress)
}

// runAnalysis is analyze.Run (tests replace it with one that fails).
var runAnalysis = analyze.Run

// AnalyzeContext allows cancellation before publishing the completed analysis. It is the
// can-it-run check's primitive: one check row (oplog.Check, 13 §1.3) records its duration and
// phases (CheckPhases), whichever surface started it.
func (a *App) AnalyzeContext(ctx context.Context, progress func(string)) (rep *AnalyzeReport, err error) {
	h := a.Ops.Begin(oplog.Row{Op: oplog.Check, EnvID: a.opEnv()})
	var ph CheckPhases
	ph.Automatic = a.AnalyzeBackground
	mark := time.Now()
	gc0 := gcCPU()
	watch := a.watchCheck()
	var report *CheckReport // for the slow-check report (16 §2.14), saved with the row
	lap := func() int64 {
		now := time.Now()
		d := now.Sub(mark).Milliseconds()
		mark = now
		return d
	}
	defer func() {
		watch.stop()
		if h == nil {
			return
		}
		result := oplog.OK
		if err != nil {
			result = oplog.Failed
		}
		if report != nil {
			watch.fill(report)
			report.GCMs = gcMs(gcCPU()-gc0, report.CPUMs)
			a.saveCheckReport(*report)
		}
		h.End(result, joinDetail(ph.Detail(), errText(err)))
	}()
	st, err := a.analysisLoadout()
	if err != nil {
		return nil, err
	}
	if st.Plan != nil && h != nil {
		h.SetSubject(st.Plan.Name)
	}
	in, key, err := a.AnalyzeInput(st, "")
	if err != nil {
		return nil, err
	}
	ph.Game = st.GameMM()
	for _, m := range in.Mods {
		ph.Total++
		if m.Pos > 0 {
			ph.Active++
		}
	}
	list := "new"
	if prev, _ := a.analysisOf(st, false); prev != nil && prev.Run != nil {
		list = map[bool]string{true: "same", false: "changed"}[prev.Run.RunKey == key]
	}
	ph.Add("read", lap())
	in.Progress, in.CPU = progress, processCPU
	caches := a.openCheckCaches(&in, st.Ix.Env)
	// The security scan of the enabled Mods (05 §5.7) starts with the analysis, in this child,
	// with checkSecurityNarrow workers beside it, its DLL phase included, and all of them
	// after it; once the analysis ends the check waits for it at most
	// SecurityCheckWait. Reading a Mod with no stored
	// reports is mostly CPU (its DLLs): a list of 300 new Mods takes minutes, so after a new
	// reports version or on a new home a scan that began after the analysis always took the
	// whole wait (#34, 1.1.10 on). Not Core and the DLCs: nothing counts their reports
	// (SecurityCoverage), and on a cold hard disk their thousands of files alone took the
	// whole wait after a new reports version (#34).
	var enabled []*store.Mod
	for _, e := range st.List {
		if m := st.Ix.ByID[e.Instance]; m != nil && m.Kind != source.Official {
			enabled = append(enabled, m)
		}
	}
	wide := make(chan struct{})
	sec := a.startSecurityScan(ctx, st.Ix, enabled, secScanOptions{workers: securityWorkers, narrow: checkSecurityNarrow, wide: wide})
	started := a.Now()
	out, err := runAnalysis(in)
	if err != nil {
		caches.files.close()
		sec.wait(ctx, 0) // what it read is kept; a stuck read is left behind
		return nil, err
	}
	close(wide)
	caches.save()
	run := lap()
	a.waitCheckSecurity(ctx, sec, progress)
	ph.Add("security", lap())
	ws := map[string]string{}
	for _, m := range st.Ix.Mods {
		if id := m.WorkshopID(); id != "" {
			ws[m.ID] = id
		}
	}
	rp := checkReport(h.ID(), out.Stats, func(inst string) string { return ws[inst] })
	rp.OpenMs, rp.List, rp.Workers, rp.Readers, rp.MemLimitMB = a.OpenedIn.Milliseconds(), list, in.Workers, in.Readers, memLimitMB()
	if rp.Workers <= 0 {
		rp.Workers = min(max(2, runtime.NumCPU()), 8) // analyze.Run's default
	}
	report = &rp
	ph.Add("defs", out.Stats.DefsMs)
	ph.Add("patches", out.Stats.PatchMs)
	ph.Add("harmony", out.Stats.HarmonyMs)
	ph.Add("api", out.Stats.APIMs)
	if rest := run - out.Stats.DefsMs - out.Stats.PatchMs - out.Stats.HarmonyMs - out.Stats.APIMs; rest > 0 {
		ph.Add("cache", rest)
	}
	in = analyze.Input{} // release the declarations before writing
	// The log attribution's reference index for this set (06 §5), so the first query on a
	// new log does not read every mod file. It reads the enabled Mods' files and no fact
	// the save writes, so it runs beside the save, which mostly waits on SQLite and its own
	// pauses (yieldAnalysisWrite): after it, the index took 0.2–0.9 s of a check (#34).
	// "refs" is what is left of it when the save ends.
	refs := make(chan struct{})
	go func() {
		defer close(refs)
		a.RefIndex(st)
	}()
	var saved store.SaveTimes
	id, err := a.Store.SaveAnalysisTimed(ctx, st.Ix.Env.GameID, SetFingerprint(st.List), key, st.GameMM(), a.planSetKeys(st), out, started, a.Now(), &saved)
	if err != nil {
		<-refs
		return nil, err
	}
	wal := time.Now()
	a.Store.TruncateWAL() // a first analysis writes ~100 MB through the WAL (04 §4)
	rp.Save = checkSave(&saved, time.Since(wal))
	ph.Add("save", lap())
	if progress != nil {
		progress("Indexing Def references")
	}
	<-refs
	ph.Add("refs", lap())
	st.Ix.resetAutoTags() // new Def facts: suggested tags are worked out again (07 §6.1)
	return &AnalyzeReport{ID: id, Key: key, MM: st.GameMM(), Stats: out.Stats}, nil
}

// checkCaches is what a check keeps for later ones beside the store; each may be nil.
type checkCaches struct {
	dlls  *dllPack
	files *filePackDir
	apis  *apiCache
}

// openCheckCaches opens a check's caches into in, and names the game API it checks against.
func (a *App) openCheckCaches(in *analyze.Input, e *env.Environment) checkCaches {
	c := checkCaches{a.assemblyCache(), a.filePacks(), a.apiCheckCache()}
	if c.dlls != nil {
		in.Assemblies = c.dlls
	}
	if c.files != nil {
		in.Files = c.files
	}
	if in.MM == env.MajorMinor(e.GameVersion) {
		// the DLLs are bound against the installed game, so only for its own version
		in.Managed = env.ManagedDir(e.GameRoot)
		if c.apis != nil {
			in.APIs = c.apis
		}
	}
	return c
}

func (c checkCaches) save() {
	c.dlls.save()
	c.files.save()
	c.apis.save()
}

// waitCheckSecurity waits for a check's security scan after its analysis: at most
// SecurityCheckWait, or SecurityLaterWait when the caller reads the rest.
func (a *App) waitCheckSecurity(ctx context.Context, sec *secScan, progress func(string)) {
	if progress != nil {
		progress("Security: reading what the enabled mods can do")
	}
	limit := SecurityCheckWait
	if a.SecurityLater {
		limit = min(limit, SecurityLaterWait)
	}
	if _, left := sec.wait(ctx, limit); left > 0 && progress != nil {
		progress(fmt.Sprintf(securityLeftLine, left))
	}
}

// securityLeftLine is the progress line of a check that left Mods for a later security scan.
const securityLeftLine = "Security: %d enabled mods not read yet · the next check or scan reads them"

// SecurityLeft reads how many Mods a check left unread from its progress line (the child
// puts "progress: " before it): the window then reads them itself (App.SecurityLater).
func SecurityLeft(line string) (n int, ok bool) {
	k, err := fmt.Sscanf(strings.TrimPrefix(strings.TrimSpace(line), "progress: "), securityLeftLine, &n)
	return n, err == nil && k == 1 && n > 0
}

// AnalysisState says whether the stored analysis matches the current workspace.
type AnalysisState struct {
	Run   *store.Analysis // nil: never analysed
	Fresh bool
}

// Analysis returns the stored run of st's slot — its enabled set (05 §3) — and whether it
// is current. Each plan's newest run is kept, so switching plans back and forth reuses it.
// A slot not analysed yet (the list just gained or lost a mod) shows the environment's
// newest run as stale, as before slots existed, until the analysis catches up.
func (a *App) Analysis(st *LoadoutState) (*AnalysisState, error) { return a.analysisOf(st, true) }

// analysisOf is Analysis; without newest an empty slot is "never analysed" (the per-plan
// rows: another plan's run says nothing about this one).
func (a *App) analysisOf(st *LoadoutState, newest bool) (*AnalysisState, error) {
	a.Store.MM = st.GameMM()
	r, err := a.Store.LatestAnalysis(st.Ix.Env.GameID, SetFingerprint(st.List))
	if err == nil && r == nil && newest {
		r, err = a.Store.NewestAnalysis(st.Ix.Env.GameID)
	}
	if err != nil {
		return nil, err
	}
	s := &AnalysisState{Run: r}
	if r != nil {
		s.Fresh = r.RunKey == a.AnalysisKey(st, "")
	}
	return s, nil
}

// ChildAnalyze runs `<this executable> analyze --env <name>` and streams its output lines.
func ChildAnalyze(home, envName, plan, mm string, progress func(string)) error {
	return ChildAnalyzeExeOf("", home, envName, plan, mm, false, progress)
}

// ChildAnalyzeExe is ChildAnalyze with an explicit archo executable. plan is the list a
// session opened ("" the current one, 07 §1.3).
func ChildAnalyzeExe(exe, home, envName, plan, mm string, progress func(string)) error {
	return ChildAnalyzeExeOf(exe, home, envName, plan, mm, false, progress)
}

// ChildAnalyzeExeOf is ChildAnalyzeExe; background starts an automatic check's child
// (`analyze --background`, SetAnalyzeBackground). exe "" is this executable.
func ChildAnalyzeExeOf(exe, home, envName, plan, mm string, background bool, progress func(string)) error {
	return ChildAnalyzeClocked(exe, home, envName, plan, mm, background, false, nil, progress)
}

// ChildAnalyzeClocked is ChildAnalyzeExeOf that also records on clock (nil: none) when the
// child started and exited, for the slow-check report (16 §2.14). securityLater is
// App.SecurityLater.
func ChildAnalyzeClocked(exe, home, envName, plan, mm string, background, securityLater bool, clock *CheckClock, progress func(string)) error {
	if exe == "" {
		var err error
		if exe, err = os.Executable(); err != nil {
			return err
		}
		if b := strings.ToLower(filepath.Base(exe)); strings.HasSuffix(b, ".test") || strings.HasSuffix(b, ".test.exe") {
			// A test binary would run its tests again instead of `analyze`, and those could
			// start it again: tests set App.AnalyzeRunner (testkit uses InProcessAnalyze).
			return errors.New("child analysis from a test binary: set App.AnalyzeRunner")
		}
	}
	args := []string{"analyze"}
	if background {
		args = append(args, "--background")
	}
	if securityLater {
		args = append(args, "--security-later")
	}
	if envName != "" {
		args = append(args, "--env", envName)
	}
	if plan != "" {
		args = append(args, "--open-plan", plan)
	}
	if mm != "" {
		args = append(args, "--game-version", mm)
	}
	cmd := exec.Command(exe, args...)
	cmd.Env = ChildEnv(home)
	hideWindow(cmd)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return err
	}
	if clock != nil {
		clock.Started = time.Now()
		clock.watchSleep()
	}
	var last string
	sc := bufio.NewScanner(out)
	for sc.Scan() {
		last = sc.Text()
		if progress != nil {
			progress(strings.TrimSpace(last))
		}
	}
	err = cmd.Wait()
	if clock != nil {
		clock.Exited = time.Now()
		clock.sleepEnded()
	}
	if err != nil {
		return fmt.Errorf("archo analyze: %v (%s)", err, last)
	}
	return nil
}

// InProcessAnalyze is an App.AnalyzeRunner that runs the analysis in this process (tests),
// on a session of its own like the `archo analyze` child: never on from itself, which the
// caller's page or request may use at the same time.
func InProcessAnalyze(from *App, progress func(string)) error {
	r, err := from.ReadSession()
	if err != nil {
		return err
	}
	defer r.Close()
	_, err = r.Analyze(progress)
	return err
}

// AnalyzeFrom is a copy of a's options for an AnalyzeRunner on another goroutine, with
// envName pinned: the runner reads it there while a goes on changing (another list opened,
// another Game Config), as the child's arguments are fixed when it starts.
func (a *App) AnalyzeFrom(envName string) *App {
	b := &App{Store: a.Store}
	b.ReadOptions(a)
	b.OpenPlan, b.PlanName = 0, a.OpenPlanName()
	b.EnvName = envName
	b.AnalyzeBackground, b.SecurityLater = a.AnalyzeBackground, a.SecurityLater
	return b
}

// ErrStillComputing: the analysis did not finish within App.AnalyzeWait; it goes on in
// the background and a later call picks up the result.
var ErrStillComputing = errors.New("the Def/Patch/Harmony analysis is still computing in the background; call again in a few seconds")

type pendingAnalysis struct {
	key  string
	done chan error
}

// AnalysisRunning reports whether this session's background EnsureAnalysis still runs.
func (a *App) AnalysisRunning() bool {
	return a.analyzing != nil && len(a.analyzing.done) == 0
}

// EnsureAnalysis brings the stored analysis up to date (05 §3: on demand), using the
// configured runner — by default the `archo analyze` child process.
func (a *App) EnsureAnalysis(progress func(string)) (*AnalysisState, error) {
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	s, err := a.Analysis(st)
	if err != nil || s.Fresh {
		return s, err
	}
	run := a.AnalyzeRunner
	if run == nil {
		run = func(from *App, p func(string)) error {
			return ChildAnalyzeExeOf(from.AnalyzeExe, from.Home, from.EnvName, from.PlanName, from.GameVersion, from.AnalyzeBackground, p)
		}
	}
	// the options are read now: with AnalyzeWait the runner goes on in a goroutine, after
	// EnsureLogAnalysis may have put GameVersion back
	from := a.AnalyzeFrom(st.Ix.Env.Name)
	if a.AnalyzeWait <= 0 {
		if err := run(from, progress); err != nil {
			return s, err
		}
	} else {
		key := st.Ix.Env.ID + "|" + st.GameMM() + "|" + SetFingerprint(st.List)
		if a.analyzing == nil || a.analyzing.key != key {
			p := &pendingAnalysis{key: key, done: make(chan error, 1)}
			a.analyzing = p
			go func() { p.done <- run(from, nil) }()
		}
		select {
		case err := <-a.analyzing.done:
			a.analyzing = nil
			if err != nil {
				return s, err
			}
		case <-time.After(a.AnalyzeWait):
			return s, ErrStillComputing
		}
	}
	st, err = a.Loadout()
	if err != nil {
		return nil, err
	}
	return a.Analysis(st)
}

// SetAnalyzeLimits applies the analysis child's memory settings.
func SetAnalyzeLimits() { debug.SetMemoryLimit(AnalyzeMemoryLimit(machine.TotalRAM())) }

// memLimitMB is this process's soft memory limit in MiB (0: none).
func memLimitMB() int {
	l := debug.SetMemoryLimit(-1)
	if l == math.MaxInt64 {
		return 0
	}
	return int(l >> 20)
}

// SetAnalyzeBackground makes this process an automatic check's (`analyze --background`,
// 16 §8.9): background work (SetBackground) whose parsing workers are its threads. Its
// file readers mostly wait for the system to open a file (AnalyzeReaders); beside a
// running game they are two per thread. The result is the same; it only takes longer
// while it stays out of the way of the game and the window.
func (a *App) SetAnalyzeBackground() {
	n, game := a.SetBackground()
	a.AnalyzeWorkers = n
	if game {
		// beside a running game: opening files costs the antivirus's CPU too
		a.AnalyzeReaders = 2 * n
	}
	a.AnalyzeBackground = true // its check row says automatic
}

// anyGameRunning reports whether a RimWorld process runs, of any installation (tests:
// whether GameProbe finds this environment's).
func (a *App) anyGameRunning() bool {
	if a.GameProbe != nil {
		g, _ := a.GameRunning()
		return g != nil
	}
	return len(gameProcesses()) > 0
}
