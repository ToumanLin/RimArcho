package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/logs"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Recording every Mod's settings window in one go (16 §2.9, 19 §2): a test run (20 §2) starts
// the game in the run's own data, with a copy of the player's Config, and Archo Monitor's
// -archosettings switch. At the main menu Monitor opens each Mod's settings window, records
// it and quits. What it recorded joins the Game Config's kept record (monitorSeen), so Mod
// options shows it as if the player had opened each window. A window that hangs or crashes
// the game is left out and the game starts again after it.

// RecordMonitorMin is the first Archo Monitor version that opens the windows itself.
const RecordMonitorMin = "0.19.0"

const (
	recordSwitch   = "-archosettings"
	recordSkipFile = "ArchoMonitor-skip.txt" // in the run's data (monitor/src/RecordWindows.cs)
	// recordStartsMax bounds the game starts of one recording: each loads the whole list.
	recordStartsMax = 5
	// recordTimeout is one start's most: a long list takes many minutes to its menu.
	recordTimeout = time.Hour
	// recordHung: this long without a step or a window from Monitor, which gives each window 10 s.
	recordHung = time.Minute
	// recordQuits: this long after the last window for the game to quit.
	recordQuits = 20 * time.Second
	// recordBegins: this long after the main menu for the first window; an Archo Monitor
	// that does not know the switch would stay at the menu.
	recordBegins = 3 * time.Minute
	// recordPerWindow is a window's usual share of the time, before a recording measured it.
	recordPerWindow = 300 * time.Millisecond
)

// Why a window was not recorded (RecordSkip.Why).
const (
	SkipHung    = "hung"    // the game stopped answering while it was open
	SkipCrashed = "crashed" // the game ended while it was open
	SkipError   = "error"   // the Mod threw as it opened (Text)
	SkipNothing = "nothing" // it closed itself or drew nothing
)

// RecordSkip is a settings window the recording left out.
type RecordSkip struct {
	PackageID string `json:"package_id"`
	Class     string `json:"class"`
	Name      string `json:"name"` // the Mod's
	Why       string `json:"why"`
	Text      string `json:"text,omitempty"`
}

// RecordResult is one recording. The newest is kept per Game Config.
type RecordResult struct {
	Env     string       `json:"env"`
	EnvID   string       `json:"env_id"`
	At      time.Time    `json:"at"`
	All     bool         `json:"all,omitempty"`     // every window, not only the missing and old ones
	Windows int          `json:"windows"`           // recorded
	Skipped []RecordSkip `json:"skipped,omitempty"` // of the list's Mods, those of an earlier recording too
	// Left: windows not tried, as the game failed too often, ran out of time or was stopped.
	Left    int  `json:"left,omitempty"`
	Stopped bool `json:"stopped,omitempty"` // by the player
	Starts  int  `json:"starts"`            // of the game
	// LoadSeconds: from the first start to its first window; WindowSeconds: a window's share.
	LoadSeconds   float64 `json:"load_seconds"`
	WindowSeconds float64 `json:"window_seconds,omitempty"`
	TotalSeconds  float64 `json:"total_seconds"`
	PeakMemoryMB  int64   `json:"peak_memory_mb,omitempty"`
	RunDir        string  `json:"run_dir,omitempty"` // the last start's
	// SteamRefused: the Mods that asked for Steam in vain: their windows may lack what needs it (20 §2).
	SteamRefused []string `json:"steam_refused,omitempty"`
	// Gone: windows with a record from another build that the installed one does not have: a
	// finished recording had no such window to open.
	Gone []RecordGone `json:"gone,omitempty"`
	// Checked: the packages that ran, so that a Mod added later is known to be new.
	Checked []string `json:"checked,omitempty"`
}

// RecordGone is a settings window that Code, a build of its Mod, does not have.
type RecordGone struct {
	PackageID string `json:"package_id"`
	Class     string `json:"class"`
	Code      string `json:"code"`
}

