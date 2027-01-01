package app

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ToumanLin/RimArcho/internal/logs"
)

// Performance reports (19 §10.1): every lag analysis is kept as one file in
// <data>/perf-reports/ until the player deletes it. A report holds all it needs to be read
// again, compared and exported: the test runs' own folders are pruned to ten.

// PerfFormat is the version of a report file. A file of a newer one is refused, never
// guessed at; a new field is a new version, since an opened file is read strictly.
const PerfFormat = 1

// The kinds of a report.
const (
	PerfSingle  = "single"  // one run of one save
	PerfCompare = "compare" // side A against side B
	PerfGrowth  = "growth"  // the same list over several saves of one colony, oldest first
)

// PerfReport is one kept report: its sides (one, two, or one per save) and their runs in the
// order they ran.
type PerfReport struct {
	Format int       `json:"rimarcho_perf_report"`
	ID     string    `json:"id,omitempty"`
	Kind   string    `json:"kind"`
	Name   string    `json:"name,omitempty"` // the player's name for it; "" none
	At     time.Time `json:"at"`             // when the first run began
	Pinned bool      `json:"pinned,omitempty"`
	// Opened: it came from a file another RimArcho exported, so it is no analysis of this
	// computer and never the newest one (LastLag).
	Opened bool `json:"opened,omitempty"`
	// Apart: two kept reports put side by side: their runs did not take turns.
	Apart bool `json:"apart,omitempty"`
	// Times is how often each side was to run; a stopped report has fewer runs.
	Times int        `json:"times"`
	Deep  bool       `json:"deep,omitempty"`
	Sides []PerfSide `json:"sides"`
	Runs  []PerfRun  `json:"runs"`
}

// PerfSide is what one side ran: everything two sides can differ in. Mod versions are part
// of it already; the Mods' settings can join it in a later format.
type PerfSide struct {
	Save        string    `json:"save"`
	SavedAt     time.Time `json:"saved_at,omitzero"`
	SaveSize    int64     `json:"save_size,omitempty"`
	Plan        string    `json:"plan"`
	Env         string    `json:"env"`
	EnvID       string    `json:"env_id,omitempty"`
	GameVersion string    `json:"game_version,omitempty"`
	// Mods: the list in load order; empty for a result kept before reports existed.
	Mods []PerfListMod `json:"mods,omitempty"`
	// Without are the Mods of the plan this side was to run without, and Keep the ones left in
	// although they need one of those: the question the comparison answers.
	Without []PerfListMod `json:"without,omitempty"`
	Keep    []string      `json:"keep,omitempty"`
}

// PerfListMod is one Mod of a side's list as it was when the runs began.
type PerfListMod struct {
	ID      string `json:"id"`
	Name    string `json:"name,omitempty"`
	Version string `json:"version,omitempty"` // About.xml's modVersion
	// Updated is the Workshop's update time of the installed files (Unix seconds).
	Updated int64 `json:"updated,omitempty"`
}

// PerfRun is one run of a side. A failed one has its Error and no Perf.
type PerfRun struct {
	Side   int       `json:"side"`
	At     time.Time `json:"at"`
	Error  string    `json:"error,omitempty"`
	Status string    `json:"status,omitempty"`
	// RunName names the test run's folder while it lasts (<data>/tests/<env>/runs/<name>).
	RunName      string           `json:"run_name,omitempty"`
	LoadSeconds  float64          `json:"load_seconds,omitempty"`
	PeakMemoryMB int64            `json:"peak_memory_mb,omitempty"`
	SteamRefused []string         `json:"steam_refused,omitempty"`
	Errors       []PerfError      `json:"errors,omitempty"`
	ErrorKeys    []string         `json:"error_keys,omitempty"` // every kind of error, Errors' too
	Perf         *logs.PerfRecord `json:"perf,omitempty"`
}

// PerfError is one kind of error the run's log had.
type PerfError struct {
	Key     string   `json:"key"` // a hash: the same in every run
	Class   string   `json:"class"`
	Message string   `json:"message"`
	Count   int      `json:"count"`
	Mods    []string `json:"mods,omitempty"`
}

