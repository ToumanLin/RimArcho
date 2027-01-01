package view

import (
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/logs"
)

// PagePerf is Diagnostics › Game performance (16 §2.4.1): the newest lag analysis of the
// Game Config (19 §10) in full, as charts with a few plain conclusions on top. It reads only
// what the analysis already keeps: Archo Monitor's perf record and the test run's report.
const PagePerf = "performance"

// PerfReport is the page. Lag is the rail card's view (support, the Analyse confirmation,
// a running analysis); the rest is empty until an analysis is kept.
type PerfReport struct {
	Lag *LagView `json:"lag"`
	// Save: the save Analyse would load (Needs.LagSave); "" none yet.
	Save string `json:"save,omitempty"`
	// Verdict: the speed at 3x in one word ("ok", "warn", "bad"; "info" when its target
	// is unknown), for the heading's mark.
	Verdict     string           `json:"verdict,omitempty"`
	Conclusions []PerfConclusion `json:"conclusions,omitempty"`
	Stages      []PerfStageView  `json:"stages,omitempty"`
	// Split: where the sampled main-thread time went, in order (Mods, the game, shared
	// code, not timed); shares add up to 1. Empty without method timing.
	Split []PerfPart `json:"split,omitempty"`
	// Mods: the timed Mods, costliest first (at most PerfModsShown); Others the rest of
	// ModCount, with OthersShare their share together.
	Mods        []PerfModRow `json:"mods,omitempty"`
	ModCount    int          `json:"modCount,omitempty"`
	Others      int          `json:"others,omitempty"`
	OthersShare float64      `json:"othersShare,omitempty"`
	// Facts: the analysis itself (Mods in the list, methods timed, load time, peak memory).
	Facts []LagFact `json:"facts,omitempty"`
	// Steam: the Mods that asked for Steam in vain (LagView.Steam).
	Steam    string `json:"steam,omitempty"`
	SteamTip string `json:"steamTip,omitempty"`
	// Incomplete: why Monitor stopped before every stage ("" complete).
	Incomplete string `json:"incomplete,omitempty"`
	// Prev: the analysis before this one, for the speed tiles' earlier mark.
	Prev *PerfPrev `json:"prev,omitempty"`
	// Load: the analysis game's load to the menu (record v3; nil before).
	Load *PerfLoadView `json:"load,omitempty"`
}

// PerfLoadView is the load to the main menu: Parts split it (before Monitor could time
// anything, reading XML, XML patches, Defs, static constructors, the rest), shares of
// MenuMs; Mods the costliest Mods' own share, of ModCount timed.
type PerfLoadView struct {
	MenuMs   float64       `json:"menuMs"`
	Text     string        `json:"text"`
	Parts    []PerfPart    `json:"parts"`
	Mods     []PerfLoadRow `json:"mods,omitempty"`
	ModCount int           `json:"modCount"`
	Others   int           `json:"others,omitempty"`
}

// PerfLoadRow is one Mod's share of the load: Ms and Share of the whole, Parts its own
// time as fractions (xml, patches, defs, static, class).
type PerfLoadRow struct {
	Name  string     `json:"name"`
	ID    string     `json:"id"`
	Ms    float64    `json:"ms"`
	Share float64    `json:"share"`
	Parts [5]float64 `json:"parts"`
	Text  string     `json:"text"`
	Tip   string     `json:"tip"`
}

// PerfConclusion is one plain sentence at the top: Level is ok, warn, bad or info; Of names
// the chart it sums up (speed, frames, mods, change), which the page links it to.
type PerfConclusion struct {
	Level string `json:"level"`
	Text  string `json:"text"`
	Of    string `json:"of"`
}

