package feedback

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
)

// The slow-check report (16 §2.14 "Slow checks"): after a can-it-run check that took longer
// than 30 s, the window or the terminal offers to send its timings, which the relay appends
// as a comment to one fixed issue (feedback-relay/README.md). Timings is all that goes. It
// names the slowest Mods by packageId and Workshop id, with their patch files relative to
// the Mod's folder (the sender stays anonymous), but no local path, no player and no Steam
// account: Body removes anything that still looks like a path on this computer.
type Timings struct {
	Version   string `json:"version"`        // RimArcho's
	OS        string `json:"os"`             // System()
	Game      string `json:"game,omitempty"` // the game version ("1.6")
	Active    int    `json:"active_mods"`
	Total     int    `json:"total_mods"`
	Automatic bool   `json:"automatic"` // an automatic check: low priority, few threads (16 §8.9)
	Priority  string `json:"priority"`  // low (automatic) or normal (the player asked), unless Run.NormalMs says more
	WallMs    int64  `json:"wall_ms"`   // from the start of the check to the prompt
	// Phases tile the wall time in order; other is what no phase covers
	Phases  Phases         `json:"phases"`
	Run     *TimingRun     `json:"run,omitempty"`
	Defs    *TimingDefs    `json:"defs,omitempty"`
	Patches *TimingPatches `json:"patches,omitempty"`
	Harmony *TimingHarmony `json:"harmony,omitempty"`
	Save    *TimingSave    `json:"save,omitempty"`
	Index   *TimingIndex   `json:"index,omitempty"`
	CPU     string         `json:"cpu,omitempty"` // the processor's model string
	Threads int            `json:"cpu_threads,omitempty"`
	RAMGB   int            `json:"ram_gb,omitempty"`
	Disk    string         `json:"disk,omitempty"` // ssd, hdd: the disk of the game's Mods folder
	// local are this computer's folders RimArcho knows (its data folder, the games, the Mod
	// folders), removed like home by Scrub: a Linux game under /opt or /mnt names no
	// drive and no home. Never sent.
	local []string
}

// TimingsSet numbers the kinds of data Timings carries. "Always send" holds only for the
// set it was given for (cmds.SetSetting), so raising it asks those players again. Raise it
// when a new kind of data is sent, not when a field is renamed or dropped
// (TestTimingsSetFields). 1: with the Def phase's breakdown, the CPU time, sleep and whether
// the game ran (#34); answers from before it have no number. 2: with page faults, how much of
// the time the system let the check run, and the build of the log's reference index.
const TimingsSet = 2

// Local adds folders on this computer that Body must never send.
func (t *Timings) Local(dirs ...string) { t.local = append(t.local, dirs...) }

// TimingPhase is one phase of a check and its milliseconds.
type TimingPhase struct {
	Name string `json:"name"`
	Ms   int64  `json:"ms"`
}

// Phases are sent as one object, {"read":33,"defs":1000}, in their order.
type Phases []TimingPhase

// MarshalJSON writes the object in order.
func (p Phases) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, ph := range p {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(ph.Name)
		fmt.Fprintf(&b, "%s:%d", k, ph.Ms)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// UnmarshalJSON reads the object, or the array of {name, ms} that 1.1.5 sent.
func (p *Phases) UnmarshalJSON(b []byte) error {
	var arr []TimingPhase
	if json.Unmarshal(b, &arr) == nil {
		*p = arr
		return nil
	}
	d := json.NewDecoder(bytes.NewReader(b))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return errors.New("phases: not an object")
	}
	*p = nil
	for d.More() {
		k, err := d.Token()
		if err != nil {
			return err
		}
		var ms int64
		if err := d.Decode(&ms); err != nil {
			return err
		}
		*p = append(*p, TimingPhase{Name: fmt.Sprint(k), Ms: ms})
	}
	return nil
}

// Ms is how long a phase named name took (0 when there is none).
func (p Phases) Ms(name string) int64 {
	for _, ph := range p {
		if ph.Name == name {
			return ph.Ms
		}
	}
	return 0
}