// OK are the runs that measured something.
func (r *PerfReport) OK() (n int) {
	for i := range r.Runs {
		if r.Runs[i].Perf != nil {
			n++
		}
	}
	return n
}

// Asked is how many runs the report was to have.
func (r *PerfReport) Asked() int { return max(r.Times*len(r.Sides), len(r.Runs)) }

// DefaultName names a report without a name of the player's: its save, or the first and
// last of several.
func (r *PerfReport) DefaultName() string {
	if len(r.Sides) == 0 {
		return ""
	}
	first, last := r.Sides[0].Save, r.Sides[len(r.Sides)-1].Save
	if first == last {
		return first
	}
	return first + " – " + last
}

// Title is the report's name as the player sees it.
func (r *PerfReport) Title() string {
	if r.Name != "" {
		return r.Name
	}
	return r.DefaultName()
}

// PerfSummary is a report in the list: what it compared and how it came out, without the
// runs' figures.
type PerfSummary struct {
	ID, Kind, Title string
	Named           bool
	At              time.Time
	Pinned, Opened  bool
	Done, Asked     int
	Deep            bool
	EnvID           string
	Sides           []PerfSideSummary
	Change          PerfChange // side B against A at speed 3 (compare)
	Trend           PerfTrend  // growth
	Changed         bool       // the sides' lists, save or game differ (compare)
	NewErrors       int        // kinds of error every run of B had and none of A
	Without         []string   // the names of the Mods B was to run without (compare)
}

// PerfSideSummary is one side in the list: TPS its median speed 3, 0 when no run measured it.
type PerfSideSummary struct {
	Save, Plan, Env, GameVersion string
	Mods                         int
	TPS                          float64
}

const perfDeleted = ".deleted" // a deleted report's file until perfUndoKeep has passed

// perfUndoKeep is how long a deleted report can be restored.
const perfUndoKeep = 7 * 24 * time.Hour

// ErrNoPerfReport: a reference names no kept report.
var ErrNoPerfReport = errors.New("no such performance report")

func (a *App) perfDir() string { return filepath.Join(a.Home, "perf-reports") }

func (a *App) perfFile(id string) string { return filepath.Join(a.perfDir(), id+".json") }

// perfIDOK: an id is a file name of this folder and nothing else.
func perfIDOK(id string) bool {
	if len(id) < 8 || len(id) > 40 {
		return false
	}
	for _, r := range id {
		if (r < '0' || r > '9') && (r < 'a' || r > 'z') && r != '-' {
			return false
		}
	}
	return true
}

// keepPerf writes r, giving it an id the first time.
func (a *App) keepPerf(r *PerfReport) error {
	err := os.MkdirAll(a.perfDir(), 0o755)
	if err == nil && r.ID == "" {
		r.ID, err = a.newPerfID(r.At)
	}
	var b []byte
	if err == nil {
		r.Format = PerfFormat
		b, err = json.Marshal(r)
	}
	if err == nil {
		err = writeFileAtomic(a.perfFile(r.ID), b)
	}
	if err != nil {
		return fmt.Errorf("Analysis not saved (any results shown are older): %w", err)
	}
	return nil
}

// newPerfID reserves an id from a time: reports of one second get a number behind it.
func (a *App) newPerfID(at time.Time) (string, error) {
	stamp := at.UTC().Format("20060102-150405")
	for n := 1; ; n++ {
		id := stamp
		if n > 1 {
			id = fmt.Sprintf("%s-%d", stamp, n)
		}
		if _, err := os.Lstat(a.perfFile(id) + perfDeleted); err == nil {
			continue // a deleted one can still come back
		}
		f, err := os.OpenFile(a.perfFile(id), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		return id, f.Close()
	}
}

// PerfReports lists the kept reports: pinned first, then the newest first. A file that does
// not read is left out and left alone.
func (a *App) PerfReports() []PerfSummary {
	a.carryLag()
	entries, _ := os.ReadDir(a.perfDir())
	a.perfMu.Lock()
	defer a.perfMu.Unlock()
	now := map[string]perfCached{}
	var out []PerfSummary
	for _, e := range entries {
		if gone, ok := strings.CutSuffix(e.Name(), ".json"+perfDeleted); ok {
			if fi, err := e.Info(); err == nil && perfIDOK(gone) && a.Now().Sub(fi.ModTime()) > perfUndoKeep {
				_ = os.Remove(filepath.Join(a.perfDir(), e.Name()))
			}
			continue
		}
		id, ok := strings.CutSuffix(e.Name(), ".json")
		fi, err := e.Info()
		if !ok || err != nil || !perfIDOK(id) || e.IsDir() || fi.Size() == 0 { // empty: just reserved
			continue
		}
		stamp := fileStamp{size: fi.Size(), mod: fi.ModTime()}
		c, ok := a.perfCache[id]
		if !ok || c.stamp != stamp {
			c = perfCached{stamp: stamp}
			if r, err := a.readPerf(id); err == nil {
				s := summarizePerf(r)
				c.sum = &s
			}
		}
		now[id] = c
		if c.sum != nil {
			out = append(out, *c.sum)
		}
	}
	a.perfCache = now
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Pinned != out[j].Pinned {
			return out[i].Pinned
		}
		if !out[i].At.Equal(out[j].At) {
			return out[i].At.After(out[j].At)
		}
		return out[i].ID > out[j].ID
	})
	return out
}