// PerfStageView is one sampled speed: Key paused, 1x or 3x; Target its full ticks per
// second (0 paused: no ticks, or unknown: perfTarget, and Level is then info); Frac TPS of
// Target, or FPS of 60 when paused.
type PerfStageView struct {
	Key    string  `json:"key"`
	Label  string  `json:"label"`
	FPS    float64 `json:"fps"`
	TPS    float64 `json:"tps"`
	Target float64 `json:"target"`
	Frac   float64 `json:"frac"`
	Level  string  `json:"level"`
	MeanMs float64 `json:"meanMs"`
	P50Ms  float64 `json:"p50Ms"`
	P95Ms  float64 `json:"p95Ms"`
	P99Ms  float64 `json:"p99Ms"`
	MaxMs  float64 `json:"maxMs"`
	Frames int     `json:"frames"`
	Tip    string  `json:"tip"`
	// Hitches and GC (record v2; HasGC false before): frames over 50 ms, how many of them
	// were mostly a GC pause, the collections, the pause time and the longest pause.
	HasGC     bool    `json:"hasGC,omitempty"`
	Hitches   int     `json:"hitches,omitempty"`
	GCHitches int     `json:"gcHitches,omitempty"`
	GCCount   int     `json:"gcCount,omitempty"`
	GCFull    int     `json:"gcFull,omitempty"`
	GCPauseMs float64 `json:"gcPauseMs,omitempty"`
	GCMaxMs   float64 `json:"gcMaxMs,omitempty"`
	AllocMBps float64 `json:"allocMBps,omitempty"`
	HitchTip  string  `json:"hitchTip,omitempty"`
	// History (record v3): the frame times in order, each the slowest of HistoryStep
	// frames; HistoryTip says so in a sentence.
	History     []float64 `json:"history,omitempty"`
	HistoryStep int       `json:"historyStep,omitempty"`
	HistoryTip  string    `json:"historyTip,omitempty"`
}

// PerfPart is one part of the main-thread time: Key mods, game, shared or untimed.
type PerfPart struct {
	Key   string  `json:"key"`
	Label string  `json:"label"`
	Share float64 `json:"share"`
	Tip   string  `json:"tip"`
}

// PerfModRow is one timed Mod: its share of the main-thread time, the part of that in its
// Harmony patches (0..1 of its own), its calls and the time of one call.
type PerfModRow struct {
	Name      string  `json:"name"`
	ID        string  `json:"id"`
	Share     float64 `json:"share"`
	Ms        float64 `json:"ms"`
	PatchPart float64 `json:"patchPart"`
	Calls     int64   `json:"calls"`
	Methods   int     `json:"methods"`
	PerCallUs float64 `json:"perCallUs"`
	Top       string  `json:"top,omitempty"`
	Tip       string  `json:"tip"`
	// Spikes (record v2): frames in which one of its methods ran over 1 ms and 5 times its
	// usual; MaxMs its slowest run in one frame. HasSpikes false before v2.
	HasSpikes bool    `json:"hasSpikes,omitempty"`
	Spikes    int     `json:"spikes,omitempty"`
	MaxMs     float64 `json:"maxMs,omitempty"`
}

// PerfPrev is the analysis before the newest: when, and its speeds by stage key.
type PerfPrev struct {
	When string             `json:"when"`
	TPS  map[string]float64 `json:"tps"`
	// target: each speed's target then (perfTarget; 0 unknown).
	target map[string]float64
}

// PerfModsShown is how many of the costliest Mods the page names, besides any that spike
// perfSpiky times or more; the rest are one row.
const PerfModsShown = 12

// Levels a speed or a frame time is judged by (16 §2.4.1): speed 3 at 90% of its target
// (perfTarget) or more is full speed, under 60% held back; a 1x stage whose slowest frame in a
// hundred takes over 50 ms (three frames at 60 fps) stutters visibly; a Mod at 10% or more
// of the main thread stands out, under 5% none does.
const (
	perfFullSpeed  = 0.9
	perfHeldBack   = 0.6
	perfStutterMs  = 50
	perfSmoothMs   = 20
	perfModStands  = 0.10
	perfModNoneOut = 0.05
	perfChange     = 0.10
	// perfSpiky: a Mod with this many spikes in the deep stages is named.
	perfSpiky = 3
)

var perfStageKeys = map[string]string{"Paused": "paused", "Normal": "1x", "Superfast": "3x"}

// perfUsual is the game's own ticks per second at the sampled speeds (1x and 6x of 60).
var perfUsual = map[string]float64{"Normal": 60, "Superfast": 360}

// speedMods are the Mods known to change how fast the game's speeds run (GitHub #111). They
// matter only for a record without its target.
var speedMods = map[string]bool{"sarg.smartspeed": true}