// goneWindow: the recording found that f's installed build has no such window.
func (r *RecordResult) goneWindow(pkg string, f *ModSettingsFile) bool {
	if r == nil {
		return false
	}
	for _, g := range r.Gone {
		if windowKey(g.PackageID, g.Class) == windowKey(pkg, f.Class) && g.Code == f.codeNow {
			return true
		}
	}
	return false
}

// SkippedWindow is the recording's word on a Mod class it left out; nil when it did not.
func (r *RecordResult) SkippedWindow(pkg, class string) *RecordSkip {
	if r == nil {
		return nil
	}
	k := windowKey(pkg, class)
	for i := range r.Skipped {
		if windowKey(r.Skipped[i].PackageID, r.Skipped[i].Class) == k {
			return &r.Skipped[i]
		}
	}
	return nil
}

// Unrecorded is how many of l's settings windows have no record and how many were recorded
// by another build of the Mod: what a recording opens unless told to open all. A window the
// last recording got nothing from, or that the installed build no longer has, is not among
// them: it would stay on the count for ever.
func (l *ModSettingsList) Unrecorded() (missing, old int) {
	for _, m := range l.Mods {
		for i := range m.Files {
			switch f := &m.Files[i]; {
			case f.Kind != "" || l.Recorded.SkippedWindow(m.PackageID, f.Class) != nil || l.Recorded.goneWindow(m.PackageID, f):
			case f.Window == nil && f.Title != "":
				missing++
			case f.WindowOld:
				old++
			}
		}
	}
	return missing, old
}

func recordMetaKey(envID string) string { return "settings-record:" + envID }

// LastRecording is the newest recording kept for the Game Config with this id (nil: none).
func (a *App) LastRecording(envID string) *RecordResult {
	v := a.Store.Meta(recordMetaKey(envID))
	if v == "" {
		return nil
	}
	var r RecordResult
	if json.Unmarshal([]byte(v), &r) != nil {
		return nil
	}
	return &r
}

// uncheckedMods counts the list's Mods with code that neither Archo Monitor's records nor
// the last recording know.
func uncheckedMods(st *LoadoutState, seen []SeenSettingsFile, checked []string) int {
	known := map[string]bool{}
	for _, f := range seen {
		known[packageBase(strings.ToLower(f.PackageID))] = true
	}
	for _, p := range checked {
		known[p] = true
	}
	n := 0
	for _, m := range recordableMods(st) {
		if !known[packageBase(strings.ToLower(m.PackageID))] && len(modCode(st.Ix, m)) > 0 {
			n++
		}
	}
	return n
}

func recordableMods(st *LoadoutState) []*store.Mod {
	var out []*store.Mod
	for _, en := range st.List {
		if m := st.Ix.ByID[en.Instance]; m != nil && m.Kind != source.Official && m.PackageID != "" && st.Reg.Loadable(m.ID) {
			out = append(out, m)
		}
	}
	return out
}

// RecordStep is how far a recording is: "start" while the game loads (N windows recorded so
// far when it starts again), "window" with window N of Of, of the Mod Name, about to open.
type RecordStep struct {
	Phase string `json:"phase"`
	N     int    `json:"n,omitempty"`
	Of    int    `json:"of,omitempty"`
	Name  string `json:"name,omitempty"`
}

// The phases of a RecordStep.
const (
	RecordStart  = "start"
	RecordWindow = "window"
)

// RecordOptions picks the Game Config; All also opens the windows whose record is current.
type RecordOptions struct {
	Env      string
	All      bool
	Timeout  time.Duration // each start's; 0 recordTimeout
	Progress func(string)
	Step     func(RecordStep)
}

// ErrNothingToRecord: every settings window is recorded by the build that is installed.
var ErrNothingToRecord = errors.New("every settings window of the current list is recorded and none is from before its Mod's update; record them all again with --all")