type perfCached struct {
	stamp fileStamp
	sum   *PerfSummary // nil: the file does not read
}

func summarizePerf(r *PerfReport) PerfSummary {
	s := PerfSummary{ID: r.ID, Kind: r.Kind, Title: r.Title(), Named: r.Name != "", At: r.At, Pinned: r.Pinned, Opened: r.Opened,
		Done: r.OK(), Asked: r.Asked(), Deep: r.Deep}
	for i, side := range r.Sides {
		s.Sides = append(s.Sides, PerfSideSummary{Save: side.Save, Plan: side.Plan, Env: side.Env, GameVersion: side.GameVersion, Mods: len(side.Mods), TPS: median(r.speeds(i, PerfSpeed3))})
	}
	if len(r.Sides) > 0 {
		s.EnvID = r.Sides[0].EnvID
	}
	switch r.Kind {
	case PerfCompare:
		c := ComparePerf(r)
		s.Change, s.Changed, s.NewErrors = c.Speed(PerfSpeed3), !c.Diff.Same(), c.NewErrors(1)
		if c.Without != nil {
			for _, m := range c.Without.Mods {
				s.Without = append(s.Without, cmp.Or(m.Name, m.ID))
			}
		}
	case PerfGrowth:
		s.Trend = TrendPerf(r)
	}
	return s
}

func (a *App) readPerf(id string) (*PerfReport, error) {
	b, err := os.ReadFile(a.perfFile(id))
	if err != nil {
		return nil, err
	}
	r, err := decodePerf(b)
	if err != nil {
		return nil, err
	}
	r.ID = id // the file's name, whatever it holds
	return r, nil
}

// PerfReport reads a report by its id, its name, "last" (the newest), or two of these joined
// by "+": the two side by side (JoinPerf).
func (a *App) PerfReport(ref string) (*PerfReport, error) {
	ref = strings.TrimSpace(ref)
	if x, y, ok := strings.Cut(ref, "+"); ok {
		if _, err := a.findPerf(ref); err != nil { // else a name with a plus in it
			ra, err := a.PerfReport(x)
			if err != nil {
				return nil, err
			}
			rb, err := a.PerfReport(y)
			if err != nil {
				return nil, err
			}
			return JoinPerf(ra, rb)
		}
	}
	side := ""
	id, err := a.findPerf(ref)
	if err != nil {
		// "<report>:a", "<report>:b": one side of a comparison
		i := strings.LastIndex(ref, ":")
		if i < 0 {
			return nil, err
		}
		if id, err = a.findPerf(ref[:i]); err != nil {
			return nil, err
		}
		side = ref[i+1:]
	}
	r, err := a.readPerf(id)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", id, err)
	}
	if side != "" {
		return r.side(side)
	}
	return r, nil
}