// speedMod is the name of a Mod in st's list that changes the game's speeds ("" none).
func speedMod(st *app.LoadoutState) string {
	for _, e := range st.List {
		if m := st.Ix.ByID[e.Instance]; m != nil && speedMods[strings.TrimSuffix(strings.ToLower(m.PackageID), "_steam")] {
			return m.DisplayName()
		}
	}
	return ""
}

// perfTarget is the ticks per second s is judged against: what the game aimed at (record
// v4), else the game's own rate; 0 when that is not recorded and mod, a Mod in the list,
// changes it. The game itself doubles speed 3 while nothing happens (everyone asleep): that
// is a bonus, so without such a Mod no more than the usual rate is asked.
func perfTarget(s logs.PerfStage, mod string) float64 {
	switch {
	case s.Target > 0 && mod == "":
		return math.Min(s.Target, perfUsual[s.Speed])
	case s.Target > 0:
		return s.Target
	case mod != "":
		return 0
	}
	return perfUsual[s.Speed]
}

// PerfReportOf builds the page for st's Game Config from lag (its rail card) and the newest
// analysis kept; save is the save Analyse would load.
func PerfReportOf(a *app.App, st *app.LoadoutState, lag *LagView, save string) *PerfReport {
	r := &PerfReport{}
	if lag != nil && lag.Supported && lag.Has {
		envID := st.Ix.Env.ID
		if last := a.LastLag(envID); last != nil && last.Perf != nil {
			r = perfRunView(a, last, a.PrevLag(envID), lagNames(st), speedMod(st))
		}
	}
	r.Lag, r.Save = lag, save
	return r
}

// perfRunView is one analysis as the page's charts and conclusions; prev is the one before it
// (nil none), names the Mods' by packageId, mod the Mod that changes the game's speeds.
func perfRunView(a *app.App, last, prev *app.LagResult, names map[string]string, mod string) *PerfReport {
	r := &PerfReport{}
	p := last.Perf
	if !p.Complete {
		r.Incomplete = perfStopped(p.Reason)
	}
	r.Steam, r.SteamTip = lagSteamText(last.SteamRefused)
	r.Stages = perfStages(p.Stages, mod)
	if prev != nil && prev.Perf != nil {
		pv := &PerfPrev{When: ShortDate(prev.At), TPS: map[string]float64{}, target: map[string]float64{}}
		for _, s := range prev.Perf.Stages {
			if k := perfStageKeys[s.Speed]; k != "" {
				pv.TPS[k], pv.target[k] = s.TPS, perfTarget(s, mod)
			}
		}
		r.Prev = pv
	}
	if c := p.Cost; c != nil && c.TotalMs > 0 {
		r.Split = perfSplit(c)
		r.ModCount = c.ModCount
		shown := 0.0
		for i, m := range c.Mods {
			// the costliest, then any Mod that spikes often however little time it takes
			if i >= PerfModsShown && m.Spikes < perfSpiky {
				continue
			}
			r.Mods = append(r.Mods, perfModRow(m, names, p.V >= 2))
			shown += m.Share
		}
		r.Others = c.ModCount - len(r.Mods)
		if r.Others > 0 {
			r.OthersShare = math.Max(0, c.ModsMs/c.TotalMs-shown)
		}
	}
	if p.Load != nil && p.Load.MenuMs > 0 {
		r.Load = perfLoad(p.Load, names)
	}
	r.Facts = perfFacts(last, p)
	r.Conclusions, r.Verdict = perfConclusions(r, p, mod)
	return r
}

var perfStuck = regexp.MustCompile(`^stuck waiting for .+ (\d+) s after the map loaded$`)

// perfStopped says why an analysis ended before every speed was measured, from the reason
// Monitor's record gives in English (monitor/src/Perf.cs End).
func perfStopped(reason string) string {
	if m := perfStuck.FindStringSubmatch(reason); m != nil {
		return Tf("The game was still not ready %s s after the save loaded", m[1])
	}
	if kind, ok := strings.CutPrefix(reason, "analysis failed: "); ok {
		return Tf("Archo Monitor's analysis failed (%s)", kind)
	}
	switch reason {
	case "no save to load":
		return T("There was no save to load")
	case "load failed":
		return T("The save did not load")
	}
	return T("Archo Monitor stopped before every speed was measured")
}