// RecordSettings records the current list's settings windows and keeps the result. Stopped
// or failed halfway, it keeps what was recorded.
func (a *App) RecordSettings(ctx context.Context, o RecordOptions) (*RecordResult, error) {
	if o.Env != "" {
		prev := a.EnvName
		a.EnvName = o.Env
		defer func() { a.EnvName = prev }()
	}
	if err := a.recordMonitorReady(); err != nil {
		return nil, err
	}
	list, err := a.ModSettings()
	if err != nil {
		return nil, err
	}
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	e := st.Ix.Env
	skip := map[string]bool{}
	if !o.All {
		missing, old := list.Unrecorded()
		if missing+old+list.Unchecked == 0 && a.monitorRan(e.UserDataRoot) {
			return nil, ErrNothingToRecord
		}
		for _, m := range list.Mods {
			for i := range m.Files {
				f := &m.Files[i]
				if f.Kind == "" && (f.Window != nil && !f.WindowOld || list.Recorded.SkippedWindow(m.PackageID, f.Class) != nil) {
					skip[skipLine(m.PackageID, f.Class)] = true
				}
			}
		}
	}
	names := map[string]string{}
	for _, m := range recordableMods(st) {
		names[packageBase(strings.ToLower(m.PackageID))] = m.DisplayName()
	}
	res := &RecordResult{Env: e.Name, EnvID: e.ID, All: o.All}
	if o.Timeout == 0 {
		o.Timeout = recordTimeout
	}
	started := time.Now()
	total := 0 // the windows the first start found
	var opened time.Duration
	for {
		res.Starts++
		tell := func(s RecordStep) {
			if o.Step != nil {
				o.Step(s)
			}
		}
		tell(RecordStep{Phase: RecordStart, N: res.Windows, Of: total})
		before := res.Windows + len(res.Skipped)
		rec := &recordingRun{skip: skip, now: time.Now}
		rec.onWindow = func(s logs.RecordStep) {
			total = max(total, before+s.Of)
			name := names[packageBase(strings.ToLower(s.PackageID))]
			if name == "" {
				name = s.Title
			}
			tell(RecordStep{Phase: RecordWindow, N: before + s.N, Of: total, Name: name})
		}
		began := time.Now()
		r, runErr := a.TestRun(ctx, TestRunOptions{Timeout: o.Timeout, Progress: o.Progress, GameArgs: []string{recordSwitch}, recording: rec})
		if r == nil {
			if runErr == nil {
				runErr = errors.New("the test run did not start")
			}
			if res.Windows == 0 {
				return nil, runErr
			}
			res.Left = total - res.Windows - len(res.Skipped)
			return a.keepRecording(st, list, res, started), runErr
		}
		_ = rec.read()
		for _, name := range r.steamRefused() {
			if !slices.Contains(res.SteamRefused, name) {
				res.SteamRefused = append(res.SteamRefused, name)
			}
		}
		res.RunDir, res.PeakMemoryMB = r.RunDir, max(res.PeakMemoryMB, r.PeakMemoryMB)
		if err := a.mergeRecording(st, rec, began); err != nil {
			return nil, errors.Join(err, runErr)
		}
		if rec.begun.IsZero() {
			if ctx.Err() != nil && res.Windows == 0 {
				return nil, ctx.Err()
			}
			if res.Windows == 0 {
				return nil, errors.Join(recordNotBegun(r, rec), runErr)
			}
			res.Left = total - before
			res.Stopped = ctx.Err() != nil
			return a.keepRecording(st, list, res, started), runErr
		}
		if res.Starts == 1 {
			res.LoadSeconds = rec.begun.Sub(began).Seconds()
			total = rec.of
		}
		opened += rec.last.Sub(rec.begun)
		got, skipped := rec.outcome(r.Status, ctx.Err() != nil)
		res.Windows += got
		for _, s := range skipped {
			s.Name = names[packageBase(strings.ToLower(s.PackageID))]
			res.Skipped = append(res.Skipped, s)
		}
		if n := res.Windows + len(res.Skipped); n > 0 {
			res.WindowSeconds = opened.Seconds() / float64(n)
		}
		res.Left = max(total-res.Windows-len(res.Skipped), 0)
		res.Stopped = ctx.Err() != nil
		for _, s := range rec.tried {
			skip[skipLine(s.PackageID, s.Class)] = true
		}
		if rec.done || res.Stopped || r.Status == "timeout" || res.Left == 0 || res.Starts == recordStartsMax || recordUnfit(r.Status) {
			if rec.done {
				res.Left = 0
				res.Gone = list.notOpened(skip)
			}
			return a.keepRecording(st, list, res, started), runErr
		}
	}
}