// side is one side of r as a report of its own: a, b or its number.
func (r *PerfReport) side(ref string) (*PerfReport, error) {
	n := -1
	if len(ref) == 1 && ref[0] >= 'a' && ref[0] <= 'z' {
		n = int(ref[0] - 'a')
	} else if _, err := fmt.Sscanf(ref, "%d", &n); err == nil {
		n--
	}
	if n < 0 || n >= len(r.Sides) {
		return nil, fmt.Errorf("%w: %s has %d sides, not %q", ErrNoPerfReport, r.Title(), len(r.Sides), ref)
	}
	c := *r
	c.Kind, c.Sides, c.Runs = PerfSingle, r.Sides[n:n+1], nil
	for _, run := range r.Runs {
		if run.Side == n {
			run.Side = 0
			c.Runs = append(c.Runs, run)
		}
	}
	return &c, nil
}

func (a *App) findPerf(ref string) (string, error) {
	list := a.PerfReports()
	if strings.EqualFold(ref, "last") && len(list) > 0 {
		return slices.MaxFunc(list, func(x, y PerfSummary) int { return x.At.Compare(y.At) }).ID, nil
	}
	var hits []string
	for _, s := range list {
		if s.ID == ref {
			return s.ID, nil
		}
		if strings.EqualFold(s.Title, ref) {
			hits = append(hits, s.ID)
		}
	}
	switch len(hits) {
	case 0:
		return "", fmt.Errorf("%w: %s (archo perf list)", ErrNoPerfReport, ref)
	case 1:
		return hits[0], nil
	}
	return "", fmt.Errorf("%s names %d performance reports: %s", ref, len(hits), strings.Join(hits, ", "))
}

func (a *App) changePerf(ref string, f func(*PerfReport) error) (*PerfReport, error) {
	id, err := a.findPerf(ref)
	if err != nil {
		return nil, err
	}
	r, err := a.readPerf(id)
	if err != nil {
		return nil, err
	}
	if err := f(r); err != nil {
		return nil, err
	}
	return r, a.keepPerf(r)
}

// perfNameMax is the longest name of a report or of saved settings, in characters.
const perfNameMax = 80

func perfName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) > perfNameMax {
		return "", fmt.Errorf("names are at most %d characters", perfNameMax)
	}
	if strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return "", errors.New("names cannot contain control characters")
	}
	return name, nil
}

// RenamePerf names a report; "" takes the player's name away again.
func (a *App) RenamePerf(ref, name string) (*PerfReport, error) {
	name, err := perfName(name)
	if err != nil {
		return nil, err
	}
	return a.changePerf(ref, func(r *PerfReport) error { r.Name = name; return nil })
}

// PinPerf keeps a report at the top of the list, or no longer.
func (a *App) PinPerf(ref string, on bool) (*PerfReport, error) {
	return a.changePerf(ref, func(r *PerfReport) error { r.Pinned = on; return nil })
}

// DeletePerf takes a report out of the list and returns its id; RestorePerf brings it back
// for a week.
func (a *App) DeletePerf(ref string) (string, error) {
	id, err := a.findPerf(ref)
	if err != nil {
		return "", err
	}
	gone := a.perfFile(id) + perfDeleted
	if err := os.Rename(a.perfFile(id), gone); err != nil {
		return "", err
	}
	_ = os.Chtimes(gone, a.Now(), a.Now()) // the week starts now
	return id, nil
}

// RestorePerf undoes DeletePerf.
func (a *App) RestorePerf(id string) error {
	if !perfIDOK(id) {
		return fmt.Errorf("%w: %s", ErrNoPerfReport, id)
	}
	if _, err := os.Lstat(a.perfFile(id)); err == nil {
		return nil // already back
	}
	err := os.Rename(a.perfFile(id)+perfDeleted, a.perfFile(id))
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%w: %s", ErrNoPerfReport, id)
	}
	return err
}

// The keys that held the newest analysis of a Game Config and the one before it until
// reports were kept as files.
const (
	lagMeta     = "lag:"
	lagPrevMeta = "lag-prev:"
)

// carryLag turns the two analyses older versions kept in the database into reports, once:
// their keys go when the files are written, so a report deleted later stays deleted.
func (a *App) carryLag() {
	if a.Store == nil {
		return
	}
	kept, err := a.Store.MetaWithPrefix(lagMeta, lagPrevMeta)
	if err != nil {
		return
	}
	for key, v := range kept {
		var l LagResult
		if json.Unmarshal([]byte(v), &l) == nil && l.Perf != nil {
			r := lagReport(&l)
			// the same id each time: two processes carrying it over write one report
			r.ID = l.At.UTC().Format("20060102-150405")
			if a.keepPerf(r) != nil {
				continue // tried again at the next read
			}
		}
		_ = a.Store.DeleteMeta(key)
	}
}

