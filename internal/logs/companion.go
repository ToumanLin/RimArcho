package logs

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"regexp"
	"strings"
	"time"
)

// Companion logs (06 §7): one JSON object per line, written by an in-game companion mod —
// Archo Monitor's ArchoMonitor.log, or RimCrow Companion's RimCrow_Realtime.log (and its old
// name RMM_Realtime.log). Archo Monitor's format is a superset of RimCrow's, so one reader
// handles both.

const (
	// MonitorLog is Archo Monitor's file in the save data root; the previous run's is
	// MonitorPrevLog.
	MonitorLog     = "ArchoMonitor.log"
	MonitorPrevLog = "ArchoMonitor-prev.log"
	// companionMax bounds the entries kept per file; more only update existing ones.
	companionMax = 20000
)

// RimCrowLogs are RimCrow's companion names, newest first, for the current run and the
// previous one (read only, never renamed).
var RimCrowLogs = [2][]string{
	{"RimCrow_Realtime.log", "RMM_Realtime.log"},
	{"RimCrow_Realtime-prev.log", "RMM_Realtime-prev.log"},
}

// SessionRe finds Archo Monitor's marker in Player.log: "[Archo Monitor] 0.9.0 session
// 3f2a9c10ab12: D:\…\ArchoMonitor.log".
var SessionRe = regexp.MustCompile(`\[Archo Monitor\] (\S+) session ([0-9a-f]{12})(?::\s*(.*?))?\s*$`)

// MonitorSchema is the major schema of Archo Monitor's log this reader understands (19 §4).
// A Monitor that writes a higher one is newer than this RimArcho; weekly corpus data updates
// never change it.
const MonitorSchema = 1

// TooNewText is what a reader shows instead of the entries of a newer Monitor's log.
const TooNewText = "Monitor is newer than RimArcho. Update RimArcho."

// CompanionEntry is one distinct entry of a companion log, its lines merged.
type CompanionEntry struct {
	Phase    *Phase       `json:",omitempty"`
	Phases   []PhaseCount `json:",omitempty"`
	Key      string       // Archo Monitor's id, else level|normalised message
	Match    string       // Normalize(first message line): how clusters find it
	Level    string       // ERROR, WARNING, INFO
	Message  string       // as written, RimCrow's "[Mod, …] " prefix removed
	Details  string
	At       time.Time // the first line's time
	Count    int       // occurrences: the sum of count, or the highest total
	Mods     []string
	Roles    map[string]string
	Files    []string
	Refs     []string
	Inferred string
	Def      string
	Monitor  bool // written by Archo Monitor
}

// Companion is a companion log read so far.
type Companion struct {
	HasPhases bool
	Phases    []*Phase
	Segments  []*CompanionEntry // distinct entries within each phase, in file order
	phase     *Phase
	segments  map[string]*CompanionEntry
	Path      string
	Monitor   bool   // the file is Archo Monitor's (its first line is a session line)
	Session   string // Archo Monitor's session id
	Version   string // Archo Monitor's version
	Game      string // the game version the session line names
	Started   time.Time
	Ended     time.Time // the exit line's time: the game closed normally
	Full      bool      // the monitor stopped adding entries (32 MiB, 19 §4)
	// TooNew is the schema of an Archo Monitor log newer than MonitorSchema: its entries are
	// not read (19 §4), the reader says TooNewText instead.
	TooNew   int
	Settings []SettingsFile // the settings record written at the main menu
	BadLines int
	Entries  []*CompanionEntry

	by      map[string]*CompanionEntry
	byMatch map[string]*CompanionEntry
	off     int64
	pending []byte
	lines   int
}

// NewCompanion starts reading path from its beginning.
func NewCompanion(path string) *Companion {
	return &Companion{Path: path, by: map[string]*CompanionEntry{}, byMatch: map[string]*CompanionEntry{}, segments: map[string]*CompanionEntry{}}
}

// ReadCompanion reads a whole companion log.
func ReadCompanion(path string) (*Companion, error) {
	c := NewCompanion(path)
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 256<<20))
	if err != nil {
		return nil, err
	}
	c.Feed(b, true)
	return c, nil
}

type companionLine struct {
	Timestamp string `json:"timestamp"`
	Level     string `json:"level"`
	Message   string `json:"message"`
	Details   string `json:"details"`
	Count     *int   `json:"count"`
	Context   struct {
		RelatedModIDs []string          `json:"relatedModIds"`
		RelatedFiles  []string          `json:"relatedFiles"`
		InferredType  string            `json:"inferredType"`
		Roles         map[string]string `json:"roles"`
		Refs          []string          `json:"refs"`
		Def           string            `json:"def"`
		Session       string            `json:"session"`
		Version       string            `json:"version"`
		Game          string            `json:"game"`
		Phase         string            `json:"phase"`
		Save          string            `json:"save"`
		Settings      []SettingsFile    `json:"settings"`
		Window        *SettingsWindow   `json:"window"`
		HugsLib       []HugsLibPack     `json:"hugslib"`
		Memory        *MemorySample     `json:"memory"`
		Perf          *PerfRecord       `json:"perf"`
		PerfStep      *PerfStep         `json:"perfStep"`
		RecordStep    *RecordStep       `json:"recordStep"`
	} `json:"context"`
	Source string `json:"source"`
	Schema int    `json:"schema"`
	ID     string `json:"id"`
	Total  int    `json:"total"`
	Kind   string `json:"kind"`
}