// TimingRun says whether the check was cold and how much it read.
type TimingRun struct {
	Cold bool `json:"cold"` // first, or the list was new or changed
	// First: the first check since RimArcho started; List: new, changed or same (a repeat)
	First      bool   `json:"first"`
	List       string `json:"list"`
	ModsRead   int    `json:"mods_read"`
	ModsCached int    `json:"mods_cached"`
	Workers    int    `json:"workers"`
	// Readers: files the Def and Patch layers open at once (0: a report from before 1.1.9,
	// when the workers opened them)
	Readers int `json:"readers,omitempty"`
	// GCMs: the garbage collector's CPU time; up to 1.2.1 with what it marked on idle
	// processors, which could be more than CPUMs
	GCMs       int64 `json:"gc_ms"`
	PeakHeapMB int   `json:"peak_heap_mb"`
	MemLimitMB int   `json:"mem_limit_mb,omitempty"` // the check's soft memory limit
	// CPUMs: the CPU time of the process that ran the check, all threads; SleptMs: how long
	// the computer slept during the check, which its times include on Windows and not on
	// Linux. nil is not known, 0 is none.
	CPUMs   *int64 `json:"cpu_ms,omitempty"`
	SleptMs *int64 `json:"slept_ms,omitempty"`
	// SleptOutsideMs: how long it slept while the check's process started or ended, which is
	// in the phases boot and exit (one 1.2.1 check had an exit of 20 minutes)
	SleptOutsideMs *int64 `json:"slept_outside_ms,omitempty"`
	// Faults: page faults, memory the check touched that was not in its working set;
	// HardFaults: of them, those read from the disk. RanPct: of the time the check's threads
	// had work, the share (0 to 100) in which they ran on a processor: low where other
	// programs had it, or where they waited for paged out memory. nil: not known
	Faults     *int64 `json:"faults,omitempty"`
	HardFaults *int64 `json:"hard_faults,omitempty"`
	RanPct     *int   `json:"ran_pct,omitempty"`
	// NormalMs: how long the check had normal priority; the rest of it was below (nil: a
	// report from before it was counted). A check is raised while the player looks at it and
	// lowered when the game runs. Threads: threads it had when it began
	NormalMs *int64 `json:"normal_ms,omitempty"`
	Threads  int    `json:"threads,omitempty"`
	// Whether RimWorld ran when the check began, and at any look during it (every
	// app.GameSeenEvery): yes, no or unknown
	GameAtStart string `json:"game_at_start,omitempty"`
	GameSeen    string `json:"game_seen,omitempty"`
}

// TimingDefs breaks the defs phase down (analyze.DefTimes). Ms and Steps are elapsed time;
// CPUMs is the CPU time of all threads together, so it can be longer.
type TimingDefs struct {
	Ms    int64          `json:"ms"` // phases' defs, which is rounded to seconds when long
	Steps TimingDefSteps `json:"steps_ms"`
	CPUMs *int64         `json:"cpu_ms,omitempty"` // nil: not known
	// Lookups: disabled Mods looked up in the cache (run's mods_cached of them were there)
	Lookups  int          `json:"lookups"`
	Enabled  TimingFiles  `json:"enabled"`
	Disabled *TimingFiles `json:"disabled,omitempty"` // nil: none was read from its files
}

// TimingDefSteps are the defs phase's steps: elapsed milliseconds, one after the other.
// Folders, DLLs, List, Files, Waited and Other add up to TimingDefs.Ms. Since 1.1.9 the
// disabled Mods' steps (Cached, DisabledList, DisabledFiles) run beside the patch and
// Harmony phases and the security scan, and are not in Ms: Waited is the part of them the
// check waited for. Before 1.1.9 they were in Ms and Waited was absent.
type TimingDefSteps struct {
	Folders       int64 `json:"folders"`        // resolving the Mods' load folders
	DLLs          int64 `json:"dlls"`           // listing the enabled Mods' DLLs
	List          int64 `json:"list"`           // listing the enabled Mods' Def files
	Files         int64 `json:"files"`          // reading, parsing and building them
	Waited        int64 `json:"waited"`         // waiting for the disabled Mods' steps
	Cached        int64 `json:"cached"`         // looking the disabled Mods up in the cache
	DisabledList  int64 `json:"disabled_list"`  // listing the Def files of those not there
	DisabledFiles int64 `json:"disabled_files"` // reading, parsing and indexing them
	Other         int64 `json:"other"`          // what is left, and the rounding
}

// TimingFiles is one set of Def files, the enabled or the disabled Mods'. WaitMs and
// BuildMs are elapsed time, parts of the set's step (files or disabled_files). The Sum
// fields are summed over the workers, which overlap each other and the builder: they are
// never added to an elapsed time and can be several times longer than the step.
type TimingFiles struct {
	Dirs       int   `json:"dirs"` // folders listed
	Files      int   `json:"files"`
	Packed     int   `json:"packed,omitempty"` // of Files, those from their Mod's pack: not opened
	Failed     int   `json:"failed"`           // of Files, those that could not be opened or read
	Bytes      int64 `json:"bytes"`
	WaitMs     int64 `json:"wait_ms"`  // the document builder waiting for the next file
	BuildMs    int64 `json:"build_ms"` // the document builder at work
	SumOpenMs  int64 `json:"sum_open_ms"`
	SumReadMs  int64 `json:"sum_read_ms"`
	SumParseMs int64 `json:"sum_parse_ms"`
	// Opening and reading one file: the longest, its size, and how many took at least
	// 100 ms, and at least 1 s (these are in both)
	LongestMs    int64 `json:"longest_ms"`
	LongestBytes int64 `json:"longest_bytes"`
	Over100Ms    int   `json:"over_100ms"`
	Over1s       int   `json:"over_1s"`
}