// perfSaveName is a save's name as the saves page shows it: without the folder RimSaves puts
// before it. name has no file extension.
func perfSaveName(name string) string {
	_, shown := SplitSaveName(name + ".rws")
	return shown
}

// lagReport is a single analysis as a report.
func lagReport(l *LagResult) *PerfReport {
	return &PerfReport{Format: PerfFormat, Kind: PerfSingle, At: l.At, Times: 1, Deep: l.Deep,
		Sides: []PerfSide{{Save: perfSaveName(l.Save), Plan: l.Plan, Env: l.Env, EnvID: l.EnvID, GameVersion: l.GameVersion}},
		Runs:  []PerfRun{lagRun(l, 0)}}
}

// lagRun is an analysis as run of side.
func lagRun(l *LagResult, side int) PerfRun {
	run := PerfRun{Side: side, At: l.At, Status: l.RunStatus, LoadSeconds: l.LoadSeconds, PeakMemoryMB: l.PeakMemoryMB,
		SteamRefused: l.SteamRefused, Errors: l.Errors, ErrorKeys: l.ErrorKeys, Perf: l.Perf}
	if l.RunDir != "" {
		run.RunName = filepath.Base(l.RunDir)
		if run.LoadSeconds == 0 && run.PeakMemoryMB == 0 { // carried over: its run's report, while it lasts
			var rep struct {
				LoadSeconds  float64 `json:"load_seconds"`
				PeakMemoryMB int64   `json:"peak_memory_mb"`
			}
			if b, err := os.ReadFile(filepath.Join(l.RunDir, "report.json")); err == nil && json.Unmarshal(b, &rep) == nil {
				run.LoadSeconds, run.PeakMemoryMB = rep.LoadSeconds, rep.PeakMemoryMB
			}
		}
	}
	return run
}

// Lag is run i of r as the analysis it was.
func (a *App) Lag(r *PerfReport, i int) *LagResult {
	run := r.Runs[i]
	side := r.Sides[run.Side]
	l := &LagResult{Report: r.ID, Env: side.Env, EnvID: side.EnvID, Plan: side.Plan, Save: side.Save, At: run.At, Deep: run.Perf != nil && run.Perf.Deep,
		RunStatus: run.Status, GameVersion: side.GameVersion, LoadSeconds: run.LoadSeconds, PeakMemoryMB: run.PeakMemoryMB,
		SteamRefused: run.SteamRefused, Errors: run.Errors, ErrorKeys: run.ErrorKeys, Perf: run.Perf}
	if run.RunName != "" && side.EnvID != "" {
		dir := filepath.Join(a.Home, "tests", side.EnvID, "runs", filepath.Base(run.RunName))
		if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
			l.RunDir = dir
		}
	}
	return l
}

// LastLag is the newest single analysis of the Game Config with this id made here (nil: none).
func (a *App) LastLag(envID string) *LagResult { return a.lagAt(envID, "", 0) }

// LagBefore is the single analysis of the same Game Config before the report with this id.
func (a *App) LagBefore(envID, id string) *LagResult { return a.lagAt(envID, id, 1) }

// lagAt is the n-th analysis, newest first, counted from the report with this id ("": the newest).
func (a *App) lagAt(envID, id string, n int) *LagResult {
	var own []PerfSummary
	for _, s := range a.PerfReports() {
		if s.Kind == PerfSingle && !s.Opened && s.EnvID == envID && s.Done > 0 {
			own = append(own, s)
		}
	}
	slices.SortStableFunc(own, func(x, y PerfSummary) int { return y.At.Compare(x.At) })
	if id != "" {
		i := slices.IndexFunc(own, func(s PerfSummary) bool { return s.ID == id })
		if i < 0 {
			return nil
		}
		n += i
	}
	if n >= len(own) {
		return nil
	}
	r, err := a.readPerf(own[n].ID)
	if err != nil {
		return nil
	}
	return a.Lag(r, 0)
}
