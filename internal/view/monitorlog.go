package view

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/logs"
)

// The game log page's companion section (16 §2.10, 06 §7): what Archo Monitor (or
// RimCrow Companion) wrote during the run of the selected Player.log, one row per entry.

// MonitorEntry is one entry of the companion log.
type MonitorEntry struct {
	PhaseStart string     `json:"phaseStart,omitempty"`
	Key        string     `json:"key"`
	Time       string     `json:"time"` // 17:51:45
	Status     int        `json:"status"`
	Kind       string     `json:"kind,omitempty"` // inferredType in a few words: patch error
	Text       string     `json:"text"`           // the message's first line, rich-text tags removed
	Spans      []TextSpan `json:"spans"`          // with the mod's rich text (logtext.go)
	Level      string     `json:"level"`
	GameLevel  string     `json:"gameLevel,omitempty"` // the level the game wrote, on hover (logRating)
	Info       bool       `json:"info,omitempty"`      // information, not a problem (LogRow.Info)
	Count      int        `json:"count"`
	Mods       []string   `json:"mods,omitempty"`      // related mods by name
	FilePaths  []string   `json:"filePaths,omitempty"` // full paths, aligned with shortened Files
	Files      []string   `json:"files,omitempty"`     // related files: inside a mod relative to it
	Details    string     `json:"details,omitempty"`
	Cluster    string     `json:"cluster,omitempty"` // the Player.log cluster it matches (E3)
	Only       bool       `json:"only,omitempty"`    // Player.log does not have it: the game had stopped writing
}

// MonitorLog is the companion section of the log page.
type MonitorLog struct {
	Title    string         `json:"title"` // "Archo Monitor"
	Label    string         `json:"label"` // ArchoMonitor.log
	Path     string         `json:"path"`
	Facts    string         `json:"facts"` // 17:51–17:55
	Running  bool           `json:"running,omitempty"`
	TooNew   string         `json:"tooNew,omitempty"` // a newer Monitor's log, not read (19 §4)
	Errors   int            `json:"errors"`
	Warnings int            `json:"warnings"`
	Entries  []MonitorEntry `json:"entries"`
}

// MonitorKind words an inferredType ("" for none or an unknown one).
func MonitorKind(inferred string) string {
	k := map[string]string{
		"PatchError": "Patch error", "DefConfigError": "Def config error", "CrossRefError": "Cross-reference error",
		"XMLSyntaxError": "XML load error", "AssemblyConflict": "Assembly conflict", "TickException": "Tick exception",
		"DrawException": "Draw exception", "NullReference": "Null reference", "OutOfMemory": "Out of memory",
		"MissingTexture": "Missing texture", "ObserverFailure": "Archo Monitor's own error",
	}[inferred]
	if k == "" {
		return ""
	}
	return T(k)
}

// MonitorOf builds the section from a companion log read so far. links maps a normalised
// first line to its Player.log cluster; running: the game still writes it.
func MonitorOf(a *app.App, st *app.LoadoutState, c *logs.Companion, links map[string]LogLink, running bool) *MonitorLog {
	if c == nil {
		return nil
	}
	m := &MonitorLog{Label: filepath.Base(c.Path), Path: c.Path, Running: running, Entries: []MonitorEntry{}}
	if c.TooNew > 0 {
		m.TooNew = T(logs.TooNewText)
	}
	name := "RimCrow Companion"
	if c.Monitor {
		name = "Archo Monitor"
	}
	// The run is the Player.log's: its game version is on the line above, and the
	// monitor's own version tells the player nothing. Only the run's time is new here.
	m.Title = name
	var facts []string
	switch start := c.Started.In(a.Loc).Format("15:04"); {
	case c.Started.IsZero():
	case !c.Ended.IsZero():
		facts = append(facts, start+"–"+c.Ended.In(a.Loc).Format("15:04"))
	case running:
		facts = append(facts, Tf("Since %s", start))
	case c.Monitor:
		facts = append(facts, Tf("%s · no exit line (crashed or killed)", start))
	}
	if c.Full {
		facts = append(facts, T("Full · no new entries after 32 MiB"))
	}
	m.Facts = strings.Join(facts, "  ")
	entries := c.Entries
	if c.HasPhases {
		entries = c.Segments
	}
	var prev *logs.Phase
	first := true
	for _, e := range entries {
		if e.Level == "INFO" && e.Inferred == "" {
			continue
		}
		me := MonitorEntry{Key: e.Key, Kind: MonitorKind(e.Inferred), Spans: LogSpans(e.Message, 240), Count: e.Count, Details: strings.TrimSpace(e.Details)}
		if c.HasPhases && (first || !samePhase(prev, e.Phase)) {
			me.PhaseStart = phaseLabel(e.Phase, a.Loc)
		}
		prev, first = e.Phase, false
		me.Text = SpanText(me.Spans)
		if !e.At.IsZero() {
			me.Time = e.At.In(a.Loc).Format("15:04:05")
		}
		me.Status, me.Level, me.GameLevel, me.Info = monitorRating(e, links)
		switch me.Status {
		case StatusErr:
			m.Errors++
		case StatusWarn:
			m.Warnings++
		}
		for _, pkg := range e.Mods {
			if st != nil {
				me.Mods = append(me.Mods, TokName(st, "pkg:"+pkg))
			} else {
				me.Mods = append(me.Mods, pkg)
			}
		}
		for _, f := range e.Files {
			me.Files = append(me.Files, shortFile(st, f))
			me.FilePaths = append(me.FilePaths, f)
		}
		if l, ok := links[e.Match]; ok {
			// an entry without a cluster is a line Player.log has too, only not as an error
			// there: the ones it lacks are added to its clusters (app.companionOnly)
			me.Cluster, me.Only = l.Cluster, l.Only
			if l.Mod != "" {
				// The Mod the error is attributed to, as the Player.log tab and Can it run name
				// it: Archo Monitor names the Mods of the files, so a patch's error in a Core
				// def named Core (1.1.11 VM round V1, Bug 10). The files stay the Monitor's.
				me.Mods = []string{l.Mod}
			}
		}
		m.Entries = append(m.Entries, me)
	}
	return m
}