// notOpened is what a finished recording leaves with a record from another build: windows it
// was to open (skip has the others and those it opened) and the game did not have.
func (l *ModSettingsList) notOpened(skip map[string]bool) (gone []RecordGone) {
	for _, m := range l.Mods {
		for i := range m.Files {
			if f := &m.Files[i]; f.Kind == "" && f.WindowOld && !skip[skipLine(m.PackageID, f.Class)] {
				gone = append(gone, RecordGone{PackageID: m.PackageID, Class: f.Class, Code: f.codeNow})
			}
		}
	}
	return gone
}

// recordUnfit: a status that would come again on every start.
func recordUnfit(status string) bool {
	return status == "start-failed" || status == "offline-failed" || status == "steam-touched"
}

// recordMonitorReady refuses a recording the list's Archo Monitor cannot make.
func (a *App) recordMonitorReady() error {
	s, err := a.SettingsRecording()
	if err != nil {
		return err
	}
	switch {
	case s.Monitor == MonitorOldGame:
		return fmt.Errorf("recording settings windows needs Archo Monitor, which runs in RimWorld %s and later", monitorGameMin)
	case s.Monitor == MonitorMissing:
		return errors.New("recording settings windows needs Archo Monitor, which is not installed: archo monitor install")
	case s.Monitor == MonitorNotListed:
		return errors.New("recording settings windows needs Archo Monitor, which is not enabled in the current list: archo monitor add")
	case !s.CanRun:
		return fmt.Errorf("Archo Monitor %s is too old to record settings windows by itself: it needs %s (archo monitor install)", s.Version, RecordMonitorMin)
	}
	return nil
}

func (a *App) monitorRan(root string) bool { return len(a.monitorSeen(root).Files) > 0 }

// A recording without a window, which the interface translates (view/accounttext.go).
const (
	RecordNone       = "no settings window was recorded: %s (its log: %s)"
	RecordNoRecorder = "Archo Monitor %s stayed at the main menu; it needs %s or later"
)

// recordNotBegun says why a start came to no window.
func recordNotBegun(r *TestRunReport, rec *recordingRun) error {
	why := "the test run ended " + r.Status
	switch r.Status {
	case "no-recorder":
		why = fmt.Sprintf(RecordNoRecorder, rec.version, RecordMonitorMin)
	case "timeout":
		why = "the game did not get to its main menu in time"
	case "exited", "crashed":
		why = "the game ended before its main menu"
	case "start-failed":
		why = "the game did not start"
	case "offline-failed":
		why = OfflineFailed
	case "steam-touched":
		why = steamTouchedText(r.SteamMods)
	}
	return fmt.Errorf(RecordNone, why, r.LogPath)
}

// keepRecording completes and stores res. A partial recording keeps what the last one left
// out, for the Mods still in the list that it did not try again.
func (a *App) keepRecording(st *LoadoutState, list *ModSettingsList, res *RecordResult, started time.Time) *RecordResult {
	res.At, res.TotalSeconds = a.Now(), time.Since(started).Seconds()
	in := map[string]bool{}
	for _, m := range recordableMods(st) {
		p := packageBase(strings.ToLower(m.PackageID))
		in[p] = true
		res.Checked = append(res.Checked, p)
	}
	kept := *res
	if last := list.Recorded; last != nil && !res.All {
		for _, s := range last.Skipped {
			if in[packageBase(strings.ToLower(s.PackageID))] && res.SkippedWindow(s.PackageID, s.Class) == nil {
				kept.Skipped = append(kept.Skipped, s)
			}
		}
		for _, g := range last.Gone {
			if in[packageBase(strings.ToLower(g.PackageID))] && !slices.Contains(kept.Gone, g) {
				kept.Gone = append(kept.Gone, g)
			}
		}
	}
	if b, err := json.Marshal(kept); err == nil {
		if err := a.Store.SetMeta(recordMetaKey(res.EnvID), string(b)); err != nil {
			log.Printf("keeping the settings recording: %v", err)
		}
	}
	return res
}