// TimingSave is the save phase: elapsed milliseconds, one after the other. What they leave
// of the phase is reading and preparing.
type TimingSave struct {
	WriteMs int64 `json:"write_ms"`
	LockMs  int64 `json:"lock_ms"`  // waiting for the database's write lock
	PauseMs int64 `json:"pause_ms"` // gaps left for other writers
	CleanMs int64 `json:"clean_ms"` // deleting earlier checks' rows
	WALMs   int64 `json:"wal_ms"`   // copying the write-ahead log into the database
}

// TimingIndex is the newest build of the log's reference index, which follows a check in the
// background: this check's has not run yet when its timings go, so it is an earlier one's.
type TimingIndex struct {
	Ms    int64  `json:"ms"`
	CPUMs *int64 `json:"cpu_ms,omitempty"` // nil: not known
	Files int    `json:"files"`
	Read  int    `json:"read"` // of Files, those read again; the others were unchanged
}

// TimingPatches is the patch layer: its size, its parts and its slowest operations.
type TimingPatches struct {
	Ops     int        `json:"ops"`
	Nodes   int        `json:"nodes"`    // the merged XML document
	TooSlow int        `json:"too_slow"` // operations marked patch.too-slow
	ParseMs int64      `json:"parse_ms"`
	SimMs   int64      `json:"sim_ms"`
	FactsMs int64      `json:"facts_ms"`
	Slowest []TimingOp `json:"slowest,omitempty"`
}

// TimingOp is one slow patch operation.
type TimingOp struct {
	Ms      float64 `json:"ms"`
	Pkg     string  `json:"pkg"`
	WS      string  `json:"ws,omitempty"`
	Class   string  `json:"class"`
	XPath   string  `json:"xpath,omitempty"` // at most XPathMax characters
	File    string  `json:"file"`            // relative to the Mod's folder
	TooSlow bool    `json:"too_slow,omitempty"`
	// InnerMs: the part of Ms spent in the operations nested in this one; Ops: how many
	// operations ran, this one included (above 1 only); SlowXPath: the nested XPath whose
	// single evaluation took longest (SlowMs), at most SlowXPathMax characters
	InnerMs   float64 `json:"inner_ms,omitempty"`
	Ops       int     `json:"ops,omitempty"`
	SlowXPath string  `json:"slow_xpath,omitempty"`
	SlowMs    float64 `json:"slow_ms,omitempty"`
}

// SlowXPathMax is the longest nested XPath a report carries, in characters.
const SlowXPathMax = 200

// XPathMax is the longest XPath a report carries, in characters.
const XPathMax = 300

// TimingHarmony is the Harmony layer: DLLs, patches, and the slowest DLLs.
type TimingHarmony struct {
	DLLs    int         `json:"dlls"`
	Cached  int         `json:"cached"`  // DLLs whose facts came from the cache
	Patches int         `json:"patches"` // static Harmony patches
	Methods int         `json:"methods"` // distinct methods they patch
	Slowest []TimingDLL `json:"slowest,omitempty"`
}

// TimingDLL is one slow DLL.
type TimingDLL struct {
	Ms     float64 `json:"ms"`
	Pkg    string  `json:"pkg"`
	WS     string  `json:"ws,omitempty"`
	File   string  `json:"file"`
	Cached bool    `json:"cached,omitempty"`
}

// Body is the request body: the preview shows these bytes, and Send posts them unchanged.
// One field to a line, each phase list and each slow operation on one line, so the
// preview stays short. Anything that looks like a path on this computer is removed first
// (Scrub).
func (t Timings) Body() string {
	t.Scrub(homeDir(), t.local...)
	b, _ := json.Marshal(t)
	return compactJSON(b)
}

func homeDir() string { h, _ := os.UserHomeDir(); return h }