// Feed adds bytes read from the file; a last line without a newline waits for the next call
// unless final is set. It returns the entries that appeared.
func (c *Companion) Feed(b []byte, final bool) []*CompanionEntry {
	c.pending = append(c.pending, b...)
	end := bytes.LastIndexByte(c.pending, '\n')
	var chunk []byte
	switch {
	case end >= 0:
		chunk = c.pending[:end+1]
	case final:
		chunk = c.pending
	default:
		return nil
	}
	var fresh []*CompanionEntry
	sc := bufio.NewScanner(bytes.NewReader(chunk))
	sc.Buffer(make([]byte, 64<<10), 16<<20)
	for sc.Scan() {
		if e := c.line(bytes.TrimSpace(sc.Bytes())); e != nil {
			fresh = append(fresh, e)
		}
	}
	if end >= 0 && !final {
		c.pending = append([]byte(nil), c.pending[end+1:]...)
	} else {
		c.pending = nil
	}
	return fresh
}

func (c *Companion) line(b []byte) *CompanionEntry {
	if len(b) == 0 {
		return nil
	}
	c.lines++
	if c.TooNew > 0 {
		return nil
	}
	var j companionLine
	if json.Unmarshal(b, &j) != nil || j.Message == "" && j.Kind == "" {
		c.BadLines++
		return nil
	}
	if j.Source == "archo-monitor" && j.Schema > MonitorSchema {
		c.TooNew, c.Monitor = j.Schema, true
		if j.Kind == "session" {
			c.Session, c.Version, c.Game = j.Context.Session, j.Context.Version, j.Context.Game
		}
		return nil
	}
	at, _ := time.ParseInLocation("2006-01-02 15:04:05.000", j.Timestamp, time.Local)
	switch j.Kind {
	case "session":
		if c.lines == 1 {
			c.Monitor, c.Session, c.Version, c.Game, c.Started = true, j.Context.Session, j.Context.Version, j.Context.Game, at
		}
		return nil
	case "exit":
		c.Ended = at
		return nil
	case "full":
		c.Full = true
		return nil
	case "settings":
		if j.Source == "archo-monitor" {
			c.Settings = j.Context.Settings
		}
		return nil
	case "settings-window", "hugslib", "memory", "perf", "perf-step", "record-step": // records (ReadMonitorRecords), not entries
		return nil
	case "phase":
		if j.Source == "archo-monitor" && ValidPhase(j.Context.Phase) {
			c.HasPhases = true
			c.phase = &Phase{Name: j.Context.Phase, Save: j.Context.Save, At: at, Index: len(c.Phases) + 1, Line: c.lines}
			c.Phases = append(c.Phases, c.phase)
		}
		return nil
	}
	if j.Source == "archo-monitor" {
		c.Monitor = true
	}
	level := strings.ToUpper(strings.TrimSpace(j.Level))
	msg := j.Message
	if j.Source != "archo-monitor" && len(j.Context.RelatedModIDs) > 0 && strings.HasPrefix(msg, "[") {
		// RimCrow prefixes the mods it found: "[Mod A, Mod B] message".
		if i := strings.Index(msg, "] "); i > 0 {
			msg = msg[i+2:]
		}
	}
	first := msg
	if i := strings.IndexByte(first, '\n'); i >= 0 {
		first = first[:i]
	}
	// A Monitor line names its entry by id: most lines are counts of a known entry, whose
	// match was taken from its first line.
	match, matched := "", false
	key := j.ID
	if key == "" || j.Source != "archo-monitor" {
		match, matched = Normalize(strings.TrimSpace(first)), true
		key = level + "|" + match
	}
	n := 1
	if j.Count != nil {
		n = *j.Count
	}
	// count belongs to this phase. total is session-wide and can recover missing
	// occurrences, whose phase is unknown; it must never be assigned to this phase.
	if n < 0 {
		n = 0
	}
	e := c.by[key]
	if e == nil {
		if len(c.Entries) >= companionMax {
			return nil
		}
		if !matched {
			match = Normalize(strings.TrimSpace(first))
		}
		e = &CompanionEntry{Key: key, Match: match, Level: level, Message: msg, Details: j.Details, At: at,
			Phase: c.phase,
			Mods:  lower(j.Context.RelatedModIDs), Roles: j.Context.Roles, Inferred: j.Context.InferredType, Def: j.Context.Def,
			Monitor: j.Source == "archo-monitor"}
		e.Files, e.Refs = splitFiles(j.Context.RelatedFiles)
		e.Refs = appendNew(e.Refs, j.Context.Refs...)
		c.by[key] = e
		if c.byMatch[match] == nil {
			c.byMatch[match] = e
		}
		c.Entries = append(c.Entries, e)
		e.Count = n
		if j.Total > e.Count {
			e.Count = j.Total
		}
		c.addSegment(e, n, at)
		return e
	}
	e.Count += n
	if j.Total > e.Count {
		e.Count = j.Total
	}
	c.addSegment(e, n, at)
	if e.Details == "" {
		e.Details = j.Details
	}
	f, r := splitFiles(j.Context.RelatedFiles)
	e.Files = appendNew(e.Files, f...)
	e.Refs = appendNew(e.Refs, append(r, j.Context.Refs...)...)
	for _, m := range lower(j.Context.RelatedModIDs) {
		e.Mods = appendNew(e.Mods, m)
	}
	return nil
}