func skipLine(pkg, class string) string {
	return packageBase(strings.ToLower(pkg)) + "\t" + class
}

// recordingRun follows one start of the game: it tells Monitor which windows not to open and
// reads what Monitor writes while the game runs.
type recordingRun struct {
	skip     map[string]bool // skipLine
	onWindow func(logs.RecordStep)
	now      func() time.Time

	log           string
	at            map[string]int64
	game, version string
	started       time.Time
	files         []logs.SettingsFile
	hugs          []logs.HugsLibPack
	windows       []logs.RecordedWindow
	menu, begun   time.Time // Monitor's settings record at the menu, and its first step, read
	last          time.Time // the newest step or window read
	of            int
	tried, failed []logs.RecordStep // the windows opened, and the skip steps
	done          bool
}

// prepare writes the skip file into the run's data and takes an earlier run's log away; a run
// that is no recording (nil) has none.
func (r *recordingRun) prepare(data string) error {
	if r == nil {
		return nil
	}
	r.log, r.at = filepath.Join(data, logs.MonitorLog), map[string]int64{}
	for _, n := range []string{logs.MonitorLog, logs.MonitorPrevLog} {
		if err := os.Remove(filepath.Join(data, n)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	var lines []string
	for l := range r.skip {
		lines = append(lines, l+"\n")
	}
	slices.Sort(lines)
	return os.WriteFile(filepath.Join(data, recordSkipFile), []byte(strings.Join(lines, "")), 0o644)
}

// read takes in what Monitor wrote since the last read.
func (r *recordingRun) read() error {
	mr, err := logs.ReadMonitorRecords(r.log, r.at)
	if err != nil || mr == nil || mr.End == r.at[mr.Session] {
		return err
	}
	now := r.now()
	r.at[mr.Session] = mr.End
	r.game, r.version, r.started = mr.Game, mr.Version, mr.Started
	if len(mr.RecordSteps)+len(mr.Windows) > 0 {
		r.last = now // no other line: Monitor's memory record and a Mod's thread write while a window hangs
	}
	if mr.Files != nil {
		r.files, r.menu = mr.Files, now
	}
	if mr.HugsLib != nil {
		r.hugs = mr.HugsLib
	}
	r.windows = append(r.windows, mr.Windows...)
	var opening *logs.RecordStep
	for i, s := range mr.RecordSteps {
		switch s.Step {
		case "begin":
			r.begun, r.of = now, s.Of
		case "window":
			r.tried = append(r.tried, s)
			opening = &mr.RecordSteps[i]
		case "skip":
			r.failed = append(r.failed, s)
		case "done":
			r.done = true
		}
	}
	if opening != nil && r.onWindow != nil {
		r.onWindow(*opening)
	}
	return nil
}

// watch is the test run's sample (gametest.Options.Watch): the status that stops the game.
func (r *recordingRun) watch() string {
	_ = r.read() // a log that is not there yet
	now := r.now()
	switch {
	case r.done:
		if now.Sub(r.last) > recordQuits {
			return "done"
		}
	case !r.begun.IsZero():
		if now.Sub(r.last) > recordHung {
			return "hung"
		}
	case !r.menu.IsZero() && now.Sub(r.menu) > recordBegins:
		return "no-recorder"
	}
	return ""
}

// outcome is how many windows this start recorded and which it could not. The window that
// was open as the game hung or crashed is one of them, unless its record was already there
// or the player stopped the game.
func (r *recordingRun) outcome(status string, stopped bool) (recorded int, skipped []RecordSkip) {
	got := map[string]bool{}
	for _, w := range r.windows {
		if len(w.Controls) > 0 { // an empty one is kept, but shows nothing: a Mod that throws as it draws
			got[windowKey(w.PackageID, w.Class)] = true
		}
	}
	for i, s := range r.tried {
		k := windowKey(s.PackageID, s.Class)
		if got[k] {
			recorded++
			continue
		}
		sk := RecordSkip{PackageID: s.PackageID, Class: s.Class, Why: SkipNothing}
		if j := slices.IndexFunc(r.failed, func(f logs.RecordStep) bool { return windowKey(f.PackageID, f.Class) == k }); j >= 0 {
			if t := r.failed[j].Text; t != "nothing drawn" {
				sk.Why, sk.Text = SkipError, t
			}
		} else if i == len(r.tried)-1 && !r.done {
			switch {
			case stopped || status == "timeout":
				continue // it was not given its time
			case status == "hung":
				sk.Why = SkipHung
			default:
				sk.Why = SkipCrashed
			}
		}
		skipped = append(skipped, sk)
	}
	return recorded, skipped
}

// mergeRecording joins what a start recorded to the Game Config's kept record. The run saw
// the Mods under its own links, so each record gets the folder and file name of the player's
// game. began is when the player's Config was copied.
func (a *App) mergeRecording(st *LoadoutState, r *recordingRun, began time.Time) error {
	if len(r.windows)+len(r.files)+len(r.hugs) == 0 {
		return nil
	}
	root := st.Ix.Env.UserDataRoot
	mods := map[string]*store.Mod{}
	for _, m := range recordableMods(st) {
		mods[packageBase(strings.ToLower(m.PackageID))] = m
	}
	seen := a.monitorSeen(root) // the player's own newest records first
	mr := &logs.MonitorRecords{Game: r.game, Started: r.started}
	place := func(f *logs.SettingsFile) *store.Mod {
		m := mods[packageBase(strings.ToLower(f.PackageID))]
		if m == nil {
			return nil
		}
		folder := st.Reg.Folder(m.ID)
		if folder == "" {
			return nil
		}
		f.Folder, f.File = folder, SettingsFile(folder, f.Class)
		return m
	}
	for _, f := range r.files {
		if place(&f) != nil {
			mr.Files = append(mr.Files, f)
		}
	}
	seen.merge(mr)
	for _, w := range r.windows {
		m := place(&w.SettingsFile)
		if m == nil {
			continue
		}
		// The values are the player's file as it was copied; a Mod may have rewritten the
		// copy as the game started.
		if fi, err := os.Stat(filepath.Join(root, "Config", w.File)); err == nil && fi.ModTime().Before(began) && strings.HasPrefix(w.FileHash, "sha256:") {
			if h, err := fileHash(filepath.Join(root, "Config", w.File)); err == nil {
				w.FileHash = "sha256:" + h
			}
		}
		if w.Code != "" && oldCode(modCode(st.Ix, m), w.Code) {
			w.Code = "" // the game loads other code than the file's (another Mod's copy of it)
		}
		seen.mergeRun(w, r.game)
	}
	for _, p := range r.hugs {
		if m := mods[packageBase(strings.ToLower(p.PackageID))]; m != nil {
			p.Folder = st.Reg.Folder(m.ID)
			seen.mergePack(p, r.game, r.started)
		}
	}
	b, err := json.Marshal(seen)
	if err != nil {
		return err
	}
	return a.keepSeen(settingsSeenKey(root), string(b))
}

// mergeRun is mergeWindow for a window the recording opened: one that drew nothing there
// never replaces what the player's own game showed; that record counts as this build's.
func (s *settingsSeen) mergeRun(w logs.RecordedWindow, game string) {
	if len(w.Controls) == 0 {
		k := windowKey(w.PackageID, w.Class)
		for i := range s.Windows {
			if o := &s.Windows[i]; windowKey(o.PackageID, o.Class) == k && len(o.Controls) > 0 {
				o.Code = w.Code
				return
			}
		}
	}
	s.mergeWindow(w, game)
}

// RecordEstimate is what recording n windows should take, from the last recording or, for
// the game's load alone, the newest test run.
type RecordEstimate struct {
	Load   time.Duration `json:"load,omitempty"`  // to the first window; 0 unknown
	Total  time.Duration `json:"total,omitempty"` // 0 unknown
	PeakMB int64         `json:"peakMB,omitempty"`
	// Hidden: the game runs offline and without a window (1.7 on Windows); else its window
	// shows, and 1.6 starts as usual.
	Hidden bool `json:"hidden"`
}

// EstimateRecording is RecordEstimate for n windows of e's game, from a run of a list about as
// long as the current one: a short list's load says nothing about a long one's.
func (a *App) EstimateRecording(e *env.Environment, n int) RecordEstimate {
	est := RecordEstimate{Hidden: hiddenRun(TestRunOptions{}, waylithGame(e), a.testRunGOOS())}
	secs := func(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }
	mods := 0
	if st, err := a.Loadout(); err == nil {
		mods = len(recordableMods(st))
	}
	if r := a.LastRecording(e.ID); r != nil && r.LoadSeconds > 0 && alikeLists(len(r.Checked), mods) {
		per := recordPerWindow
		if r.WindowSeconds > 0 {
			per = secs(r.WindowSeconds)
		}
		est.Load, est.PeakMB = secs(r.LoadSeconds), r.PeakMemoryMB
		est.Total = est.Load + time.Duration(n)*per
		return est
	}
	runs := filepath.Join(a.Home, "tests", e.ID, "runs")
	entries, _ := os.ReadDir(runs)
	slices.Reverse(entries)
	for _, entry := range entries {
		b, err := os.ReadFile(filepath.Join(runs, entry.Name(), "report.json"))
		if err != nil {
			continue
		}
		var rep struct {
			LoadSeconds  float64 `json:"load_seconds"`
			PeakMemoryMB int64   `json:"peak_memory_mb"`
			Requested    int     `json:"requested"`
		}
		if json.Unmarshal(b, &rep) == nil && rep.LoadSeconds > 0 && alikeLists(rep.Requested, mods) {
			est.Load, est.PeakMB = secs(rep.LoadSeconds), rep.PeakMemoryMB
			est.Total = est.Load + time.Duration(n)*recordPerWindow
			return est
		}
	}
	return est
}

// alikeLists: neither list has over 20 Mods more than twice the other's.
func alikeLists(a, b int) bool { return max(a, b) <= 2*min(a, b)+20 }

// RecordStepLine is the progress line `archo mod-settings record` prints; ChildRecord reads it.
func RecordStepLine(s RecordStep) string {
	return strings.TrimSpace(fmt.Sprintf("%s%s %d/%d %s", recordStepPrefix, s.Phase, s.N, s.Of, s.Name))
}

const recordStepPrefix = "progress: settings-record "

// ReadRecordStep reads a RecordStepLine.
func ReadRecordStep(line string) (s RecordStep, ok bool) {
	rest, ok := strings.CutPrefix(line, recordStepPrefix)
	if !ok {
		return s, false
	}
	if n, _ := fmt.Sscanf(rest, "%s %d/%d", &s.Phase, &s.N, &s.Of); n != 3 {
		return s, false
	}
	if p := strings.SplitN(rest, " ", 3); len(p) == 3 {
		s.Name = p[2]
	}
	return s, true
}

// ChildRecord runs `archo mod-settings record` for envName in a hidden child process, as
// ChildLag runs the lag analysis; the result is LastRecording's.
func ChildRecord(ctx context.Context, exe, home, envName string, all bool, step func(RecordStep)) error {
	args := []string{"mod-settings", "record"}
	if all {
		args = append(args, "--all")
	}
	if envName != "" {
		args = append(args, "--env", envName)
	}
	return childStepsStop(ctx, exe, home, args, func(l string) bool {
		s, ok := ReadRecordStep(l)
		if ok && step != nil {
			step(s)
		}
		return ok
	}, true)
}