func perfStages(stages []logs.PerfStage, mod string) []PerfStageView {
	var out []PerfStageView
	for _, s := range stages {
		k := perfStageKeys[s.Speed]
		if k == "" {
			continue
		}
		v := PerfStageView{Key: k, FPS: s.FPS, TPS: s.TPS, MeanMs: s.MeanMs, P50Ms: s.P50Ms, P95Ms: s.P95Ms, P99Ms: s.P99Ms, MaxMs: s.MaxMs, Frames: s.Frames}
		switch k {
		case "paused":
			v.Label, v.Frac = T("Paused"), math.Min(1, s.FPS/60)
			v.Tip = Tf("Paused: %s frames per second", perfNum(s.FPS))
		case "1x":
			v.Label, v.Target = T("Speed 1"), perfTarget(s, mod)
		case "3x":
			v.Label, v.Target = T("Speed 3"), perfTarget(s, mod)
		}
		unknown := k != "paused" && v.Target == 0
		if v.Target > 0 {
			v.Frac = math.Min(1, s.TPS/v.Target)
			v.Tip = Tf("%s: %s of %s ticks per second, %s frames per second", v.Label, perfNum(s.TPS), perfNum(v.Target), perfNum(s.FPS))
		}
		v.Level = speedLevel(v.Frac)
		if unknown {
			v.Level = "info"
			v.Tip = joinFacts(Tf("%s: %s ticks per second", v.Label, perfNum(s.TPS)), Tf("%d frames per second", int(math.Round(s.FPS))))
		}
		if g := s.GC; g != nil {
			v.HasGC, v.Hitches, v.GCHitches, v.GCCount, v.GCFull, v.GCPauseMs, v.GCMaxMs, v.AllocMBps = true, s.Hitches, g.Hitches, g.Count, g.Gen2, g.PauseMs, g.MaxPauseMs, g.AllocMBps
			v.HitchTip = strings.Join([]string{
				Tf("%s: %d frames over 50 ms, %d of them mostly a GC pause", v.Label, s.Hitches, g.Hitches),
				Tf("%d garbage collections (%d full), %s ms of pauses, the longest %s ms", g.Count, g.Gen2, perfMs(g.PauseMs), perfMs(g.MaxPauseMs)),
				Tf("%s MB allocated per second", perfNum(g.AllocMBps)),
			}, "\n")
		}
		if len(s.History) > 0 {
			slow := 0
			for _, x := range s.History {
				if x > perfStutterMs {
					slow++
				}
			}
			v.History, v.HistoryStep = s.History, max(1, s.HistoryStep)
			v.HistoryTip = Tf("%s: %s seconds, each bar the slowest of %d frames; %d bars over 50 ms", v.Label, perfNum(s.Seconds), v.HistoryStep, slow)
		}
		v.Tip = joinFacts(v.Tip, Tf("Half the frames took %s ms or less, 1 in 100 over %s ms, the slowest %s ms", perfMs(s.P50Ms), perfMs(s.P99Ms), perfMs(s.MaxMs)))
		out = append(out, v)
	}
	return out
}

func speedLevel(frac float64) string {
	switch {
	case frac >= perfFullSpeed:
		return "ok"
	case frac >= perfHeldBack:
		return "warn"
	}
	return "bad"
}

func perfSplit(c *logs.PerfCost) []PerfPart {
	untimed := math.Max(0, c.TotalMs-c.MeasuredMs)
	parts := []PerfPart{
		{Key: "mods", Label: T("Mods"), Share: c.ModsMs / c.TotalMs, Tip: Tf("%d Mods' own code and Harmony patches", c.ModCount)},
		{Key: "game", Label: T("The game"), Share: c.GameMs / c.TotalMs, Tip: T("The game's own methods that were timed")},
		{Key: "shared", Label: T("Shared"), Share: c.UnattributedMs / c.TotalMs, Tip: T("Code several Mods share, or no single Mod owns")},
		{Key: "untimed", Label: T("Not timed"), Share: untimed / c.TotalMs, Tip: T("The engine, drawing and everything no method timing covers")},
	}
	for i := range parts {
		parts[i].Tip = joinFacts(parts[i].Label+" "+pctText(parts[i].Share), parts[i].Tip)
	}
	return parts
}