func (c *Companion) addSegment(e *CompanionEntry, n int, at time.Time) {
	e.Phases = AddPhaseCount(e.Phases, c.phase, n)
	index := 0
	if c.phase != nil {
		index = c.phase.Index
	}
	key := e.Key + "@" + itoa(index)
	s := c.segments[key]
	if s == nil {
		if len(c.Segments) >= companionMax {
			return
		}
		copy := *e
		copy.Key, copy.Phase, copy.At, copy.Count, copy.Phases = key, c.phase, at, 0, nil
		s = &copy
		c.segments[key] = s
		c.Segments = append(c.Segments, s)
	}
	s.Count += n
}

// Lookup finds the entry of a log message (its first line, normalised).
func (c *Companion) Lookup(message string) *CompanionEntry { return c.LookupMemo(message, nil) }

// LookupMemo is Lookup normalising through m (nil: none kept).
func (c *Companion) LookupMemo(message string, m *ClusterMemo) *CompanionEntry {
	if c == nil {
		return nil
	}
	if i := strings.IndexByte(message, '\n'); i >= 0 {
		message = message[:i]
	}
	return c.byMatch[m.Normalize(strings.TrimSpace(message))]
}

// Poll reads what the file gained since the last call (live tracking, 06 §6). A file that
// got shorter started over (the game restarted): everything is forgotten.
func (c *Companion) Poll(maxRead int64) ([]*CompanionEntry, error) {
	fi, err := os.Stat(c.Path)
	if err != nil {
		return nil, nil
	}
	if fi.Size() < c.off {
		*c = *NewCompanion(c.Path)
	}
	if fi.Size() == c.off {
		return nil, nil
	}
	f, err := os.Open(c.Path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	n := min(fi.Size()-c.off, maxRead)
	buf := make([]byte, n)
	if _, err := f.ReadAt(buf, c.off); err != nil && err != io.EOF {
		return nil, err
	}
	c.off += n
	return c.Feed(buf, false), nil
}

// FirstSession reads the session id of an Archo Monitor log's first line ("" if it has none).
func FirstSession(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	r := bufio.NewReader(io.LimitReader(f, 64<<10))
	l, _ := r.ReadBytes('\n')
	var j companionLine
	if json.Unmarshal(bytes.TrimSpace(l), &j) != nil || j.Kind != "session" {
		return ""
	}
	return j.Context.Session
}

// NewerMonitorSchema is the schema of the Archo Monitor log at path when its first line is
// one written by a Monitor newer than this reader (19 §4), else 0: a log read as the main
// file (`archo log --file ArchoMonitor.log`) says TooNewText as the game log page does.
func NewerMonitorSchema(path string) int {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	l, _ := bufio.NewReader(io.LimitReader(f, 64<<10)).ReadBytes('\n')
	var j companionLine
	if json.Unmarshal(bytes.TrimSpace(l), &j) != nil || j.Source != "archo-monitor" || j.Schema <= MonitorSchema {
		return 0
	}
	return j.Schema
}

// SettingsFile is one Mod class's settings file as Archo Monitor recorded it when the main
// menu first opened (19 §2): the folder the game saw the Mod under and the file it reads.
type SettingsFile struct {
	PackageID string `json:"packageId"`
	Folder    string `json:"folder"`
	Class     string `json:"class"`
	File      string `json:"file"`
	Title     string `json:"title"`  // the settings window's title; "" without a window
	Stored    bool   `json:"stored"` // the Mod reads its settings through the game
}

// SettingsControl is one thing a settings window drew (19 §2): a label, or a control
// with its value and, for a slider, its range. Monitor 0.14.0 adds where it was drawn, its
// tooltip and the settings field behind its value.
type SettingsControl struct {
	Kind  string `json:"kind"` // label, checkbox, radio, slider, range, text, number, button, tab
	Label string `json:"label,omitempty"`
	Value string `json:"value,omitempty"`
	Min   string `json:"min,omitempty"`
	Max   string `json:"max,omitempty"`
	// Note is the text a slider drew at its right end, its value in the game's own words
	// ("1 tiles"); Monitor 0.19.0.
	Note string `json:"note,omitempty"`
	// R is the control's rect (x, y, width, height) in the window's content coordinates, as
	// if every scroll view were at its top; LR the rect of the label it took. Empty when
	// Monitor did not record places.
	R  []int `json:"r,omitempty"`
	LR []int `json:"lr,omitempty"`
	// In is 1 + the index (in SettingsWindow.Boxes) of the scroll view it was drawn in; 0 none.
	In   int    `json:"in,omitempty"`
	Font string `json:"font,omitempty"` // a label's font: m medium (a heading), t tiny; "" small
	Dim  bool   `json:"dim,omitempty"`  // drawn greyed
	// Align is where a label's text stands in its rect: c centred, r at the right, "" left.
	Align string `json:"align,omitempty"`
	Tip   string `json:"tip,omitempty"`
	// Field is the settings field the value is (the Mod's settings object), Type its type
	// (bool, int, float, string), Key the name ExposeData stores it under and Default its
	// default there ("" when ExposeData does not say). ByValue: the field was found as the
	// only one with the control's value, not by its address.
	Field   string `json:"field,omitempty"`
	Type    string `json:"type,omitempty"`
	Key     string `json:"key,omitempty"`
	Default string `json:"default,omitempty"`
	ByValue bool   `json:"byValue,omitempty"`
}

// SettingsBox is a part of a settings window's layout that is not a control (19 §2).
type SettingsBox struct {
	Kind string `json:"kind"` // section (a frame), line (a separator), scroll (a scroll view's visible rect)
	R    []int  `json:"r"`
	In   int    `json:"in,omitempty"` // as SettingsControl.In
}

// SettingsWindow is what a Mod's settings window drew as the player opened it (once laid
// out, the first frame before Monitor 0.19.0), with the Mod's settings file.
type SettingsWindow struct {
	SettingsFile
	Full bool `json:"full"` // false: Monitor stopped at its limit
	// FileHash is the settings file as the window opened: "sha256:<hex>", "none" without a
	// file, "" when Monitor did not record it (before 0.11.1, or it could not read the file).
	FileHash string `json:"fileHash,omitempty"`
	// Code is the module version ID of the assembly the Mod class is in (Monitor 0.19.0): a
	// new build of the Mod's code has another one. "" unknown.
	Code     string            `json:"code,omitempty"`
	Controls []SettingsControl `json:"controls"`
	// Monitor 0.14.0: Size is the window's content size (width, height), Boxes its sections,
	// separators and scroll views, AtClose a frame recorded after the player's last input and
	// written as the window closed (FileHash is then the file as that closing wrote it).
	Size    []int         `json:"size,omitempty"`
	Boxes   []SettingsBox `json:"boxes,omitempty"`
	AtClose bool          `json:"atClose,omitempty"`
}

// HugsLibPack is one HugsLib settings pack as Archo Monitor recorded it once start-up work
// was done (19 §2): its identifier (its element in HugsLib/ModSettings.xml), the Mod it
// belongs to and its settings.
type HugsLibPack struct {
	ID        string           `json:"id"`
	PackageID string           `json:"packageId"` // "" when Monitor found no owner
	Folder    string           `json:"folder"`
	Title     string           `json:"title"` // its entry in HugsLib's settings dialog
	Full      bool             `json:"full"`  // false: Monitor stopped at its limit
	Settings  []HugsLibSetting `json:"settings"`
}

// HugsLibSetting is one HugsLib setting: its element name, what HugsLib's dialog shows, and
// its value and default as text.
type HugsLibSetting struct {
	Name        string   `json:"name"`
	Title       string   `json:"title,omitempty"`
	Description string   `json:"description,omitempty"`
	Value       string   `json:"value"`
	Default     string   `json:"default"`
	Type        string   `json:"type"` // the value type's simple name: Boolean, Int32, an enum's
	Hidden      bool     `json:"hidden,omitempty"`
	Unsaved     bool     `json:"unsaved,omitempty"` // HugsLib never writes it (a button in its dialog)
	Choices     []string `json:"choices,omitempty"` // an enum's names (at most 50)
}

// MonitorRecords is what an Archo Monitor log recorded about Mod settings past an offset: the
// settings record written at the main menu, the HugsLib record and the settings windows the
// player opened.
type MonitorRecords struct {
	Session string
	Version string // Archo Monitor's
	Game    string
	Started time.Time
	Files   []SettingsFile // nil while the record is not past the offset (or not written yet)
	HugsLib []HugsLibPack  // nil likewise, and without HugsLib
	Windows []RecordedWindow
	Memory  []MemorySample // the memory records (Monitor >= 0.13.0)
	Perf    []PerfRecord   // the perf records (Monitor >= 0.15.0, 1.7 only)
	// PerfStep: the lag analysis's last progress line (wait, ready, stage, menu), nil before
	// Monitor wrote one; where a run without a perf record stopped
	PerfStep    *PerfStep
	RecordSteps []RecordStep // every step, oldest first
	End         int64        // the offset after the last whole line: where the next read starts
}

// PerfStep is one progress line of Archo Monitor's lag analysis (19 §10).
type PerfStep struct {
	Step string    `json:"step"`
	Text string    `json:"text"`
	At   time.Time `json:"-"`
}

// MemorySample is one Archo Monitor memory record (19 §2): the game process's memory when
// the menu or play phase began (After 0) or After seconds later, in bytes. VRAM is the
// device-local usage 1.7 reports, 0 on 1.5 / 1.6. Mods counts the running Mods.
// PrivateWorkingSet is Task Manager's Memory column (0 when Windows did not report it);
// WorkingSet also counts shared pages, such as 1.7's memory-mapped texture cache.
type MemorySample struct {
	Phase             string    `json:"phase"`
	After             int       `json:"after"`
	Mods              int       `json:"mods"`
	PrivateWorkingSet int64     `json:"privateWorkingSet,omitempty"`
	WorkingSet        int64     `json:"workingSet"`
	Private           int64     `json:"private"`
	PeakWorkingSet    int64     `json:"peakWorkingSet"`
	PeakPrivate       int64     `json:"peakPrivate,omitempty"`
	VRAM              int64     `json:"vram,omitempty"`
	At                time.Time `json:"at"`
}

// PerfRecord is one Archo Monitor perf record (19 §10, version V): how the game ran in each
// sampled stage of a lag analysis and, with deep method timing, which Mods' code took the
// time. Times are milliseconds of main-thread time over all stages; Share is of TotalMs.
type PerfRecord struct {
	V            int         `json:"v"`
	Mode         string      `json:"mode"` // analysis: a game RimArcho started for it
	Deep         bool        `json:"deep"`
	Complete     bool        `json:"complete"`
	Reason       string      `json:"reason,omitempty"`
	Save         string      `json:"save"`
	Mods         int         `json:"mods"`
	Instrumented int         `json:"instrumented,omitempty"`
	SetupMs      float64     `json:"setupMs,omitempty"`
	Stages       []PerfStage `json:"stages"`
	Cost         *PerfCost   `json:"cost,omitempty"`
	// Load: the game's load as Monitor timed it (record v3, Monitor 0.18.0; nil before).
	Load *PerfLoad `json:"load,omitempty"`
	At   time.Time `json:"at"`
}

// PerfLoad is the analysis game's load from its process start to the main menu (MenuMs):
// BeforeMs of it came before Monitor could time anything (the engine, assemblies, textures
// and sounds; 0 when unknown); Steps are the load steps timed whole; Mods the costliest
// Mods' own share (reading their Def XML, their XML patches, parsing their Defs, their
// static constructors, making their main class), of ModCount timed.
type PerfLoad struct {
	MenuMs   float64        `json:"menuMs"`
	BeforeMs float64        `json:"beforeMs"`
	ModCount int            `json:"modCount"`
	Steps    []PerfLoadStep `json:"steps"`
	Mods     []PerfLoadMod  `json:"mods"`
}

// PerfLoadStep is one load step timed whole: xml, combine, patches, defs, static.
type PerfLoadStep struct {
	Step string  `json:"step"`
	Ms   float64 `json:"ms"`
}

// PerfLoadMod is one Mod's share of the load; Share is of MenuMs.
type PerfLoadMod struct {
	ID       string  `json:"id"`
	Ms       float64 `json:"ms"`
	XMLMs    float64 `json:"xmlMs"`
	PatchMs  float64 `json:"patchMs"`
	DefsMs   float64 `json:"defsMs"`
	StaticMs float64 `json:"staticMs"`
	ClassMs  float64 `json:"classMs,omitempty"`
	Share    float64 `json:"share"`
}

// PerfStage is one sampled game speed: Paused, Normal or Superfast.
type PerfStage struct {
	Speed   string  `json:"speed"`
	Frames  int     `json:"frames"`
	Ticks   int64   `json:"ticks"`
	Seconds float64 `json:"seconds"`
	FPS     float64 `json:"fps"`
	TPS     float64 `json:"tps"`
	MeanMs  float64 `json:"meanMs"`
	P50Ms   float64 `json:"p50Ms"`
	P95Ms   float64 `json:"p95Ms"`
	P99Ms   float64 `json:"p99Ms"`
	MaxMs   float64 `json:"maxMs"`
	// Hitches: frames over 50 ms; GC: the garbage collector during the sample (record v2,
	// Monitor 0.17.0; nil before).
	Hitches int     `json:"hitches,omitempty"`
	GC      *PerfGC `json:"gc,omitempty"`
	// Target: the ticks per second the game aimed at during the sample, from its own
	// TickRateMultiplier, so Mods that change it count (record v4, Monitor 0.20.0; 0 before
	// and when paused).
	Target float64 `json:"target,omitempty"`
	// History: the frame times in order, each value the slowest of HistoryStep frames
	// (record v3; nil before).
	History     []float64 `json:"history,omitempty"`
	HistoryStep int       `json:"historyStep,omitempty"`
}

// PerfGC is the garbage collector during a stage's sample: collections (Gen2 of them full),
// the pause time in all and the longest pause in one frame, the hitches whose frame was at
// least half GC pause, and the megabytes allocated per second.
type PerfGC struct {
	Count      int     `json:"count"`
	Gen2       int     `json:"gen2"`
	PauseMs    float64 `json:"pauseMs"`
	MaxPauseMs float64 `json:"maxPauseMs"`
	Hitches    int     `json:"hitches"`
	AllocMBps  float64 `json:"allocMBps"`
}

// PerfCost splits the timed methods' self time: Mods (one owner each), the game's own code
// and code no single Mod owns.
type PerfCost struct {
	TotalMs        float64       `json:"totalMs"`
	MeasuredMs     float64       `json:"measuredMs"`
	ModsMs         float64       `json:"modsMs"`
	GameMs         float64       `json:"gameMs"`
	UnattributedMs float64       `json:"unattributedMs"`
	ModCount       int           `json:"modCount"`
	Mods           []PerfModCost `json:"mods"`
}

// PerfModCost is one Mod's timed self time; PatchMs is the part in its Harmony patches; Top
// is its costliest method.
type PerfModCost struct {
	ID      string  `json:"id"`
	Ms      float64 `json:"ms"`
	Share   float64 `json:"share"`
	PatchMs float64 `json:"patchMs"`
	Calls   int64   `json:"calls"`
	Methods int     `json:"methods"`
	Top     string  `json:"top"`
	// Spikes: frames in which one of its methods ran over 1 ms and over 5 times its usual
	// (record v2); MaxMs its slowest such run; SpikeTop the method that spiked most.
	Spikes   int     `json:"spikes,omitempty"`
	MaxMs    float64 `json:"maxMs,omitempty"`
	SpikeTop string  `json:"spikeTop,omitempty"`
}

// InTaskManager is the figure Task Manager shows: the private working set, or the working
// set where it is unknown.
func (m MemorySample) InTaskManager() int64 {
	if m.PrivateWorkingSet > 0 {
		return m.PrivateWorkingSet
	}
	return m.WorkingSet
}

// RecordStep is one step of the game that records every Mod's settings window (19 §2):
// begin (Of windows to open), window (number N is about to open), skip (it failed, Text says
// how), restart (a Mod asked for one and got none) and done.
type RecordStep struct {
	Step      string    `json:"step"`
	N         int       `json:"n"`
	Of        int       `json:"of"`
	PackageID string    `json:"packageId"`
	Class     string    `json:"class"`
	Title     string    `json:"title"`
	Text      string    `json:"text"`
	At        time.Time `json:"-"`
}

// RecordedWindow is a settings window record and when it was written.
type RecordedWindow struct {
	SettingsWindow
	At time.Time
}

// ReadMonitorRecords reads an Archo Monitor log's settings records after from[session]
// bytes of it (all of it for a session not in from): a live log is read again only from
// where the last read stopped. A last line still being written waits. nil without a session
// line.
func ReadMonitorRecords(path string, from map[string]int64) (*MonitorRecords, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	const most = 256 << 20
	r := bufio.NewReaderSize(io.LimitReader(f, most), 64<<10)
	first, err := r.ReadBytes('\n')
	var j companionLine
	if err != nil || json.Unmarshal(bytes.TrimSpace(first), &j) != nil || j.Kind != "session" {
		return nil, nil
	}
	at, _ := time.ParseInLocation("2006-01-02 15:04:05.000", j.Timestamp, time.Local)
	mr := &MonitorRecords{Session: j.Context.Session, Version: j.Context.Version, Game: j.Context.Game, Started: at, End: int64(len(first))}
	if off := from[mr.Session]; off > mr.End {
		if _, err := f.Seek(off, io.SeekStart); err != nil {
			return nil, err
		}
		r.Reset(io.LimitReader(f, most))
		mr.End = off
	}
	for {
		l, err := r.ReadBytes('\n')
		if err != nil {
			return mr, nil
		}
		mr.End += int64(len(l))
		if !bytes.Contains(l, []byte(`"kind":"settings"`)) && !bytes.Contains(l, []byte(`"kind":"settings-window"`)) && !bytes.Contains(l, []byte(`"kind":"hugslib"`)) && !bytes.Contains(l, []byte(`"kind":"memory"`)) && !bytes.Contains(l, []byte(`"kind":"perf"`)) && !bytes.Contains(l, []byte(`"kind":"perf-step"`)) && !bytes.Contains(l, []byte(`"kind":"record-step"`)) {
			continue
		}
		var j companionLine
		if json.Unmarshal(bytes.TrimSpace(l), &j) != nil || j.Source != "archo-monitor" {
			continue
		}
		switch {
		case j.Kind == "settings":
			mr.Files = append([]SettingsFile{}, j.Context.Settings...)
		case j.Kind == "hugslib":
			mr.HugsLib = append([]HugsLibPack{}, j.Context.HugsLib...)
		case j.Kind == "memory" && j.Context.Memory != nil && j.Context.Memory.WorkingSet > 0:
			m := *j.Context.Memory
			m.At, _ = time.ParseInLocation("2006-01-02 15:04:05.000", j.Timestamp, time.Local)
			mr.Memory = append(mr.Memory, m)
		case j.Kind == "perf" && j.Context.Perf != nil && j.Context.Perf.V >= 1:
			p := *j.Context.Perf
			p.At, _ = time.ParseInLocation("2006-01-02 15:04:05.000", j.Timestamp, time.Local)
			mr.Perf = append(mr.Perf, p)
		case j.Kind == "perf-step" && j.Context.PerfStep != nil:
			p := *j.Context.PerfStep
			p.At, _ = time.ParseInLocation("2006-01-02 15:04:05.000", j.Timestamp, time.Local)
			mr.PerfStep = &p
		case j.Kind == "record-step" && j.Context.RecordStep != nil:
			s := *j.Context.RecordStep
			s.At, _ = time.ParseInLocation("2006-01-02 15:04:05.000", j.Timestamp, time.Local)
			mr.RecordSteps = append(mr.RecordSteps, s)
		case j.Kind == "settings-window" && j.Context.Window != nil:
			at, _ := time.ParseInLocation("2006-01-02 15:04:05.000", j.Timestamp, time.Local)
			mr.Windows = append(mr.Windows, RecordedWindow{SettingsWindow: *j.Context.Window, At: at})
		}
	}
}

// pseudoFile reports RimCrow's non-file entries of relatedFiles.
func pseudoFile(s string) bool {
	for _, p := range []string{"patch:", "xref:", "def:", "loadID:", "<root:"} {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// splitFiles separates real paths from RimCrow's references.
func splitFiles(l []string) (files, refs []string) {
	for _, s := range l {
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		if pseudoFile(s) {
			refs = appendNew(refs, s)
		} else {
			files = appendNew(files, s)
		}
	}
	return files, refs
}

func lower(l []string) []string {
	var out []string
	for _, s := range l {
		if s = strings.ToLower(strings.TrimSpace(s)); s != "" {
			out = appendNew(out, s)
		}
	}
	return out
}

func appendNew(l []string, xs ...string) []string {
	for _, x := range xs {
		dup := false
		for _, y := range l {
			if x == y {
				dup = true
				break
			}
		}
		if !dup && x != "" {
			l = append(l, x)
		}
	}
	return l
}

// HintClass maps a companion's inferredType to a cluster class (06 §7): only used when
// RimArcho's own class is other or exception and the entry is a warning or an error.
func HintClass(inferred, message string) string {
	switch inferred {
	case "DefConfigError", "XMLSyntaxError":
		return ClassXMLLoad
	case "CrossRefError":
		if strings.Contains(message, "loadID") {
			return ClassSave
		}
		return ClassXrefMissing
	case "PatchError":
		return ClassPatchFailed
	case "MissingTexture":
		return ClassTexture
	}
	return ""
}

// Hint gives an entry's class hint ("" for none): the companion's class for a message
// RimArcho classed other or exception (06 §7).
type Hint func(message string) string

// HintFrom is the hint of a companion log.
func HintFrom(c *Companion) Hint { return HintFromMemo(c, nil) }

// HintFromMemo is HintFrom normalising messages through m (nil: none kept).
func HintFromMemo(c *Companion, m *ClusterMemo) Hint {
	if c == nil {
		return nil
	}
	return func(message string) string {
		e := c.LookupMemo(message, m)
		if e == nil || e.Level == "INFO" {
			return ""
		}
		return HintClass(e.Inferred, e.Message)
	}
}

// ClusterKeyHint is ClusterKey with a companion's hint applied.
func ClusterKeyHint(e *Entry, hint Hint) (key, template, class string) {
	return clusterKeyHint(e, Classify(e), hint)
}

func clusterKeyHint(e *Entry, cls string, hint Hint) (key, template, class string) {
	key, template, class = clusterKey(e, cls)
	return applyHint(e, key, template, class, hint)
}

// applyHint re-keys an entry of class other or exception with the companion's class.
func applyHint(e *Entry, key, template, class string, hint Hint) (string, string, string) {
	if hint == nil || (class != ClassOther && class != ClassException) {
		return key, template, class
	}
	h := hint(e.Message)
	if h == "" || h == class {
		return key, template, class
	}
	// Re-key with the hinted class: the rest of the key is the same text.
	return h + strings.TrimPrefix(key, class), h + strings.TrimPrefix(template, class), h
}

// ClustersHint is Clusters with a companion's hint applied.
func ClustersHint(f *File, hint Hint) []*Cluster { return ClustersMemo(f, hint, nil) }

// ClusterMemo keeps what clustering works out for each distinct entry, and each message's
// normalised form, between reads of a growing log (06 §5): its entries are classified once,
// not on every read. Bounded: each table is cleared when it reaches clusterMemoMax.
type ClusterMemo struct {
	kinds map[string]entryKind
	norm  map[string]string
}

const clusterMemoMax = 100000

type entryKind struct {
	interesting          bool
	key, template, class string
}

// Normalize is logs.Normalize, kept per message.
func (m *ClusterMemo) Normalize(s string) string {
	if m == nil {
		return Normalize(s)
	}
	if v, ok := m.norm[s]; ok {
		return v
	}
	if m.norm == nil || len(m.norm) >= clusterMemoMax {
		m.norm = map[string]string{}
	}
	v := Normalize(s)
	m.norm[s] = v
	return v
}

// ClustersMemo is ClustersHint keeping each distinct entry's class and key in m (nil: none
// kept). The hint is applied on every call: the companion log it comes from grows too.
func ClustersMemo(f *File, hint Hint, m *ClusterMemo) []*Cluster {
	by := map[string]*Cluster{}
	var out []*Cluster
	// The regular expressions cost tens of µs an entry on long messages and logs repeat the
	// same entry thousands of times: classify each distinct entry once (18).
	kinds := map[string]entryKind{}
	if m != nil {
		if m.kinds == nil || len(m.kinds) >= clusterMemoMax {
			m.kinds = map[string]entryKind{}
		}
		kinds = m.kinds
	}
	memo := map[string]entryKind{} // with this call's hint
	var sb strings.Builder
	for _, e := range f.Entries {
		sb.Reset()
		entrySig(&sb, e)
		sig := sb.String()
		k, ok := memo[sig]
		if !ok {
			if k, ok = kinds[sig]; !ok {
				var cls string
				if k.interesting, cls = interesting(e); k.interesting {
					if cls == "" {
						cls = Classify(e)
					}
					k.key, k.template, k.class = clusterKey(e, cls)
				}
				kinds[sig] = k
			}
			if k.interesting {
				k.key, k.template, k.class = applyHint(e, k.key, k.template, k.class, hint)
			}
			memo[sig] = k
		}
		if !k.interesting {
			continue
		}
		key, tmpl, cls := k.key, k.template, k.class
		c := by[key]
		if c == nil {
			c = &Cluster{Key: key, Template: tmpl, Class: cls, First: e}
			if f.HasPhases {
				c.Phase = e.Phase
				if c.Phase == nil {
					c.Phase = LoadingPhase
				}
			}
			by[key] = c
			out = append(out, c)
			c.ID = "E" + itoa(len(out))
		}
		c.Count += 1 + e.count
		if f.HasPhases {
			c.Phases = AddPhaseCount(c.Phases, e.Phase, 1+e.count)
		}
		if len(c.Lines) < 5 {
			c.Lines = append(c.Lines, e.Line)
		}
	}
	return out
}

// entrySig writes everything Interesting and ClusterKey read from an entry: equal
// signatures classify and cluster the same.
func entrySig(sb *strings.Builder, e *Entry) {
	sb.WriteString(e.Level)
	sb.WriteByte(0)
	sb.WriteString(e.Message)
	for _, x := range e.Extra {
		sb.WriteByte(0)
		sb.WriteString(x)
	}
	for _, fr := range e.Frames {
		sb.WriteByte(1)
		sb.WriteString(fr.Type)
		sb.WriteByte('.')
		sb.WriteString(fr.Method)
		if fr.Caller {
			sb.WriteByte('c')
		}
		if len(fr.Harmony) > 0 {
			sb.WriteByte('h')
		}
	}
}

// EntryOf parses a companion entry's message and details as a log entry (an entry that is
// only in the companion log, 06 §7).
func EntryOf(e *CompanionEntry) *Entry {
	text := e.Message
	if d := strings.TrimSpace(e.Details); d != "" {
		var sb strings.Builder
		sb.WriteString(text)
		for _, l := range strings.Split(d, "\n") {
			l = strings.TrimRight(l, "\r")
			if l != "" && l[0] != ' ' && l[0] != '\t' {
				l = "  " + l // frames are continuation lines
			}
			sb.WriteString("\n")
			sb.WriteString(l)
		}
		text = sb.String()
	}
	f, _ := Parse(strings.NewReader(text))
	if len(f.Entries) == 0 {
		return &Entry{Message: e.Message, Level: levelOf(e.Level)}
	}
	en := f.Entries[0]
	en.Line = 0
	en.Phase = e.Phase
	return en
}

func levelOf(l string) string {
	if l == "WARNING" {
		return "WARN"
	}
	return l
}