// monitorRating rates an entry as the Player.log tab rates its lines (logRating), so the tab
// and the start page never disagree on what is an error; the Monitor's own level is on
// hover. An entry that matches a Player.log cluster takes the cluster's class, else its
// inferred type's; one with neither takes its message's, and is then mostly a line Player.log
// has too without counting it an error ("Mod X did not load any content"). An inferred type
// that names no class keeps the Monitor's level.
func monitorRating(e *logs.CompanionEntry, links map[string]LogLink) (status int, level, said string, info bool) {
	class := links[e.Match].Class
	if class == "" {
		class = logs.HintClass(e.Inferred, e.Message)
	}
	if class == "" && e.Inferred == "" {
		class = logs.Classify(&logs.Entry{Message: e.Message})
	}
	switch {
	case e.Level != "ERROR" && e.Level != "WARNING":
		return StatusNone, LevelOf(e.Level, StatusNone), gameLevelWords(e.Level), true
	case class != "":
		info = logs.Informational(class)
		status, level, said = logRating(class, e.Level, info)
		return status, level, said, info
	case e.Level == "WARNING":
		status = StatusWarn
	default:
		status = StatusErr
	}
	return status, LevelOf("", status), gameLevelWords(e.Level), false
}

// shortFile: a path inside a mod's folder relative to it ("Mod › Defs/a.xml"), else as is.
func shortFile(st *app.LoadoutState, p string) string {
	return modDirsOf(st).short(p)
}

// modDirs are the mods' folders (lower case, with a trailing separator) in index order, for
// shortFile: a Monitor log names thousands of files, and each would otherwise clean and
// lower every mod's folder again (16 §10).
type modDirs struct {
	dirs  []string
	names []string
}

var modDirsMemo = struct {
	sync.Mutex
	ix *app.Index
	d  *modDirs
}{}

func modDirsOf(st *app.LoadoutState) *modDirs {
	if st == nil {
		return nil
	}
	modDirsMemo.Lock()
	defer modDirsMemo.Unlock()
	if modDirsMemo.ix == st.Ix {
		return modDirsMemo.d
	}
	d := &modDirs{}
	for _, m := range st.Ix.Mods {
		if dir := st.Ix.ModDir(m); dir != "" {
			d.dirs = append(d.dirs, strings.ToLower(filepath.Clean(dir))+string(filepath.Separator))
			d.names = append(d.names, m.DisplayName())
		}
	}
	modDirsMemo.ix, modDirsMemo.d = st.Ix, d
	return d
}

func (d *modDirs) short(p string) string {
	if d == nil || !filepath.IsAbs(p) {
		return filepath.ToSlash(p)
	}
	k := strings.ToLower(filepath.Clean(p))
	for i, dir := range d.dirs {
		if strings.HasPrefix(k, dir) {
			return d.names[i] + " › " + filepath.ToSlash(p[len(dir):])
		}
	}
	return filepath.ToSlash(p)
}

// lineKey is a message's first line, normalised: how one reading of a log meets a cluster
// of another (the companion log, the running game's clusters, the log page's rows).
func lineKey(msg string) string {
	if i := strings.IndexByte(msg, '\n'); i >= 0 {
		msg = msg[:i]
	}
	return logs.Normalize(strings.TrimSpace(msg))
}

// LogLink is the Player.log cluster a companion entry matches: its id and the Mod it is
// attributed to ("" for none), the one the Player.log tab and Can it run name.
type LogLink struct {
	Cluster string
	Mod     string
	Class   string // the cluster's class: the entry takes its rating
	Only    bool   // the cluster comes from the Monitor alone (app.LogCluster.OnlyCompanion)
}