func perfModRow(m logs.PerfModCost, names map[string]string, v2 bool) PerfModRow {
	n := names[strings.ToLower(m.ID)]
	if n == "" {
		n = m.ID
	}
	row := PerfModRow{Name: n, ID: m.ID, Share: m.Share, Ms: m.Ms, Calls: m.Calls, Methods: m.Methods, Top: m.Top, HasSpikes: v2, Spikes: m.Spikes, MaxMs: m.MaxMs}
	if m.Ms > 0 {
		row.PatchPart = math.Min(1, m.PatchMs/m.Ms)
	}
	if m.Calls > 0 {
		row.PerCallUs = m.Ms * 1000 / float64(m.Calls)
	}
	tip := []string{Tf("%s: %s of the main thread's time", n, pctText(m.Share)), Tf("%s in its Harmony patches, %s in its own methods", pctText(row.PatchPart), pctText(1-row.PatchPart))}
	if m.Calls > 0 {
		tip = append(tip, Tf("%s calls in %d methods, %s µs each", perfCount(m.Calls), m.Methods, perfNum(row.PerCallUs)))
	}
	if m.Top != "" {
		tip = append(tip, Tf("Costliest: %s", m.Top))
	}
	if m.Spikes > 0 {
		tip = append(tip, Tf("%d spikes, the slowest run %s ms, most in %s", m.Spikes, perfMs(m.MaxMs), m.SpikeTop))
	}
	row.Tip = strings.Join(tip, "\n")
	return row
}

// perfLoadPart sorts a load step, by the label the game gives it for its DeepProfiler, into
// a part of the load bar; "" for the rest.
func perfLoadPart(label string) string {
	switch {
	case label == "LoadModXML()" || label == "CombineIntoUnifiedXML()" || label == "XmlInheritance.Clear()":
		return "xml"
	case strings.Contains(label, "Patches()"):
		return "patches"
	case label == "Static constructor calls":
		return "static"
	case label == "Loading mod classes":
		return "classes"
	case strings.HasPrefix(label, "Atlas baking") || label == "Reload textures":
		return "atlas"
	case label == "ParseAndProcessXML()" || strings.Contains(label, "Def") || strings.Contains(label, "esolve") || strings.Contains(label, "hash"):
		return "defs"
	}
	return ""
}

func perfLoad(l *logs.PerfLoad, names map[string]string) *PerfLoadView {
	v := &PerfLoadView{MenuMs: l.MenuMs, ModCount: l.ModCount, Text: DurText(secondsDur(l.MenuMs / 1000))}
	by := map[string]float64{}
	var other []logs.PerfLoadStep
	timed := 0.0
	for _, st := range l.Steps {
		timed += st.Ms
		if k := perfLoadPart(st.Step); k != "" {
			by[k] += st.Ms
		} else {
			other = append(other, st)
		}
	}
	before := math.Max(0, l.BeforeMs)
	rest := math.Max(0, l.MenuMs-before-timed) + func() (t float64) {
		for _, o := range other {
			t += o.Ms
		}
		return
	}()
	sort.SliceStable(other, func(i, j int) bool { return other[i].Ms > other[j].Ms })
	restTip := []string{T("The game's other steps")}
	for i, o := range other {
		if i == 3 || o.Ms < 1000 {
			break
		}
		restTip = append(restTip, o.Step+" "+DurText(secondsDur(o.Ms/1000)))
	}
	for _, p := range []struct {
		key, label, tip string
		ms              float64
	}{
		{"before", T("Engine and content"), T("Starting the engine and loading the Mods' code, textures and sounds, before anything could be timed"), before},
		{"xml", T("Reading XML"), T("Reading every Mod's Def files"), by["xml"]},
		{"patches", T("XML patches"), T("Applying the Mods' XML patches"), by["patches"]},
		{"defs", T("Defs"), T("Turning the XML into Defs and linking them"), by["defs"]},
		{"classes", T("Mod classes"), T("Making each Mod's main class, which also reads its settings"), by["classes"]},
		{"static", T("Static constructors"), T("The code Mods run once at startup"), by["static"]},
		{"atlas", T("Textures"), T("Reloading textures and packing them into atlases"), by["atlas"]},
		{"rest", T("The rest"), strings.Join(restTip, "\n"), rest},
	} {
		if p.ms <= 0 {
			continue
		}
		share := p.ms / l.MenuMs
		v.Parts = append(v.Parts, PerfPart{Key: p.key, Label: p.label, Share: share, Tip: joinFacts(p.label+" "+DurText(secondsDur(p.ms/1000))+" · "+pctText(share), p.tip)})
	}
	labels := []string{T("Reading XML"), T("XML patches"), T("Defs"), T("Static constructors"), T("Mod classes")}
	for i, m := range l.Mods {
		if i >= PerfModsShown {
			break
		}
		n := names[strings.ToLower(m.ID)]
		if n == "" {
			n = m.ID
		}
		row := PerfLoadRow{Name: n, ID: m.ID, Ms: m.Ms, Share: m.Share, Text: DurText(secondsDur(m.Ms / 1000))}
		if m.Ms < 1000 {
			row.Text = perfMs(m.Ms) + " ms"
		}
		tip := []string{Tf("%s: %s of the load, %s", n, pctText(m.Share), row.Text)}
		for j, ms := range []float64{m.XMLMs, m.PatchMs, m.DefsMs, m.StaticMs, m.ClassMs} {
			if m.Ms > 0 {
				row.Parts[j] = ms / m.Ms
			}
			if ms > 0 {
				tip = append(tip, labels[j]+" "+perfMs(ms)+" ms")
			}
		}
		row.Tip = strings.Join(tip, "\n")
		v.Mods = append(v.Mods, row)
	}
	v.Others = max(0, l.ModCount-len(v.Mods))
	return v
}

