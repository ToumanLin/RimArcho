package app

import (
	"encoding/json"
	"log"
	"runtime/metrics"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ToumanLin/RimArcho/internal/analyze"
	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// The slow-check report (16 §2.14 "Slow checks") needs more than a check row's one line
// (CheckPhases): which operations and DLLs were slowest, whether the check was a repeat,
// and when the check's process started and ended. The analysis writes CheckReport beside
// its row; the window or the terminal keeps a CheckClock while the child runs.

// checkReportMeta holds the newest check's CheckReport (JSON); each check replaces it.
const checkReportMeta = "check:report"

// CheckReport is what one check measured beyond its row's phases. Paths in it are relative
// to a Mod's folder.
type CheckReport struct {
	Row int64 `json:"row"` // the check row (oplog.Check) it belongs to
	// OpenMs: opening the data folder (app.OpenWith) before the row began, in the process
	// that ran the check
	OpenMs int64 `json:"open_ms"`
	// List: "new" (no earlier check of this list), "changed" (its Mods, versions or order
	// changed since the last check) or "same" (a repeat)
	List       string `json:"list"`
	ModsRead   int    `json:"mods_read"`   // Mods whose files were read
	ModsCached int    `json:"mods_cached"` // inactive Mods whose facts came from the cache
	Workers    int    `json:"workers"`
	Readers    int    `json:"readers,omitempty"` // files opened at once (analyze.Input.Readers)
	GCMs       int64  `json:"gc_ms"`             // CPU time of the garbage collector during the check (gcCPU)
	PeakHeapMB int    `json:"peak_heap_mb"`
	MemLimitMB int    `json:"mem_limit_mb"` // the process's soft memory limit (AnalyzeMemoryLimit)
	// While the row was open (checkWatch): the process's CPU time and how long the computer
	// slept (nil: not known), and whether the game ran (seenYes and so on; "": a report
	// from before 1.1.8, as is one without Defs)
	CPUMs   *int64 `json:"cpu_ms,omitempty"`
	SleptMs *int64 `json:"slept_ms,omitempty"`
	// Faults and HardFaults: page faults (machine.Faults); RanPct: ranPct; NormalMs: how long
	// the check had normal priority, the rest was below it (nil: not a window's or a
	// terminal's check); Threads: threads for Go code when it began
	Faults      *int64 `json:"faults,omitempty"`
	HardFaults  *int64 `json:"hard_faults,omitempty"`
	RanPct      *int   `json:"ran_pct,omitempty"`
	NormalMs    *int64 `json:"normal_ms,omitempty"`
	Threads     int    `json:"threads,omitempty"`
	GameAtStart string `json:"game_at_start,omitempty"`
	GameSeen    string `json:"game_seen,omitempty"`
	// Defs breaks the defs phase down, as it is sent
	Defs *feedback.TimingDefs `json:"defs,omitempty"`
	// Save breaks the save phase down, as it is sent
	Save *feedback.TimingSave `json:"save,omitempty"`

	Ops            int        `json:"ops"`
	Nodes          int        `json:"nodes"`
	TooSlow        int        `json:"too_slow"`
	PatchParseMs   int64      `json:"patch_parse_ms"`
	PatchSimMs     int64      `json:"patch_sim_ms"`
	SlowestOps     []CheckOp  `json:"slowest_ops,omitempty"`
	DLLs           int        `json:"dlls"`
	DLLsCached     int        `json:"dlls_cached"`
	HarmonyPatches int        `json:"harmony_patches"`
	HarmonyTargets int        `json:"harmony_targets"`
	SlowestDLLs    []CheckDLL `json:"slowest_dlls,omitempty"`
}

// CheckOp is one of the slowest patch operations.
type CheckOp struct {
	Us      int64  `json:"us"` // microseconds
	Pkg     string `json:"pkg"`
	WS      string `json:"ws,omitempty"`
	Class   string `json:"class"`
	XPath   string `json:"xpath,omitempty"`
	File    string `json:"file"`
	TooSlow bool   `json:"too_slow,omitempty"`
	// InnerUs: the part of Us spent in nested operations; Ops: operations run, this one
	// included; SlowXPath: the nested XPath whose single evaluation took longest (SlowUs)
	InnerUs   int64  `json:"inner_us,omitempty"`
	Ops       int    `json:"ops,omitempty"`
	SlowXPath string `json:"slow_xpath,omitempty"`
	SlowUs    int64  `json:"slow_us,omitempty"`
}

// CheckDLL is one of the slowest DLLs of the Harmony layer.
type CheckDLL struct {
	Us     int64  `json:"us"`
	Pkg    string `json:"pkg"`
	WS     string `json:"ws,omitempty"`
	File   string `json:"file"`
	Cached bool   `json:"cached,omitempty"`
}

// checkReport builds the report of a finished analysis; ws maps an instance to its
// Workshop id.
func checkReport(row int64, s analyze.Stats, ws func(string) string) CheckReport {
	r := CheckReport{Row: row, ModsRead: s.InstalledMods - s.CachedMods, ModsCached: s.CachedMods,
		PeakHeapMB: s.PeakHeapMB, Ops: s.TopOps, Nodes: s.Nodes, TooSlow: s.SlowOps,
		PatchParseMs: s.PatchParseMs, PatchSimMs: s.PatchSimMs, DLLs: s.Assemblies, DLLsCached: s.DLLsCached,
		HarmonyPatches: s.HarmonyPatches, HarmonyTargets: s.HarmonyTargets, Defs: checkDefs(&s.DefTimes)}
	for _, o := range s.SlowestOps {
		r.SlowestOps = append(r.SlowestOps, CheckOp{Us: o.Dur.Microseconds(), Pkg: o.Pkg, WS: ws(o.Instance),
			Class: o.Class, XPath: o.XPath, File: slashed(o.File), TooSlow: o.TooSlow,
			InnerUs: o.Inner.Microseconds(), Ops: o.Ops, SlowXPath: o.SlowXPath, SlowUs: o.SlowDur.Microseconds()})
	}
	for _, d := range s.SlowestDLLs {
		r.SlowestDLLs = append(r.SlowestDLLs, CheckDLL{Us: d.Dur.Microseconds(), Pkg: d.Pkg, WS: ws(d.Instance),
			File: slashed(d.File), Cached: d.Cached})
	}
	return r
}

// checkDefs is the Def phase's times in milliseconds. Other takes the steps' rounding too,
// so they add up to Ms.
func checkDefs(t *analyze.DefTimes) *feedback.TimingDefs {
	ms := time.Duration.Milliseconds
	s := feedback.TimingDefSteps{Folders: ms(t.Folders), DLLs: ms(t.DLLs), List: ms(t.List), Files: ms(t.Files),
		Waited: ms(t.Waited), Cached: ms(t.Cached), DisabledList: ms(t.DisabledList), DisabledFiles: ms(t.DisabledFiles)}
	// the disabled Mods' steps run beside the later phases: only Waited is in Total
	s.Other = ms(t.Total) - s.Folders - s.DLLs - s.List - s.Files - s.Waited
	d := &feedback.TimingDefs{Ms: ms(t.Total), Steps: s, Lookups: t.Lookups, Enabled: checkFiles(&t.Enabled)}
	if t.CPU != nil {
		d.CPUMs = msSince(*t.CPU, 0)
	}
	if t.Disabled != nil {
		f := checkFiles(t.Disabled)
		d.Disabled = &f
	}
	return d
}

func checkFiles(t *analyze.FileTimes) feedback.TimingFiles {
	ms := time.Duration.Milliseconds
	return feedback.TimingFiles{Dirs: t.Dirs, Files: t.Files, Packed: t.Packed, Failed: t.Failed, Bytes: t.Bytes,
		WaitMs: ms(t.Wait), BuildMs: ms(t.Build), SumOpenMs: ms(t.Open), SumReadMs: ms(t.Read), SumParseMs: ms(t.Parse),
		LongestMs: ms(t.Longest), LongestBytes: t.LongestBytes, Over100Ms: t.Slow, Over1s: t.Stalled}
}

// checkSave is the save's times, wal the checkpoint after it.
func checkSave(t *store.SaveTimes, wal time.Duration) *feedback.TimingSave {
	ms := time.Duration.Milliseconds
	return &feedback.TimingSave{WriteMs: ms(t.Write), LockMs: ms(t.Lock), PauseMs: ms(t.Pause), CleanMs: ms(t.Clean), WALMs: ms(wal)}
}

func slashed(p string) string { return strings.ReplaceAll(p, `\`, "/") }

func (a *App) saveCheckReport(r CheckReport) {
	b, err := json.Marshal(r)
	if err == nil {
		err = a.Store.SetMeta(checkReportMeta, string(b))
	}
	if err != nil {
		log.Printf("check report: %v", err)
	}
}

// CheckReportOf is the report written with the check row id, if it is the newest.
func (a *App) CheckReportOf(row int64) (CheckReport, bool) {
	var r CheckReport
	if a.Store == nil || json.Unmarshal([]byte(a.Store.Meta(checkReportMeta)), &r) != nil || r.Row != row || row == 0 {
		return CheckReport{}, false
	}
	return r, true
}

// gcCPU is the garbage collector's CPU time in this process so far, without what it marked
// on processors that had nothing else to do: that time is free, and up to 1.2.1 it made
// checks that only waited look busy (#34: 33 s of it in a check that used 0.05 s of CPU).
func gcCPU() time.Duration {
	s := []metrics.Sample{{Name: "/cpu/classes/gc/total:cpu-seconds"}, {Name: "/cpu/classes/gc/mark/idle:cpu-seconds"}}
	metrics.Read(s)
	if s[0].Value.Kind() != metrics.KindFloat64 || s[1].Value.Kind() != metrics.KindFloat64 {
		return 0
	}
	return time.Duration((s[0].Value.Float64() - s[1].Value.Float64()) * float64(time.Second))
}

// gcMs is the garbage collector's time during a check: the runtime estimates it, so it is
// at most the CPU time the process used, where that is known.
func gcMs(gc time.Duration, cpuMs *int64) int64 {
	ms := max(0, gc.Milliseconds())
	if cpuMs != nil {
		ms = min(ms, *cpuMs)
	}
	return ms
}

// CheckClock is when a check's child process started and exited as the window or the
// terminal saw it, and what they did after it (the report's spawn, boot, exit and later
// phases, 16 §2.14). A check run in the same process (App.AnalyzeRunner) has no Started.
type CheckClock struct {
	Began, Started, Exited time.Time
	First                  bool // the first check since this process started
	// After: what the caller did between Exited and the report, in order (Lap)
	After []CheckPhase
	last  time.Time
	// SleptMs: how long the computer slept between Started and Exited (nil: not known)
	SleptMs *int64
	slept0  *time.Duration
}

func (c *CheckClock) watchSleep() {
	if s, ok := slept(); ok {
		c.slept0 = &s
	}
}

func (c *CheckClock) sleepEnded() {
	if s, ok := slept(); ok && c.slept0 != nil {
		c.SleptMs = msSince(s, *c.slept0)
	}
}

// SleptOutside is how long the computer slept while the check's process ran but its row
// (row: CheckReport.SleptMs) was not open: while it started or ended. nil: not known.
func (c *CheckClock) SleptOutside(row *int64) *int64 {
	if c == nil || c.SleptMs == nil || row == nil {
		return nil
	}
	ms := max(0, *c.SleptMs-*row)
	return &ms
}

var checksBegun atomic.Int32

// NewCheckClock starts the clock of a check that begins now.
func NewCheckClock() *CheckClock {
	return &CheckClock{Began: time.Now(), First: checksBegun.Add(1) == 1}
}

// Lap records name as the time since Exited or the previous Lap. Nil-safe; it does nothing
// before the child exited.
func (c *CheckClock) Lap(name string) {
	if c == nil || c.Exited.IsZero() {
		return
	}
	now := time.Now()
	from := c.last
	if from.IsZero() {
		from = c.Exited
	}
	c.After = append(c.After, CheckPhase{Name: name, Ms: max(0, now.Sub(from).Milliseconds())})
	c.last = now
}