// Scrub removes local paths: a file that is not relative to its Mod's folder keeps only
// its name, and any other text that names a drive, a user folder, home or one of local
// becomes "".
func (t *Timings) Scrub(home string, local ...string) {
	clean := func(s string) string {
		if localPath(s, home, local) {
			return ""
		}
		return s
	}
	file := func(s string) string {
		s = strings.ReplaceAll(s, `\`, "/")
		if localPath(s, home, local) || strings.HasPrefix(s, "/") || strings.Contains(s, "../") {
			s = s[strings.LastIndex(s, "/")+1:]
		}
		return clean(s)
	}
	t.Version, t.OS, t.Game, t.CPU, t.Disk = clean(t.Version), clean(t.OS), clean(t.Game), clean(t.CPU), clean(t.Disk)
	if t.Patches != nil {
		for i := range t.Patches.Slowest {
			o := &t.Patches.Slowest[i]
			o.Pkg, o.WS, o.Class, o.XPath, o.File = clean(o.Pkg), clean(o.WS), clean(o.Class), clean(clip(o.XPath, XPathMax)), file(o.File)
			o.SlowXPath = clean(clip(o.SlowXPath, SlowXPathMax))
		}
	}
	if t.Harmony != nil {
		for i := range t.Harmony.Slowest {
			d := &t.Harmony.Slowest[i]
			d.Pkg, d.WS, d.File = clean(d.Pkg), clean(d.WS), file(d.File)
		}
	}
}

var localPathRe = regexp.MustCompile(`(?i)(^|[^a-z])[a-z]:[\\/]|\\\\|(^|[\\/])(users|home|documents and settings)[\\/]`)

func localPath(s, home string, local []string) bool {
	if localPathRe.MatchString(s) {
		return true
	}
	low := strings.ToLower(strings.ReplaceAll(s, `\`, "/"))
	for _, d := range append([]string{home}, local...) {
		if d = strings.Trim(strings.ReplaceAll(d, `\`, "/"), "/"); len(d) > 3 && strings.Contains(low, strings.ToLower(d)) {
			return true
		}
	}
	return false
}

// clip shortens s to n characters, ending with "…".
func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// compactJSON lays out a compact JSON object: every object one field to a line (except
// phases), arrays one element to a line, each element on its line. The relay's is the same.
func compactJSON(b []byte) string {
	var top map[string]json.RawMessage
	if json.Unmarshal(b, &top) != nil {
		return string(b)
	}
	var out strings.Builder
	writeObject(&out, b, "")
	return out.String()
}

// writeObject writes the object raw, keeping its field order.
func writeObject(out *strings.Builder, raw []byte, indent string) {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	d.Token() // {
	out.WriteString("{")
	first := true
	for d.More() {
		k, _ := d.Token()
		var v json.RawMessage
		d.Decode(&v)
		if !first {
			out.WriteString(",")
		}
		first = false
		key, _ := json.Marshal(k)
		out.WriteString("\n" + indent + "  " + string(key) + ": ")
		switch {
		case len(v) > 0 && v[0] == '{' && k != "phases":
			writeObject(out, v, indent+"  ")
		case len(v) > 0 && v[0] == '[':
			var items []json.RawMessage
			json.Unmarshal(v, &items)
			out.WriteString("[")
			for i, it := range items {
				if i > 0 {
					out.WriteString(",")
				}
				out.WriteString("\n" + indent + "    " + string(it))
			}
			out.WriteString("\n" + indent + "  ]")
		default:
			out.Write(v)
		}
	}
	out.WriteString("\n" + indent + "}")
}

// TimingsURL is the relay's timings route beside its report route, "" when there is no relay.
func TimingsURL() string {
	r := RelayURL()
	if r == "" {
		return ""
	}
	return strings.TrimSuffix(strings.TrimSuffix(r, "/"), "/report") + "/timings"
}

// ErrNoTimingsRoute: the relay answered 404, so it has no timings route yet (or no issue
// for it). The caller says nothing to the player.
var ErrNoTimingsRoute = errors.New("feedback relay: no timings route")

// SendTimings posts body (Timings.Body) to the relay's timings route at endpoint.
func SendTimings(ctx context.Context, endpoint, agent, body string) error {
	if err := relayAddress(endpoint); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader([]byte(body)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", agent)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 16<<10))
	if res.StatusCode == http.StatusNotFound {
		return ErrNoTimingsRoute
	}
	if res.StatusCode != http.StatusOK {
		var out struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(b, &out)
		if out.Error == "" {
			out.Error = http.StatusText(res.StatusCode)
		}
		return &RelayError{Status: res.StatusCode, Code: out.Error}
	}
	return nil
}

// String is a short form for the process log.
func (t Timings) String() string {
	return fmt.Sprintf("%d ms, %d/%d Mods, %d phases", t.WallMs, t.Active, t.Total, len(t.Phases))
}