func perfFacts(last *app.LagResult, p *logs.PerfRecord) []LagFact {
	facts := []LagFact{{T("Save file"), last.Save}}
	if p.Mods > 0 {
		facts = append(facts, LagFact{T("Mods"), perfCount(int64(p.Mods))})
	}
	if p.Instrumented > 0 {
		facts = append(facts, LagFact{T("Methods timed"), perfCount(int64(p.Instrumented))})
	}
	if last.LoadSeconds > 0 {
		facts = append(facts, LagFact{T("Loading"), DurText(secondsDur(last.LoadSeconds))})
	}
	if last.PeakMemoryMB > 0 {
		facts = append(facts, LagFact{T("Peak memory"), SizeText(last.PeakMemoryMB << 20)})
	}
	return facts
}

// perfConclusions are the page's few sentences, the most telling first, and the speed
// verdict at 3x. mod: the Mod that changes the game's speeds ("" none), named when a target
// is unknown.
func perfConclusions(r *PerfReport, p *logs.PerfRecord, mod string) ([]PerfConclusion, string) {
	var out []PerfConclusion
	verdict := ""
	stage := func(k string) *PerfStageView {
		for i := range r.Stages {
			if r.Stages[i].Key == k {
				return &r.Stages[i]
			}
		}
		return nil
	}
	if s := stage("3x"); s != nil {
		verdict = s.Level
		pct, target := pctText(s.Frac), perfNum(s.Target)
		switch s.Level {
		case "info":
			out = append(out, PerfConclusion{"info", Tf("Speed 3 ran at %s ticks per second. %s changes the game's speeds and this analysis did not record its target: analyse again with the current Archo Monitor", perfNum(s.TPS), mod), "speed"})
		case "ok":
			out = append(out, PerfConclusion{"ok", Tf("Speed 3 runs at full speed: %s of %s ticks per second", perfNum(s.TPS), target), "speed"})
		case "warn":
			out = append(out, PerfConclusion{"warn", Tf("Speed 3 reaches %s of full speed: %s of %s ticks per second", pct, perfNum(s.TPS), target), "speed"})
		default:
			out = append(out, PerfConclusion{"bad", Tf("Speed 3 is held back to %s of full speed: %s of %s ticks per second", pct, perfNum(s.TPS), target), "speed"})
		}
	}
	if s := stage("1x"); s != nil {
		switch {
		case s.Level != "info" && s.Frac < perfFullSpeed:
			out = append(out, PerfConclusion{"bad", Tf("Even speed 1 runs slow: %s of %s ticks per second", perfNum(s.TPS), perfNum(s.Target)), "speed"})
		case s.P99Ms > perfStutterMs:
			out = append(out, PerfConclusion{"warn", Tf("Speed 1 stutters: 1 frame in 100 takes over %s ms", perfMs(s.P99Ms)), "frames"})
		case s.P95Ms <= perfSmoothMs:
			out = append(out, PerfConclusion{"ok", T("Frames are smooth at speed 1"), "frames"})
		}
	}
	switch {
	case !p.Deep:
		out = append(out, PerfConclusion{"info", T("No Mod timed in this analysis"), "mods"})
	case len(r.Mods) > 0 && r.Mods[0].Share >= perfModStands:
		m := r.Mods[0]
		out = append(out, PerfConclusion{"warn", Tf("%s takes %s of the main thread's time", m.Name, pctText(m.Share)), "mods"})
	case len(r.Mods) > 0 && r.Mods[0].Share < perfModNoneOut:
		out = append(out, PerfConclusion{"ok", Tf("No Mod stands out: the costliest takes %s", pctText(r.Mods[0].Share)), "mods"})
	case len(r.Split) > 0:
		out = append(out, PerfConclusion{"info", Tf("Mods take %s of the main thread's time together", pctText(r.Split[0].Share)), "mods"})
	}
	// record v2: hitches that were mostly GC pauses, at the speed players feel first
	for _, k := range []string{"1x", "3x"} {
		if s := stage(k); s != nil && s.HasGC && s.GCHitches > 0 {
			out = append(out, PerfConclusion{"warn", Tf("%s: %d of %d hitches were garbage collection pauses, the longest %s ms", s.Label, s.GCHitches, s.Hitches, perfMs(s.GCMaxMs)), "gc"})
			break
		}
	}
	if spiky := perfSpikiest(r.Mods); spiky != nil {
		out = append(out, PerfConclusion{"warn", Tf("%s spikes %d times, its slowest run %s ms", spiky.Name, spiky.Spikes, perfMs(spiky.MaxMs)), "mods"})
	}
	// record v3: a Mod that takes a tenth of the load or more; the game's own content is no Mod
	mods := []PerfLoadRow(nil)
	if r.Load != nil {
		mods = slices.DeleteFunc(slices.Clone(r.Load.Mods), func(m PerfLoadRow) bool { return officialPkg(m.ID) })
	}
	if len(mods) > 0 && mods[0].Share >= perfModStands {
		m := mods[0]
		out = append(out, PerfConclusion{"warn", Tf("%s takes %s of loading: %s", m.Name, pctText(m.Share), m.Text), "load"})
	}
	if r.Prev != nil {
		// only against the same target: a changed speed setting is no change of performance
		if s := stage("3x"); s != nil && r.Prev.TPS["3x"] > 0 && math.Abs(s.Target-r.Prev.target["3x"]) <= perfChange*s.Target {
			d := s.TPS/r.Prev.TPS["3x"] - 1
			if d >= perfChange {
				out = append(out, PerfConclusion{"info", Tf("Speed 3 is %s faster than on %s", pctText(d), r.Prev.When), "change"})
			} else if d <= -perfChange {
				out = append(out, PerfConclusion{"info", Tf("Speed 3 is %s slower than on %s", pctText(-d), r.Prev.When), "change"})
			}
		}
	}
	return out, verdict
}