// logLinks maps each cluster's normalised first line to its link (the first cluster wins).
func logLinks(st *app.LoadoutState, cs []*app.LogCluster) map[string]LogLink {
	out := map[string]LogLink{}
	for _, lc := range cs {
		if lc.First == nil {
			continue
		}
		k := lineKey(lc.First.Message)
		if _, ok := out[k]; ok {
			continue
		}
		l := LogLink{Cluster: lc.ID, Class: lc.Class, Only: lc.OnlyCompanion}
		if len(lc.Attr) > 0 {
			l.Mod = lc.Attr[0].Instance
			if st != nil {
				if m := st.Ix.ByID[l.Mod]; m != nil {
					l.Mod = m.DisplayName()
				}
			}
		}
		out[k] = l
	}
	return out
}

// companionCache keeps the companion logs read for the page, by path, size and time.
var companionCache = struct {
	sync.Mutex
	by map[string]*logs.Companion
}{by: map[string]*logs.Companion{}}

// readCompanion reads a finished companion log once per version of the file.
func readCompanion(path string) *logs.Companion {
	fi, err := os.Stat(path)
	if err != nil {
		return nil
	}
	key := fmt.Sprintf("%s|%d|%d", path, fi.Size(), fi.ModTime().UnixNano())
	companionCache.Lock()
	defer companionCache.Unlock()
	if c := companionCache.by[key]; c != nil {
		return c
	}
	c, err := logs.ReadCompanion(path)
	if err != nil {
		return nil
	}
	if len(companionCache.by) > 8 {
		companionCache.by = map[string]*logs.Companion{}
	}
	companionCache.by[key] = c
	return c
}

// Path is the Player.log the tracker follows ("" while no game runs).
func (t *LiveTracker) Path() string {
	if t == nil || t.lv == nil {
		return ""
	}
	return t.lv.Path
}

// Companion is the companion log the tracker follows for path, while the game writes it
// (nil otherwise).
func (t *LiveTracker) Companion(path string) *logs.Companion {
	if t == nil || t.lv == nil || !strings.EqualFold(filepath.Clean(t.lv.Path), filepath.Clean(path)) {
		return nil
	}
	return t.lv.CompanionLog()
}

// LiveMonitor is the section of path from the tracker's companion log, for the page's 2 s
// refresh while the game runs (nil when the tracker does not follow path). links: the
// page's (LogPage.Links).
func LiveMonitor(a *app.App, st *app.LoadoutState, t *LiveTracker, path string, links map[string]LogLink) *MonitorLog {
	c := t.Companion(path)
	if c == nil {
		return nil
	}
	paired := app.CompanionForRun(path, a.RunDataRoot(st, t.what))
	if paired == "" {
		return nil
	}
	if !strings.EqualFold(filepath.Clean(c.Path), filepath.Clean(paired)) || c.Session != logs.FirstSession(paired) {
		c = readCompanion(paired)
	}
	return MonitorOf(a, st, c, links, true)
}

// MonitorAdd is the page's "add it" action (the default insertion, 07 §1.5).
func MonitorAdd(a *app.App) (string, error) {
	if _, err := a.AddMonitor(); err != nil {
		return "", err
	}
	return T("Archo Monitor added after Harmony"), nil
}

// MonitorDelta is what the log page's Monitor tab needs after a refresh (16 §2.10): the
// counts that changed and the entries that were added since the section the page has (its
// revision Base), or the whole section when the two cannot be merged that way. The page
// otherwise receives the whole section, megabytes for a run with thousands of errors, every
// two seconds.
type MonitorDelta struct {
	Rev  int         `json:"rev"`
	Full *MonitorLog `json:"full,omitempty"`
	// Same: nothing changed since Base.
	Same bool `json:"same,omitempty"`
	// The section's own fields, always sent with a delta (a few bytes).
	Facts    string `json:"facts,omitempty"`
	Running  bool   `json:"running,omitempty"`
	Errors   int    `json:"errors"`
	Warnings int    `json:"warnings"`
	// Counts are new counts by entry index; Add the entries after the last the page has.
	Counts map[int]int    `json:"counts,omitempty"`
	Add    []MonitorEntry `json:"add,omitempty"`
}

// DiffMonitor is the delta from old to cur: ok false when cur is not old with counts changed
// and entries appended (another file, a phase separator moved, an entry's text changed).
func DiffMonitor(old, cur *MonitorLog) (d MonitorDelta, ok bool) {
	if old == nil || cur == nil || old.Path != cur.Path || old.Title != cur.Title || old.Label != cur.Label ||
		old.TooNew != cur.TooNew || len(cur.Entries) < len(old.Entries) {
		return d, false
	}
	for i := range old.Entries {
		a, b := old.Entries[i], cur.Entries[i]
		ac, bc := a.Count, b.Count
		a.Count, b.Count = 0, 0
		if !reflect.DeepEqual(a, b) {
			return d, false
		}
		if ac != bc {
			if d.Counts == nil {
				d.Counts = map[int]int{}
			}
			d.Counts[i] = bc
		}
	}
	d.Add = cur.Entries[len(old.Entries):]
	d.Facts, d.Running, d.Errors, d.Warnings = cur.Facts, cur.Running, cur.Errors, cur.Warnings
	d.Same = len(d.Counts) == 0 && len(d.Add) == 0 && d.Facts == old.Facts && d.Running == old.Running &&
		d.Errors == old.Errors && d.Warnings == old.Warnings
	return d, true
}