// perfSpikiest is the Mod with the most spikes, when it has at least perfSpiky (nil none).
func perfSpikiest(mods []PerfModRow) *PerfModRow {
	var best *PerfModRow
	for i := range mods {
		if mods[i].Spikes >= perfSpiky && (best == nil || mods[i].Spikes > best.Spikes) {
			best = &mods[i]
		}
	}
	return best
}

// pctText is a share as the page writes it: whole percent from 10%, one decimal under.
func pctText(x float64) string {
	v := x * 100
	if v >= 10 || v == 0 {
		return strconv.Itoa(int(math.Round(v))) + "%"
	}
	return strings.TrimSuffix(strings.TrimSuffix(fmtFloat(v, 1), "0"), ".") + "%"
}

func perfNum(x float64) string {
	if x >= 10 {
		return strconv.Itoa(int(math.Round(x)))
	}
	return fmtFloat(x, 1)
}

func perfMs(x float64) string { return perfNum(x) }

// perfCount writes n with its thousands grouped by commas (1,556).
func perfCount(n int64) string {
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0 && s[i-1] != '-'; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func fmtFloat(x float64, prec int) string { return strconv.FormatFloat(x, 'f', prec, 64) }

func secondsDur(s float64) time.Duration {
	return time.Duration(s * float64(time.Second)).Round(time.Second)
}
