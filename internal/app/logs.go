package app

import (
	"crypto/sha1"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/analyze"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/logs"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Attribution roles (06 §3).
const (
	RoleSource     = "source"
	RolePatcher    = "patcher"
	RoleDependency = "dependency"
	RoleMentioned  = "mentioned"
)

var roleRank = map[string]int{RoleSource: 0, RoleListModifier: 1, RolePatcher: 2, RoleDependency: 3, RoleMentioned: 4, RoleListed: 5}

// Attribution is one candidate mod of a cluster.
type Attribution struct {
	Instance string
	Role     string
	Evidence []string // "log harmony:Verse.Pawn.Tick#prefix …" etc.
}

// LogCluster is an attributed error cluster.
type LogCluster struct {
	*logs.Cluster
	Attr       []*Attribution
	Confidence string
	Why        string // explanation of the confidence
	Next       []string
	Checklist  []string
	Details    []string // class-specific facts (patch reasons, cross-reference providers …)
	// Near: the log messages just before and after the first occurrence ("Player.log:<line>
	// <message>"), the context agents otherwise grep the raw log for (G7 traces).
	Near    []string
	Finding *finding.Finding
	// From the companion log (06 §7): its file name, the first occurrence's time and
	// level; OnlyCompanion when Player.log does not have the entry at all.
	Companion     string    `json:",omitempty"`
	At            time.Time `json:",omitzero"`
	Level         string    `json:",omitempty"`
	OnlyCompanion bool      `json:",omitempty"`
	// ConsequenceOf: the ID of the cluster whose failed def file this one follows from;
	// Consequences and ConsequentLines count them on that cluster (06 §3).
	ConsequenceOf                 string `json:",omitempty"`
	Consequences, ConsequentLines int    `json:",omitempty"`
	// ListScan: the list the throwing loop enumerates and the enabled mods' code that changes
	// a comp list (loglistmod.go, 06 §2); nil when the rule does not apply.
	ListScan *ListScan `json:",omitempty"`
	// providerOff: a missing reference whose def an installed mod defines but is not
	// enabled. That mod is the reason, not a patcher on the stack (06 §3).
	providerOff bool
	// typeProvided: each missing type the message names → whether an enabled mod defines
	// it (not shadowed); providers: those mods. When every missing type has one, a patch
	// that only wraps a loader caller did not hide it (demoteLoaderPatchers, 06 §3).
	typeProvided map[string]bool
	providers    map[string]bool
	// wrapEv: Harmony evidence of a wrap that cannot lose a type: a postfix or finalizer,
	// or a void prefix, on a def-loader method that calls the type lookup (loaderCaller).
	wrapEv map[string]bool
	// missingTypes: types the log reports missing that no installed mod defines; the XML
	// naming them is searched for (refQuery.class, 06 §2).
	missingTypes []string
	// offTypes: types the XML loader reports missing that only Mods which are not enabled
	// define. The XML naming them is searched for too: its Mod needs the other one (06 §2).
	offTypes []string
	// olderCopy: an older copy of a library that loaded first explains what is missing.
	olderCopy bool
	// removed: a Mod's patch removes the def the cluster asks for.
	removed bool
	// Trace: the null trace's lines (logtrace.go, 06 §2); empty when it could not be decoded.
	Trace []string `json:",omitempty"`
	// wholeLog: a rule read lines after the first sample beyond its neighbours, so the
	// cluster's attribution can change as the log grows (attrMemo keeps no copy).
	wholeLog bool
}

// LogReport is an analysed log.
type LogReport struct {
	HasPhases bool          `json:",omitempty"`
	Phases    []*logs.Phase `json:",omitempty"`
	// GameMarks: the game's own new-game and save-load lines (logs.GameMark); test runs
	// place clusters without Monitor phases by them (20 §2).
	GameMarks    []*logs.Phase `json:",omitempty"`
	Path         string
	Label        string // "Player.log", "Player-prev.log" or "<text>"
	ModTime      time.Time
	Lines        int
	OmittedBytes int64 `json:",omitempty"`
	Trimmed      bool  `json:",omitempty"`
	Version      string
	// AnalysedAs is the major.minor the log was attributed against when it differs from
	// the environment's (EnvMM): the log's own version (06 §4).
	AnalysedAs, EnvMM string
	Clusters          []*LogCluster
	// LoadedSaves are the saves the run loaded ("Loading game from file <name> with mods"),
	// in order, each once (06 §3): the output says which are not in Saves/.
	LoadedSaves []string `json:",omitempty"`
	// Unanalysed counts the enabled mods (Core and DLC aside) whose content and assemblies
	// had not been analysed for the attributed version: their types and Harmony IDs could
	// not name them (06 §2).
	Unanalysed int `json:",omitempty"`
	// Companion is the companion log read with it (06 §7); CompanionBad its bad lines.
	Companion    string `json:",omitempty"`
	CompanionBad int    `json:",omitempty"`
	// CompanionNewer: the companion is a newer Monitor's log (schema above
	// logs.MonitorSchema), not read; logs.TooNewText.
	CompanionNewer string `json:",omitempty"`
	// RunOwn: attributed while the log's own run was the current list, unchanged (LogRun not
	// stale): once another list is current, or this one was edited, this stored report stays
	// the log's attribution instead of one made against a list that never ran (VM round W1
	// 2026-12-11: after switching lists a Steel error read Core again).
	RunOwn bool `json:",omitempty"`
	// Cursor marks how much of the log and its companion this report covers: get_log
	// since=<cursor> lists what is new after it (06 §6). Empty for pasted text.
	Cursor string `json:",omitempty"`
}

// LogPaths returns usable current and previous logs (06 §4). Check both locations,
// preferring this game's layout, independently: a foreign Player.log must not hide an
// owned Player-prev.log. --game-version changes analysis, never game ownership. A pre-1.7
// game never writes the 1.7 (Waylith) format, so such a file in its folder is another
// install's run even when RimArcho never launched that install (release 1.1.4 VM round:
// a stale 1.7 Logs/Player.log stood in for a deleted 1.6 Player.log).
func (a *App) LogPaths(st *LoadoutState) (cur, prev string) {
	root := st.Ix.Env.UserDataRoot
	if root == "" {
		return "", ""
	}
	// a -NoFileLog run RimArcho did not see end left its stub: the player's logs go back first
	a.restoreDefaultLogs(st.Ix.Env)
	dirs := []string{root, filepath.Join(root, "Logs")}
	if mm := env.MajorMinor(st.Ix.Env.GameVersion); mm != "" && !env.VersionLess(mm, "1.7") && samePath(root, a.DefaultUserData(st.Ix.Env.GameRoot)) {
		dirs[0], dirs[1] = dirs[1], dirs[0]
	}
	// macOS: the default folder's runs log outside it (env.GameLogDir); the header's data
	// folder (CheckLogOwner) keeps an own-folder 1.7 run's log from counting here.
	if d := a.gameLogDir(st.Ix.Env); d != "" && samePath(root, a.DefaultUserData(st.Ix.Env.GameRoot)) {
		dirs = append([]string{d}, dirs...)
	}
	waylith := isWaylith(st.Ix.Env)
	pick := func(name string) string {
		for _, dir := range dirs {
			p := filepath.Join(dir, name)
			if fi, err := os.Stat(p); err == nil && !fi.IsDir() && (waylith || !waylithLogFile(p)) && !noFileLogStub(p) && a.CheckLogOwner(st, p) == nil {
				return p
			}
		}
		return ""
	}
	cur, prev = pick("Player.log"), pick("Player-prev.log")
	// A -NoFileLog run's stub took Player.log and moved this folder's last run to
	// Player-prev.log (noFileLogStub): that is the last run, and the one before it is gone.
	if cur == "" && prev != "" && noFileLogStub(filepath.Join(filepath.Dir(prev), "Player.log")) {
		cur, prev = prev, ""
	}
	// An own-folder 1.7 run started directly writes its console to its own Player.log; one
	// started through Steam writes the default folder's Logs/ (03 §6.3): the newer of the two
	// is the last run's.
	if wc, wp := a.waylithDefaultLogs(st); wc != "" && (cur == "" || newerFile(wc, cur)) {
		cur, prev = wc, wp
	}
	return cur, prev
}

// newerFile: a was written after b.
func newerFile(a, b string) bool {
	fa, err := os.Stat(a)
	if err != nil {
		return false
	}
	fb, err := os.Stat(b)
	return err != nil || fa.ModTime().After(fb.ModTime())
}

// waylithDefaultLogs are the logs a 1.7+ (Waylith) game wrote for an own-folder
// environment: Waylith ignores -logfile and always writes the default folder's Logs/
// (03 §6.3). A file there counts only when the newest plan launch of any Waylith game
// before it was written is this environment's, so a default-folder sibling's, a pack's
// or another 1.7 install's run is never borrowed, and its header, when it names a data
// folder, must name this one. A pack's run reads it the same way
// (waylithRunLogs, RunLog).
func (a *App) waylithDefaultLogs(st *LoadoutState) (cur, prev string) {
	return a.waylithRunLogs(st.Ix.Env, st.Ix.Env.UserDataRoot, "")
}

// EnvPlayerLog is the Player.log `env list` shows for e (03 §3.3): the one in its user
// data folder, else, for an own-folder 1.7+ environment, the default folder's Logs/
// Player.log while its newest Waylith launch is e's own (waylithDefaultLogs).
func (a *App) EnvPlayerLog(e *env.Environment) string {
	if e.UserDataRoot == "" {
		return ""
	}
	if p := env.PlayerLog(e.UserDataRoot, e.GameVersion); p != "" {
		if cur, _ := a.waylithRunLogs(e, e.UserDataRoot, ""); cur != "" && newerFile(cur, p) {
			return cur // started through Steam after a direct run (LogPaths)
		}
		return p
	}
	if d := a.gameLogDir(e); d != "" && samePath(e.UserDataRoot, a.DefaultUserData(e.GameRoot)) {
		if p := filepath.Join(d, "Player.log"); fileExists(p) {
			return p
		}
	}
	cur, _ := a.waylithRunLogs(e, e.UserDataRoot, "")
	return cur
}

// gameLogDir is env.GameLogDir for e's game: where its default-folder runs log when that
// is not the user data folder (macOS), "" elsewhere.
func (a *App) gameLogDir(e *env.Environment) string {
	if env.GameLogDir(a.Detect, false) == "" {
		return "" // not macOS: no need to look which game it is
	}
	return env.GameLogDir(a.Detect, isWaylith(e))
}

// waylithLogDir is the folder every 1.7 game writes its log to, whatever its data folder
// (03 §6.3): the default user data folder's Logs/, on macOS env.GameLogDir.
func (a *App) waylithLogDir(e *env.Environment) string {
	if d := env.GameLogDir(a.Detect, true); d != "" {
		return d
	}
	return filepath.Join(a.DefaultUserData(e.GameRoot), "Logs")
}

// DefaultLogPath is where e's game writes the default folder's Player.log (06 §4: the
// path a missing log names): <user data>/Player.log, Logs/Player.log from 1.7, or the
// macOS log folder (env.GameLogDir).
func (a *App) DefaultLogPath(e *env.Environment) string {
	if d := a.gameLogDir(e); d != "" {
		return filepath.Join(d, "Player.log")
	}
	if isWaylith(e) {
		return filepath.Join(e.UserDataRoot, "Logs", "Player.log")
	}
	return filepath.Join(e.UserDataRoot, "Player.log")
}

// waylithRunLogs is waylithDefaultLogs for a run with data folder userData: e's own
// (pack "") or pack's. The launch that owns the file must be that run's: same data folder,
// and the same pack (none for e's list, then also e's launch).
func (a *App) waylithRunLogs(e *env.Environment, userData, pack string) (cur, prev string) {
	def := a.DefaultUserData(e.GameRoot)
	if def == "" || userData == "" || samePath(userData, def) || !isWaylith(e) {
		return "", ""
	}
	envs, err := a.Store.Envs()
	if err != nil {
		return "", ""
	}
	var ids []string
	for _, o := range envs {
		if isWaylith(o) {
			ids = append(ids, o.ID)
		}
	}
	owned := func(name string) string {
		p := filepath.Join(a.waylithLogDir(e), name)
		fi, err := os.Stat(p)
		if err != nil || fi.IsDir() || noFileLogStub(p) {
			return ""
		}
		// its header names the data folder that run used: the default folder's or an unknown
		// one's (the exe started by hand) is not this run's, whatever was launched last
		// (pre-release VM round 2026-12-23)
		if data, ok := waylithHeaderData(logHeader(p)); ok && (data == "" || !sameGameRoot(data, userData)) {
			return ""
		}
		r, err := a.Store.LaunchRecordBefore(ids, fi.ModTime())
		if err != nil || r == nil || !strings.EqualFold(r.Pack(), pack) || pack == "" && r.EnvID != e.ID || !samePath(r.UserDataRoot, userData) {
			return ""
		}
		return p
	}
	cur = owned("Player.log")
	if cur == "" {
		return "", "" // the previous run alone would be read as the last one
	}
	return cur, owned("Player-prev.log")
}

// isWaylith says whether e's game is 1.7 or later (Waylith.dll or its version, 20 §2).
func isWaylith(e *env.Environment) bool {
	if mm := env.MajorMinor(e.GameVersion); mm != "" && !env.VersionLess(mm, "1.7") {
		return true
	}
	_, err := os.Stat(filepath.Join(env.ProgramDir(e.GameRoot), "Waylith.dll"))
	return err == nil
}

type logCacheEntry struct {
	key string
	rep *LogReport
}

// DropLogCaches forgets the parsed log report and the problem set built with it; the next
// read takes the stored report from the database again (the GUI calls it when the player
// leaves Can it run or Game log, 17 §7.3).
func (a *App) DropLogCaches() {
	a.logCache = nil
	a.prCache, a.prKey = nil, ""
}

// DropPlanProblems forgets every plan's problem set (PlanProblems, the home page's counts).
func (a *App) DropPlanProblems() { a.planPS = nil }

// ErrLogNotCached: a cache-only read found no stored report for the log as it is now.
var ErrLogNotCached = errors.New("log not analysed yet")

// logCacheVersion invalidates stored reports when attribution changes.
// 7: both the companion log (dev, 4) and the G1/G7 attribution rules (master, 6); 8: no
// nearby messages for entries only the companion log has; 9: observed phase boundaries
// and counts from both logs; 10: a left-out provider of a missing def before patchers;
// 11: texture and assembly providers in the shared mod folders (Store.InstanceFiles); 12: known
// noise (logs.ClassNoise) and its note; "assemblies not analysed yet" instead of "no enabled mod
// defines it" (Unanalysed); 13: a missing type's XML referrer, nearest types, a same-name DLL that
// loads first; consequences of a def file that failed to load (06 §2, §3); stack-less
// "Tried to" errors, the game-error class and the lord rule; 14: Unity-format stack frames,
// HugsLib upload headers skipped (06 §1); 15: XML Extensions blocks in 1.7 logs, any
// "[Mod] Ns.PatchOperation…(" block line a patch failure; 16: a pawn's name in "Exception
// ticking …" errors normalised, one cluster for all pawns; 17: the game's new-game and
// save-load lines (GameMarks, 20 §2); 18: a texture-missing cluster says
// "rendering only", the saves the run loaded are recorded (LoadedSaves), and a mentioned mod is
// no subject of the cluster's finding (06 §3); 19: frames keep their IL offset and
// constructor frames their type, the null trace (who passed the null; the thrower a patcher),
// Lord.AddPawn call sites, same-role candidates ordered by evidence (06 §2, §3); 20: list modifiers of "Collection
// was modified" and comp-list tick crashes, Harmony patches on callers listed only, no
// --target suggestion for TargetMethod() patches (06 §2, §3); 21: native Linux paths;
// 22: audio and other asset paths in stable finding keys and attribution on both platforms.
// 23: isolated log ownership ignores later redirected sibling and pack launches.
// 24: 1.7 caller frames that name a source file ("[0x6] in <file>:<line>") (06 §1).
// 25: bounded windows and compact repeated entries (06 §1).
// 26: running code belongs to the enabled Mod that ships it; a saved reference's reader is no
// source, nor a Mod that reports a failure in another Mod's assembly; older library copies;
// who asks for or lost a missing type; errors that follow from a def's empty field, worker
// class or think tree (06 §2, §3).
// 27: who asks for a lost type or member; defs that patches removed or changed and failed def
// checks; what the message says about whose error it is; the Mod that names a missing texture;
// more errors that follow from a def with an empty field (06 §3).
const logCacheVersion = 27

// AnalyzeLog parses and attributes a log file. The report is cached in memory and in the
// database, keyed by path, size and mtime plus the attribution inputs (logInputKey), so a
// new process does not parse and attribute an unchanged log again.
func (a *App) AnalyzeLog(path string) (*LogReport, error) { return a.analyzeLog(path, false) }

// CachedLog returns the stored report of a log without parsing it (ErrLogNotCached if the
// log or the attribution inputs changed since it was stored).
func (a *App) CachedLog(path string) (*LogReport, error) { return a.analyzeLog(path, true) }

func (a *App) analyzeLog(path string, cacheOnly bool) (*LogReport, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	if err := a.CheckLogOwner(st, path); err != nil {
		return nil, err
	}
	if cacheOnly {
		size, mtime, ok := a.Store.LogCacheStamp(path)
		if !ok || size != fi.Size() || mtime != fi.ModTime().UnixNano() {
			return nil, ErrLogNotCached
		}
	}
	compPath := CompanionFor(path)
	key := fmt.Sprintf("%s|%d|%d|%s|%s|%s", path, fi.Size(), fi.ModTime().UnixNano(), a.Store.ChangeKey(), a.GameVersion, companionKey(compPath))
	if a.logCache != nil && a.logCache.key == key && !a.fullLogReads {
		return a.logCache.rep, nil
	}
	rep := &LogReport{Path: path, Label: filepath.Base(path), ModTime: fi.ModTime()}
	var lf *logs.File
	var mark logMark
	var grow *growFile
	defer func() {
		if grow != nil {
			grow.mu.Unlock()
		}
	}()
	row, _ := a.Store.LogCache(path)
	fresh := row != nil && row.Size == fi.Size() && row.MTime == fi.ModTime().UnixNano() && !a.fullLogReads
	switch {
	case fresh:
		rep.Version = row.Version
	case cacheOnly:
		return nil, ErrLogNotCached
	default:
		if lf, mark, grow, err = a.readLogAt(path, fi); err != nil {
			return nil, err
		}
		rep.Version = lf.Version
	}
	// whether the log's run is the current list as it is now: its attribution is then the
	// run's own (LogReport.RunOwn)
	run := a.logRun(st, path, rep.Version, rep.ModTime)
	own := !run.Stale() && !run.Unknown
	shown := st.Ix // the index the report is shown with (envLinkedIDs)
	st, restore, err := a.logState(st, rep)
	if err != nil {
		return nil, err
	}
	defer restore()
	inputs := a.logInputKey(st)
	ik := inputs + "|" + companionKey(compPath)
	if fresh {
		if stored := storedReport(row, ik, run); stored != nil {
			stored.Path, stored.Label, stored.ModTime = rep.Path, rep.Label, rep.ModTime
			envLinkedIDs(shown, stored)
			a.logCache = &logCacheEntry{key: key, rep: stored}
			return stored, nil
		}
	}
	if cacheOnly {
		return nil, ErrLogNotCached
	}
	if lf == nil {
		if lf, mark, grow, err = a.readLogAt(path, fi); err != nil {
			return nil, err
		}
	}
	rep.Lines, rep.OmittedBytes, rep.Trimmed = lf.Lines, lf.OmittedBytes, lf.Trimmed
	fails, _ := readLogFailures(path, mark.size)
	var comp *logs.Companion
	cur := LogCursor{Size: mark.size, Sum: mark.sum}
	if compPath != "" {
		var cm logMark
		var release func()
		if a.fullLogReads {
			comp, cm = readCompanion(compPath, -1)
		} else if comp, cm, release = readCompanionGrowing(compPath, grow != nil); release != nil {
			defer release()
		} else {
			comp, cm = readCompanion(compPath, -1)
		}
		if comp != nil {
			rep.Companion, rep.CompanionBad = filepath.Base(compPath), comp.BadLines
			if comp.TooNew > 0 {
				rep.CompanionNewer = logs.TooNewText
			}
			cur.CompSize, cur.CompSum = cm.size, cm.sum
		}
	}
	if logs.NewerMonitorSchema(path) > 0 {
		// The file read is itself a newer Monitor's log: its lines are not Player.log's.
		rep.Companion, rep.CompanionNewer = filepath.Base(path), logs.TooNewText
	}
	rep.Cursor = cur.String()
	only := companionOnly(lf, comp)
	var memo *attrMemo
	if grow != nil {
		if grow.memo == nil {
			grow.memo = &attrMemo{}
		}
		memo = grow.memo
		memo.base = inputs + "|" + compPath
	}
	if err := a.attribute(st, rep, lf, fails, comp, memo); err != nil {
		return nil, err
	}
	for _, lc := range rep.Clusters {
		if only[lc.First] {
			lc.OnlyCompanion = true
			lc.Details = append(lc.Details, "only in "+filepath.Base(compPath)+": Player.log does not have it (the game may have stopped logging)")
		}
	}
	rep.RunOwn = own
	envLinkedIDs(shown, rep)
	a.logCache = &logCacheEntry{key: key, rep: rep}
	if b, err := json.Marshal(rep); err == nil {
		a.Store.PutLogCache(&store.LogCache{Path: path, Size: fi.Size(), MTime: fi.ModTime().UnixNano(), Version: rep.Version, InputKey: ik, Report: b})
	}
	return rep, nil
}

// storedReport is the stored report of an unchanged log file when it still serves: made
// with the same attribution inputs (ik), or attributed against the log's own run's list
// (RunOwn) while another list is current or that list was edited since (06 §4). nil: attribute
// the log again.
func storedReport(row *store.LogCache, ik string, run *LogRun) *LogReport {
	var stored LogReport
	if err := json.Unmarshal(row.Report, &stored); err != nil {
		return nil
	}
	if row.InputKey == ik || stored.RunOwn && (run.OtherRun || run.Changed) {
		return &stored
	}
	return nil
}

// logInputKey fingerprints what attribution reads besides the log: the game version, the
// analysis run, the enabled list and every installed mod (identity, snapshot, names, folder).
func (a *App) logInputKey(st *LoadoutState) string {
	h := sha1.New()
	fmt.Fprintf(h, "v%d|%s|%s|", logCacheVersion, a.GameVersion, st.GameMM())
	// Not the run's id alone: a new run of the same slot replaces the old row and SQLite
	// gives it the same id again (VM 2026-11-10: after `archo analyze` the log still said
	// two new Mods were not analysed and blamed another Mod).
	if s, err := a.Analysis(st); err == nil && s.Run != nil {
		fmt.Fprintf(h, "a%d.%s.%d.%d|", s.Run.ID, s.Run.RunKey, s.Run.Started.UnixNano(), s.Run.Finished.UnixNano())
	}
	for _, e := range st.List {
		fmt.Fprintf(h, "%s;", e.Instance)
	}
	var mods []string
	for _, m := range st.Ix.Mods {
		if m.TombstoneAt.IsZero() {
			mods = append(mods, fmt.Sprintf("%s %d %s %s %s %s", m.ID, m.SnapID, m.Name, m.Alias, m.PackageID, gamePath(st.Ix, m)))
		}
	}
	sort.Strings(mods)
	for _, m := range mods {
		fmt.Fprintf(h, "|%s", m)
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

// AnalyzeLogText attributes a pasted stack trace or log excerpt.
func (a *App) AnalyzeLogText(text string) (*LogReport, error) {
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	lf, err := logs.Parse(strings.NewReader(text))
	if err != nil {
		return nil, err
	}
	rep := &LogReport{Label: "<text>", Lines: lf.Lines, Version: lf.Version}
	st, restore, err := a.logState(st, rep)
	if err != nil {
		return nil, err
	}
	defer restore()
	return rep, a.attribute(st, rep, lf, nil, nil, nil)
}

// LogMM is the game major.minor a log was written by ("" if it does not say).
func LogMM(version string) string { return env.MajorMinor(version) }

// logState switches attribution to the log's own game version when it differs from the
// environment's and no --game-version was given (06 §4). restore undoes it.
func (a *App) logState(st *LoadoutState, rep *LogReport) (*LoadoutState, func(), error) {
	mm := LogMM(rep.Version)
	if a.GameVersion != "" || mm == "" || mm == st.GameMM() {
		return st, func() {}, nil
	}
	prev := a.GameVersion
	rep.AnalysedAs, rep.EnvMM = mm, st.GameMM()
	a.GameVersion = mm
	restore := func() { a.GameVersion = prev; a.Store.MM = st.GameMM() }
	s2, err := a.Loadout()
	if err != nil {
		restore()
		return nil, nil, err
	}
	return s2, restore, nil
}

// EnsureLogAnalysis brings the analysis for a log's own game version up to date when it
// differs from the environment's, so patch failures can be matched to the simulation.
func (a *App) EnsureLogAnalysis(st *LoadoutState, version string, progress func(string)) error {
	mm := LogMM(version)
	if a.GameVersion != "" || mm == "" || mm == st.GameMM() {
		return nil
	}
	a.GameVersion = mm
	defer func() { a.GameVersion = ""; a.Store.MM = st.GameMM() }()
	_, err := a.EnsureAnalysis(progress)
	return err
}

// TextLogVersion is LogVersionOf for pasted text.
func TextLogVersion(text string) string {
	if len(text) > 64<<10 {
		text = text[:64<<10]
	}
	lf, err := logs.Parse(strings.NewReader(text))
	if err != nil {
		return ""
	}
	return lf.Version
}

// LogVersionOf reads the game version a log file names in its first lines.
func LogVersionOf(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	lf, err := logs.Parse(io.LimitReader(f, 64<<10))
	if err != nil {
		return ""
	}
	return lf.Version
}

type attrCtx struct {
	a        *App
	st       *LoadoutState
	byName   map[string][]*store.Mod // display name (lower) → active mods
	byPkg    map[string][]*store.Mod
	dirs     []dirOwner
	typeMemo map[string][]string
	ranMemo  map[string][]string // type → ran
	idMemo   map[string][]string
	defMemo  map[string][]analyze.DefFact // "n|" / "N|" + name → DefsNamed
	fileDefs map[string][]analyze.DefFact // def file name → the enabled Mods' defs in it (loadFileDefs)
	run      *store.Analysis
	fails    map[string]*analyze.PatchFact // FailKey(game path, desc) → fact
	byXPath  map[string][]*analyze.PatchFact
	comp     *logs.Companion     // nil without a companion log
	roMemo   map[string]roUse    // reflectionOnly, once per log
	libMemo  map[string]string   // type → the one DLL file name its owners ship it in
	asmMemo  map[string][]string // assembly base name (lower) → enabled mods loading it
	lf       *logs.File          // the whole log (neighbouring lines)
	// unanalysed: enabled non-official mods without analysed content (LogReport.Unanalysed).
	unanalysed int

	// dllMemo: DLL file name (lower) → the enabled mods' copies (shadowing).
	dllMemo   map[string][]*store.AssemblyRow
	trace     *traceCtx       // assemblies the null trace read (logtrace.go)
	patchMemo *patchIndex     // what the patches touched (logpatched.go)
	builtMemo map[string]bool // instance → other Mods build on it (logrefs.go)
	// dynMemo: instance → its patch classes with a target chosen at run time (loglistmod.go).
	dynMemo map[string]map[string]bool
	// refErr: the reference index a cluster needs is not there yet (ErrRefIndexBuilding);
	// the report is then given up, never made or kept without its referrers.
	refErr error
}

// notAnalysed qualifies a "nothing defines it" detail: when some enabled mods were never
// analysed, their types are unknown, so the absence says nothing about them (06 §2).
func (cx *attrCtx) notAnalysed() string {
	if cx.unanalysed == 0 {
		return ""
	}
	return "assemblies not analysed yet (" + EnabledMods(cx.unanalysed) + ")"
}

// EnabledMods is "1 enabled mod" or "N enabled mods".
func EnabledMods(n int) string {
	if n == 1 {
		return "1 enabled mod"
	}
	return fmt.Sprintf("%d enabled mods", n)
}

// unanalysedMods counts the enabled mods, Core and DLC aside, that have no analysed
// content for the version attributed against.
func (a *App) unanalysedMods(st *LoadoutState) int {
	keys, err := a.Store.ContentKeys()
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range st.List {
		m := st.Ix.ByID[e.Instance]
		if m == nil || strings.HasPrefix(strings.ToLower(m.PackageID), "ludeon.rimworld") {
			continue
		}
		if keys[m.ID] == "" {
			n++
		}
	}
	return n
}

type dirOwner struct {
	dir string // lower case, with trailing separator
	id  string
}

// attribute attributes lf's clusters into rep. memo, for a growing log, keeps each cluster's
// attribution between reads (logmemo.go); nil attributes every cluster.
func (a *App) attribute(st *LoadoutState, rep *LogReport, lf *logs.File, fails []analyze.LogFailure, comp *logs.Companion, memo *attrMemo) error {
	rep.HasPhases = lf.HasPhases || comp != nil && comp.HasPhases
	rep.Phases = lf.Phases
	rep.GameMarks = lf.GameMarks
	if comp != nil && comp.HasPhases {
		rep.Phases = comp.Phases
		for _, p := range lf.Phases {
			if p.Index <= len(comp.Phases) {
				cp := comp.Phases[p.Index-1]
				if cp.Name == p.Name {
					p.At, p.Save = cp.At, cp.Save
				}
			}
		}
	}
	cx := &attrCtx{a: a, st: st, byName: map[string][]*store.Mod{}, byPkg: map[string][]*store.Mod{}, typeMemo: map[string][]string{}, ranMemo: map[string][]string{}, idMemo: map[string][]string{}, defMemo: map[string][]analyze.DefFact{}, libMemo: map[string]string{}, lf: lf, comp: comp}
	for _, e := range st.List {
		m := st.Ix.ByID[e.Instance]
		if m == nil {
			continue
		}
		// The game prints the About.xml name; an alias is the player's own name for it.
		for _, n := range uniq(strings.ToLower(m.Name), strings.ToLower(m.Alias)) {
			cx.byName[n] = append(cx.byName[n], m)
		}
		cx.byPkg[strings.TrimSuffix(strings.ToLower(m.PackageID), "_steam")] = append(cx.byPkg[strings.TrimSuffix(strings.ToLower(m.PackageID), "_steam")], m)
	}
	for _, m := range st.Ix.Mods {
		if !m.TombstoneAt.IsZero() {
			continue
		}
		for _, d := range []string{st.Ix.ModDir(m), gamePath(st.Ix, m)} {
			if d != "" {
				cx.dirs = append(cx.dirs, dirOwner{strings.ToLower(filepath.Clean(d)) + string(os.PathSeparator), m.ID})
			}
		}
	}
	sort.Slice(cx.dirs, func(i, j int) bool { return len(cx.dirs[i].dir) > len(cx.dirs[j].dir) })
	if s, err := a.Analysis(st); err == nil && s.Run != nil {
		cx.run = s.Run
		if pf, err := a.Store.PatchFacts(s.Run.ID, store.PatchFilter{FailedOnly: true}); err == nil {
			cx.fails = map[string]*analyze.PatchFact{}
			cx.byXPath = map[string][]*analyze.PatchFact{}
			for _, p := range pf {
				if p.Leaf != "" {
					cx.byXPath[p.Leaf] = append(cx.byXPath[p.Leaf], p)
				}
				if m := st.Ix.ByID[p.Instance]; m != nil {
					for _, root := range []string{gamePath(st.Ix, m), st.Ix.ModDir(m)} {
						cx.fails[analyze.FailKey(filepath.Join(root, filepath.FromSlash(p.File)), p.Desc)] = p
					}
				}
			}
		}
	}
	a.Store.MM = st.GameMM()
	cx.unanalysed = a.unanalysedMods(st)
	rep.Unanalysed = cx.unanalysed
	// Map the multi-line patch-failure records (file + description) onto entries by line.
	failAt := map[string]analyze.LogFailure{}
	for _, f := range fails {
		failAt[f.Mod+"|"+strings.SplitN(f.Desc, "\n", 2)[0]] = f
	}
	cx.clusters(rep, lf, comp, fails, failAt, memo)
	if cx.refErr != nil {
		return cx.refErr
	}
	cx.consequences(rep)
	rep.LoadedSaves = logLoadedSaves(lf)
	for _, lc := range rep.Clusters {
		// A missing texture affects drawing only; say so on every such cluster, not only on the
		// one whose own mod's code asks for it (ownArtNote says it in its own words).
		if lc.Class == logs.ClassTexture && !slices.Contains(lc.Details, ownArtNote) {
			lc.Details = append(lc.Details, renderingOnlyNote)
		}
		// Source searches cover the cluster's candidates, not every enabled mod (05 §5.4).
		if rep.HasPhases {
			lc.Phases = logs.CompletePhaseCounts(lc.Phases, lc.Count)
			if lc.Phase == nil {
				lc.Phase = logs.UnknownPhase
			}
		}
		in := ""
		for i, at := range lc.Attr {
			if i == 4 || at.Role == RoleListed {
				break
			}
			in += " --in " + cx.st.Ix.Ref(at.Instance)
		}
		if in == "" {
			in = " --implicated"
		}
		for i, n := range lc.Next {
			lc.Next[i] = strings.Replace(n, " "+inPlaceholder, in, 1)
		}
		lc.Finding = cx.toFinding(lc)
	}
	return nil
}

// clusters attributes each cluster of lf into rep: from memo when its inputs are unchanged,
// else by the rules, then the referrer and texture searches for those that need them.
func (cx *attrCtx) clusters(rep *LogReport, lf *logs.File, comp *logs.Companion, fails []analyze.LogFailure, failAt map[string]analyze.LogFailure, memo *attrMemo) {
	var qs []*refQuery
	if memo != nil {
		memo.begin(memo.base + "|" + memoInputs(lf, comp, fails, cx.unanalysed, cx.a.GameVersion, rep.AnalysedAs))
	}
	at := make(map[*logs.Entry]int, len(lf.Entries))
	for i, e := range lf.Entries {
		at[e] = i
	}
	var fresh []*LogCluster
	var sums []uint64
	keys := map[string]bool{}
	var cm *logs.ClusterMemo
	if memo != nil {
		cm = &memo.clusters
	}
	for _, c := range logs.ClustersMemo(lf, logs.HintFromMemo(comp, cm), cm) {
		i, ok := at[c.First]
		if !ok {
			i = -1
		}
		near := nearMessagesAt(lf, i)
		var sum uint64
		if memo != nil {
			sum = clusterSum(c, near, comp.LookupMemo(c.First.Message, cm))
			keys[c.Key] = true
			if lc := memo.get(c.Key, sum); lc != nil {
				lc.First = c.First // equal content; this read's entry (companionOnly finds it by pointer)
				rep.Clusters = append(rep.Clusters, lc)
				continue
			}
		}
		lc := &LogCluster{Cluster: c}
		lc.Near = near
		cx.attributeCluster(lc, failAt)
		if q := referrerQuery(lc); q != nil {
			qs = append(qs, q)
		}
		if q := lostQuery(lc); q != nil {
			qs = append(qs, q)
		}
		rep.Clusters = append(rep.Clusters, lc)
		if memo != nil {
			fresh, sums = append(fresh, lc), append(sums, sum)
		}
	}
	qs = append(qs, cx.nullClasses(rep.Clusters)...)
	if len(qs) > 0 {
		cx.referrers(qs)
		cx.textureProviders(qs)
	}
	if cx.refErr != nil {
		return // before memo keeps any of them
	}
	if memo != nil {
		for i, lc := range fresh {
			if !lc.wholeLog {
				memo.put(lc.Key, sums[i], lc)
			}
		}
		memo.keep(keys)
	}
}

const inPlaceholder = "<in>"

// ImplicatedMods are the mods the newest log and the current problems point at: the
// candidates of the problem log's error clusters, else the subjects of Harmony warnings.
// MCP source searches default to them (05 §5.4).
func (a *App) ImplicatedMods(st *LoadoutState) []string {
	seen := map[string]bool{}
	var out []string
	addID := func(id string) {
		if id != "" && !seen[id] && st.Ix.ByID[id] != nil {
			seen[id] = true
			out = append(out, id)
		}
	}
	if p := a.ProblemLog(st); p != "" {
		if rep, err := a.AnalyzeLog(p); err == nil {
			for _, lc := range rep.Clusters {
				if logs.Informational(lc.Class) {
					continue
				}
				for _, at := range lc.Attr {
					if at.Role != RoleListed { // a patch on a caller only (06 §3)
						addID(at.Instance)
					}
				}
			}
		}
	}
	if len(out) == 0 {
		if ps, err := a.Problems(false, nil); err == nil {
			for _, p := range ps.List {
				if p.Layer == "harmony" && p.Severity != finding.Info {
					for _, s := range p.Subjects {
						addID(finding.InstID(s))
					}
				}
			}
		}
	}
	return out
}

// gamePath is where the game sees an instance (the source root + folder, links unresolved).
func gamePath(ix *Index, m *store.Mod) string {
	if s := ix.Source(m.SourceID); s != nil {
		return filepath.Join(s.Root, m.Rel)
	}
	return ""
}

func (lc *LogCluster) add(inst, role, ev string) {
	for _, x := range lc.Attr {
		if x.Instance == inst {
			if roleRank[role] < roleRank[x.Role] {
				x.Role = role
			}
			for _, e := range x.Evidence {
				if e == ev {
					return
				}
			}
			x.Evidence = append(x.Evidence, ev)
			return
		}
	}
	lc.Attr = append(lc.Attr, &Attribution{Instance: inst, Role: role, Evidence: []string{ev}})
}

// Owners are the candidates that may carry the cluster as their own problem: every role
// but mentioned. A mod only named in the message or a lower frame is not blamed by the
// problem list, Mod details or a test run's mods (06 §3).
func (lc *LogCluster) Owners() []*Attribution {
	var out []*Attribution
	for _, at := range lc.Attr {
		if at.Role != RoleMentioned && at.Role != RoleListed {
			out = append(out, at)
		}
	}
	return out
}

// ListRank orders the cluster list by how much a row matters (06 §3): errors that stop code
// (exception, harmony-stack, xml-load) first, then the other warnings, then a missing
// texture, which affects drawing only, then informational clusters. Cluster IDs keep
// their order of first appearance; only the list is sorted.
func (lc *LogCluster) ListRank() int {
	switch {
	case logSeverity[lc.Class] == finding.Error:
		return 0
	case lc.Class == logs.ClassTexture:
		return 2
	case logSeverity[lc.Class] == finding.Warning:
		return 1
	}
	return 3
}

// ListOrder is the clusters in list order: ListRank, then order of first appearance.
func ListOrder(cs []*LogCluster) []*LogCluster {
	out := slices.Clone(cs)
	sort.SliceStable(out, func(i, j int) bool { return out[i].ListRank() < out[j].ListRank() })
	return out
}

// whyProviderOff explains a likely cluster led by a mod left out of the list.
const whyProviderOff = "a mod that defines it is installed but not enabled"

// order sorts the candidates by role (06 §3). A save or def that names a def of a mod
// left out of the list: that mod comes before whoever only patched the code that read it
// (VM run 2026-10-28: Vanilla Expanded Framework's Pawn.ExposeData patch was blamed for
// missing hair). Within a role the strongest evidence comes first (evidenceRank), then the
// order the rules found them.
func (lc *LogCluster) order() {
	rank := func(role string) int {
		if lc.providerOff && role == RoleDependency {
			return roleRank[RolePatcher]
		}
		if lc.providerOff && role == RolePatcher {
			return roleRank[RoleDependency]
		}
		return roleRank[role]
	}
	sort.SliceStable(lc.Attr, func(i, j int) bool {
		ri, rj := rank(lc.Attr[i].Role), rank(lc.Attr[j].Role)
		if ri != rj {
			return ri < rj
		}
		return evidenceRank(lc.Attr[i]) < evidenceRank(lc.Attr[j])
	})
}

func (lc *LogCluster) next(cmds ...string) {
	for _, c := range cmds {
		dup := false
		for _, n := range lc.Next {
			dup = dup || n == c
		}
		if !dup {
			lc.Next = append(lc.Next, c)
		}
	}
}

// typeOrDeclaring is ran, falling back to the declaring type of a Type.Method name.
func (cx *attrCtx) typeOrDeclaring(t string) []string {
	ids := cx.ran(t)
	if len(ids) == 0 {
		if i := strings.LastIndexByte(t, '.'); i > 0 {
			ids = cx.ran(t[:i])
		}
	}
	return ids
}

// ran is types for code the log shows running (a stack frame, a patch, a type that failed to
// initialise): the game loads the enabled Mods' assemblies only, so an installed Mod that is
// not enabled and ships the same type did not run it (06 §3). When only such a Mod has the
// type, enabled Mods that ship an assembly of the same name ran another version of it. With
// neither, the log may be from before the player switched the Mod off: then the owners stand.
func (cx *attrCtx) ran(t string) []string {
	if r, ok := cx.ranMemo[t]; ok {
		return r
	}
	ids := cx.enabledFirst(cx.types(t))
	if lib := cx.libMemo[t]; lib != "" && len(ids) > 0 && cx.st.Position(ids[0]) == 0 {
		if on := cx.assemblyOwners(strings.TrimSuffix(lib, path.Ext(lib))); len(on) > 0 {
			ids = on
		}
	}
	cx.ranMemo[t] = ids
	return ids
}

func (cx *attrCtx) enabledFirst(ids []string) []string {
	var on []string
	for _, id := range ids {
		if cx.st.Position(id) > 0 {
			on = append(on, id)
		}
	}
	if len(on) == 0 {
		return ids
	}
	return on
}

func (cx *attrCtx) types(t string) []string {
	if r, ok := cx.typeMemo[t]; ok {
		return r
	}
	var out []string
	files, on := map[string]bool{}, map[string]bool{}
	if owners, err := cx.a.Store.TypeOwners(t); err == nil {
		for _, o := range owners {
			if cx.st.Position(o[0]) > 0 || cx.st.Ix.ByID[o[0]] != nil {
				out = append(out, o[0])
				f := strings.ToLower(path.Base(filepath.ToSlash(o[1])))
				files[f] = true
				if cx.st.Position(o[0]) > 0 {
					on[f] = true
				}
			}
		}
	}
	if len(on) > 0 { // the copies that ran decide what the library is called
		files = on
	}
	out = uniqStr(out)
	cx.typeMemo[t] = out
	if len(files) == 1 {
		for f := range files {
			cx.libMemo[t] = f
		}
	}
	return out
}

// library is the DLL file name when a type comes from a library that several enabled mods
// ship under the same name (LunarFramework.dll in every Lunar mod): a frame in it does not
// say which of them is at fault (log corpus).
func (cx *attrCtx) library(t string) string {
	n := 0
	for _, id := range cx.ran(t) {
		if cx.st.Position(id) > 0 {
			n++
		}
	}
	if n < 2 {
		return ""
	}
	return cx.libMemo[t]
}

func (cx *attrCtx) harmonyOwners(p logs.Patch) ([]string, string) {
	if ids := cx.ran(p.PatchType); len(ids) > 0 {
		return ids, "type " + p.PatchType
	}
	if r, ok := cx.idMemo[p.Owner]; ok {
		return r, "Harmony ID " + p.Owner
	}
	var out []string
	if ids, err := cx.a.Store.HarmonyIDOwners(p.Owner); err == nil {
		out = ids
	}
	for _, m := range cx.byPkg[strings.ToLower(p.Owner)] {
		out = append(out, m.ID)
	}
	out = cx.enabledFirst(uniqStr(out))
	cx.idMemo[p.Owner] = out
	return out, "Harmony ID " + p.Owner
}

// folderOwner maps a path from another machine (a shared log) to an active mod by its folder:
// …\workshop\content\294100\<id>\… or …\Mods\<folder>\… ([Rimworld_dir]\Mods\… after HugsLib's
// redaction).
func (cx *attrCtx) folderOwner(path string) (string, string) {
	m := modFolderRe.FindStringSubmatch(path)
	if m == nil {
		return "", ""
	}
	for _, e := range cx.st.List {
		if mod := cx.st.Ix.ByID[e.Instance]; mod != nil && strings.EqualFold(filepath.Base(filepath.FromSlash(mod.Rel)), m[1]) {
			return mod.ID, filepath.ToSlash(m[2])
		}
	}
	return "", ""
}

func (cx *attrCtx) dirOwner(path string) (string, string) {
	p := strings.ToLower(filepath.Clean(strings.ReplaceAll(path, "/", string(os.PathSeparator))))
	for _, d := range cx.dirs {
		if strings.HasPrefix(p, d.dir) {
			return d.id, filepath.ToSlash(path[len(d.dir):])
		}
	}
	return "", ""
}

var (
	bracketRe = regexp.MustCompile(`^(?:<color=[^>]*>)?\[([^\]]{2,80})\](?:</color>)?`)
	xmlExtRe  = regexp.MustCompile(`^Verse\.PatchOperation\w*\(xpath="(.*)"\): Failed`)
	// An apostrophe belongs to a folder's name (D:\Games\Bob's Mods\X\Defs\a.xml).
	winPathRe = regexp.MustCompile(`[A-Za-z]:[\\/][^"<>|\r\n]*?\.(?:xml|dll|png|txt|mp3|ogg|wav|dds|jpg|jpeg|tga|asset|bundle)`)
	// A native Linux path starts after a boundary, so a relative Defs/a/b.xml and a URL
	// are not cut into absolute paths. Spaces inside a path belong to the path.
	unixPathRe   = regexp.MustCompile(`(?:^|[\s"'(\[=])/[^"<>|\r\n]*?\.(?:xml|dll|png|txt|mp3|ogg|wav|dds|jpg|jpeg|tga|asset|bundle)`)
	xrefRe       = regexp.MustCompile(`No ([\w.]+) named (\S+) found to give to (\S+)|cross-reference to ([\w.]+) named (\S+)|reference to ([\w.]+) named (\S+)`)
	forDefRe     = regexp.MustCompile(` for def '([^']+)'`)
	ctxDefNameRe = regexp.MustCompile(`(?:Context|Full node): [\s\S]*?<defName>([^<\s]+)</defName>`)
	parentRe     = regexp.MustCompile(`Could not find parent node named "([^"]+)"`)
	thinkKeyRe   = regexp.MustCompile(`^Config error in (\S+): Two ThinkNodes have the same unique save key`)
	ctxNameRe    = regexp.MustCompile(`(?:Context|Full node): <\w+[^>]*\bName="([^"]+)"`)
	// A bare name counts only before " from node": the game's wording for a Class="…" it cannot
	// resolve (VM round 2026-11-05: Class="PatchOperationConditionl" in a patch).
	missingTypeRe = regexp.MustCompile(`Could not find (?:a )?type (?:named )?(?:([A-Za-z_][\w.+]*\.[\w+]+)|([A-Za-z_]\w*) from node)|expected class '([^']+)'`)
	blockRe       = regexp.MustCompile(`^\[(.+?)\] Verse\.PatchOperation`)
	modFolderRe   = regexp.MustCompile(`(?i)[\\/](?:294100|Mods)[\\/]([^\\/]+)[\\/](.+)$`)
	wanterRe      = regexp.MustCompile(`found to give to ([\w.]+Def) ([^\s(]+)`)
	// "Tried to add pawn X to lord with lord jobA but this pawn is already a member of lord with lord jobB."
	lordAddRe = regexp.MustCompile(`^Tried to add pawn .* to lord with lord job ?\S+ but this pawn is already a member of lord`)
	typeTokRe = regexp.MustCompile(`\b([A-Za-z_]\w*(?:\.[A-Za-z_]\w*)+)\b`)
	// DefDatabase.GetNamed: "Failed to find Verse.ThingDef named X. There are N defs of this type loaded."
	getNamedRe = regexp.MustCompile(`^Failed to find ([\w.]+Def) named ([^\s.]+(?:\.[^\s.]+)*)\. There are`)
	texPathRe  = regexp.MustCompile(`^Could not load Texture2D at '([^']+)'|^Failed to find any textures at (\S+) while constructing`)
	multiRe    = regexp.MustCompile(`^(.+)_(?:north|south|east|west)m?$`)
	asmDepRe   = regexp.MustCompile(`Cannot resolve dependency to assembly '([^',]+)`)
	// "Could not resolve reference to object with loadID X of type T. … curParent=NS.Holder …"
	curParentRe = regexp.MustCompile(`curParent=([A-Za-z_][\w+]*(?:\.[A-Za-z_][\w+]*)+)`)
	loadIDRe    = regexp.MustCompile(`loadID (\S+) of type (\S+?)\.? Was`)
	shaderRe    = regexp.MustCompile(`with Shader '([^']+)' doesn't have a texture property '_MainTex'`)
	fieldErrRe  = regexp.MustCompile(`^XML error: <([\w.]+)>([^<]{0,200})</[\w.]+> doesn't correspond to any field in type`)
)

// xrefName reads the missing def's type and name from a cross-reference, save-load reference
// or DefDatabase.GetNamed message.
func xrefName(msg string) (typ, name string, ok bool) {
	if m := xrefRe.FindStringSubmatch(msg); m != nil {
		return m[1] + m[4] + m[6], m[2] + m[5] + m[7], true
	}
	if m := getNamedRe.FindStringSubmatch(msg); m != nil {
		return m[1], m[2], true
	}
	return "", "", false
}

// texturePath is the path of a texture-missing message ("" if it names none).
func texturePath(msg string) string {
	if m := texPathRe.FindStringSubmatch(msg); m != nil {
		return m[1] + m[2]
	}
	return ""
}

// gameAssembly reports assemblies that ship with the game (Unity, Mono/.NET, RimWorld itself).
func gameAssembly(name string) bool {
	n := strings.ToLower(name)
	for _, p := range []string{"system", "unityengine", "unity.", "mono.", "microsoft.", "assembly-csharp"} {
		if strings.HasPrefix(n, p) {
			return true
		}
	}
	return n == "mscorlib" || n == "netstandard"
}

var hotSpots = map[string]bool{"Verse.Pawn.Tick": true, "Verse.ThingWithComps.Tick": true, "Verse.Thing.DoTick": true,
	"RimWorld.Planet.WorldPawns.WorldPawnsTick": true, "Verse.Pawn.TickRare": true, "Verse.ThingWithComps.TickRare": true,
	"Verse.TickList.Tick": true, "Verse.ThingWithComps.CompTick": true}

// tickChecklist condenses the inspector workflow for tick crashes (assembly-inspector skill).
var tickChecklist = []string{
	"ThingWithComps.Tick caches comps.Count and indexes AllComps in a for loop: it survives a swap or reorder, and a comp removing itself while it is the last one (swap itself to the end, remove itself on a later tick); removing any other comp throws ArgumentOutOfRangeException in List`1.get_Item, and a comp added during the loop is not ticked; a foreach over AllComps (a mod replacing the loop) throws InvalidOperationException \"Collection was modified\" on any change",
	"red flags: parent.AllComps.Remove(this) inside CompTick(); pawn.AllComps.Add/Remove for runtime comps without deferral; Swap or list surgery on AllComps; runtime ThingComps added without InitializeComps() invariants",
	"a PREFIX/POSTFIX line only shows who touched the method last; it is not the cause without other evidence",
	"also check ExposeData/PostExposeData, SpawnSetup, DeSpawn and Destroy of the mods that patch the method",
}

// attributeCluster runs the attribution rules on one cluster, in order, and sets its confidence.
func (cx *attrCtx) attributeCluster(lc *LogCluster, failAt map[string]analyze.LogFailure) {
	cx.messageOwners(lc)
	cx.classRules(lc, failAt)
	cx.typeRules(lc)
	// 3. Stack frames and Harmony lines.
	hot := cx.frameRules(lc)
	if wantsListScan(lc, hot) {
		cx.listModifiers(lc)
	}
	if hot {
		// Who changes the comp list is not on the stack: the thrower and the patchers named
		// there rarely hold the cause (h7), so these searches cover every enabled mod.
		lc.next(`archo source search "AllComps.Remove(" --active --yes --budget 10`, `archo source search "AllComps.Add(" --active --yes --budget 10`)
		lc.Checklist = append(lc.Checklist, tickChecklist...)
	}
	cx.messageTypes(lc)
	// 5. Callers of failing code, HugsLib's log upload (logcallers.go).
	cx.callerRules(lc)
	if cx.comp != nil {
		cx.companion(lc)
	}
	// 6. Who supplied the null (logtrace.go); the lord's AddPawn calls (loglordsites.go).
	cx.nullTrace(lc)
	cx.lordSites(lc)
	cx.messageSays(lc)
	demoteLoaderPatchers(lc)
	lc.order()
	clusterConfidence(lc)
}

// messageOwners applies the first rules: the mod a "[Mod Name] …" prefix names, and the
// owners of file paths in the message or its continuation lines.
func (cx *attrCtx) messageOwners(lc *LogCluster) {
	e := lc.First
	// 1. "[Mod Name] …" prefix: the mod logs its own problem. An XML Extensions block names
	// the mod in full ("[[FSF] Vanilla Bionics Expansion] Verse.PatchOperation…").
	// Core and the DLCs never become sources through a text match (06 §2): "[Core] …" is
	// the game's own text about content some Mod changed.
	prefix := func(name string) {
		for _, mod := range cx.byName[strings.ToLower(name)] {
			if mod.Kind != source.Official {
				lc.add(mod.ID, RoleSource, fmt.Sprintf("log message prefix [%s]", name))
			}
		}
	}
	if m := blockRe.FindStringSubmatch(e.Message); m != nil {
		prefix(m[1])
	} else if m := bracketRe.FindStringSubmatch(e.Message); m != nil {
		prefix(m[1])
	}
	// 2. File paths in the message or its continuation lines.
	texts := append([]string{e.Message}, e.Extra...)
	for _, t := range texts {
		// "absFilePath: [Rimworld_dir]\Mods\<folder>\Sounds\x.mp3" after a failed content load.
		if p, ok := strings.CutPrefix(t, "absFilePath: "); ok {
			if id, rel := cx.dirOwner(p); id != "" {
				lc.add(id, RoleSource, "log file "+rel+" (the file the game failed to load)")
			} else if id, rel := cx.folderOwner(p); id != "" {
				lc.add(id, RoleSource, "log file "+rel+" (by mod folder; the file the game failed to load)")
			}
			continue
		}
		for _, p := range logPaths(t) {
			if id, rel := cx.dirOwner(p); id != "" {
				lc.add(id, RoleSource, "log file "+rel)
			} else if id, rel := cx.folderOwner(p); id != "" {
				lc.add(id, RoleSource, "log file "+rel+" (by mod folder)")
			}
		}
	}
}

// classRules applies the rules of the cluster's class.
func (cx *attrCtx) classRules(lc *LogCluster, failAt map[string]analyze.LogFailure) {
	e := lc.First
	switch lc.Class {
	case logs.ClassPatchFailed:
		cx.patchFailure(lc, failAt)
	case logs.ClassXrefMissing:
		cx.xrefMissing(lc)
	case logs.ClassTexture:
		// "Could not load Texture2D at '…' for def 'X'": the mod defining X points at it.
		if m := forDefRe.FindStringSubmatch(e.Message); m != nil {
			cx.definedBy(lc, m[1], false, "names the missing file")
		}
		if p := texturePath(e.Message); p != "" {
			lc.Details = append(lc.Details, "missing: texture "+p)
			lc.next(fmt.Sprintf("archo files search %q", p))
		}
	case logs.ClassSave:
		cx.saveLoad(lc)
	case logs.ClassXMLLoad:
		cx.xmlLoad(lc)
	case logs.ClassNoise:
		if n := logs.KnownNoise(e.Message); n != nil {
			lc.Details = append(lc.Details, n.Note)
		}
	case logs.ClassMaterial:
		if m := shaderRe.FindStringSubmatch(e.Message); m != nil {
			// The shader lives in a mod's asset bundle (compressed) or in the game: its name is not
			// in any file RimArcho reads, so the message names no mod (log corpus).
			lc.Details = append(lc.Details, "shader "+m[1]+" has no _MainTex: a texture was assigned to a material made with it. The shader comes from the game or a mod's asset bundle, which file contents do not reveal; usually harmless unless something renders wrong")
			break
		}
		lc.next(`archo files search "uiIconColor"`, `archo files search "uiIconPath"`)
		lc.Checklist = append(lc.Checklist, "a _MainTex/ResolveIcon error is XML-side first: look for buildable defs with uiIconColor but no uiIconPath, uiIconPathsStuff or graphicData/texPath, including abstract bases")
	}
}

// xrefMissing explains a cross-reference to a missing def: who provides it, enabled or not,
// and the def that wanted it.
func (cx *attrCtx) xrefMissing(lc *LogCluster) {
	e, ix := lc.First, cx.st.Ix
	typ, name, ok := xrefName(e.Message)
	if !ok {
		return
	}
	short := typ[strings.LastIndexByte(typ, '.')+1:]
	save := strings.HasPrefix(e.Message, "Could not load reference")
	lc.Details = append(lc.Details, "missing: def:"+short+"/"+name)
	if save {
		lc.Details = append(lc.Details, "raised while loading a save: the save references a def no active mod provides")
	} else if strings.HasPrefix(e.Message, "Failed to find ") {
		lc.Details = append(lc.Details, "asked for by name at run time (DefDatabase.GetNamed), usually from a mod's code: the def is not loaded")
	}
	defs, _ := cx.defsNamed(name, false)
	var prov, there []string
	for _, d := range defs {
		if d.Type != short && d.Type != typ && !strings.HasSuffix(typ, "."+d.Type) {
			continue
		}
		if cx.st.Position(d.Instance) > 0 {
			there = append(there, d.Type)
			prov = append(prov, ix.Ref(d.Instance)+" (active)")
		} else if ix.ByID[d.Instance] != nil {
			prov = append(prov, ix.Ref(d.Instance)+" (not enabled)")
			lc.add(d.Instance, RoleDependency, fmt.Sprintf("defines %s %s at %s:%d but is not enabled", short, name, d.File, d.Line))
			lc.next("archo enable " + ix.Ref(d.Instance))
			lc.providerOff = true
		}
	}
	if len(prov) == 0 {
		lc.Details = append(lc.Details, "providers: none among installed mods")
		if save {
			// The save names the def, not the mod that defined it: nothing to attribute.
			lc.Details = append(lc.Details, "the mod that defined it was removed, or it renamed or removed the def; the game drops the reference (usually harmless once the game is saved again)")
		}
	} else {
		lc.Details = append(lc.Details, "providers: "+strings.Join(uniqStr(prov), ", "))
	}
	for _, t := range uniqStr(there) {
		cx.removedDef(lc, t, name)
	}
	lc.next("archo def "+short+"/"+name, fmt.Sprintf("archo files search %q", name))
	// "… found to give to Verse.ThingDef RKU_Hammer": the def that wanted the missing one.
	// Whoever defines it holds the reference (log corpus: a direct rule beats searching
	// every file for the missing name).
	if w := wanterRe.FindStringSubmatch(e.Message); w != nil {
		wshort := w[1][strings.LastIndexByte(w[1], '.')+1:]
		ws, _ := cx.defsNamed(w[2], false)
		for _, d := range ws {
			if (d.Type == wshort || strings.HasSuffix(d.Type, "."+wshort)) && cx.st.Position(d.Instance) > 0 && !cx.official(d.Instance) {
				role := RoleSource
				if lc.removed {
					role = RoleMentioned
				}
				lc.add(d.Instance, role, fmt.Sprintf("%s%s %s, which wants %s %s (%s:%d)", wanterEv, wshort, w[2], short, name, d.File, d.Line))
			}
		}
	}
}

// xmlLoad explains an XML error: "XML error: … Context: <ThingDef …><defName>X</defName>…"
// puts the def's XML at fault.
func (cx *attrCtx) xmlLoad(lc *LogCluster) {
	e, ix := lc.First, cx.st.Ix
	texts := strings.Join(append([]string{e.Message}, e.Extra...), "\n")
	// A missing parent provided by an installed, disabled mod is a missing dependency.
	if m := parentRe.FindStringSubmatch(e.Message); m != nil {
		ds, _ := cx.defsNamed(m[1], true)
		for _, d := range ds {
			if cx.st.Position(d.Instance) == 0 && ix.ByID[d.Instance] != nil {
				lc.add(d.Instance, RoleDependency, fmt.Sprintf("provides the abstract def %s (%s:%d) but is not enabled", m[1], d.File, d.Line))
				lc.next("archo enable " + ix.Ref(d.Instance))
			}
		}
	}
	// Duplicate ThinkNode keys come from patches to the think tree, not from the tree itself.
	if m := thinkKeyRe.FindStringSubmatch(e.Message); m != nil && cx.run != nil {
		pf, _ := cx.a.Store.PatchFacts(cx.run.ID, store.PatchFilter{Target: "ThinkTreeDef/" + m[1]})
		for _, p := range pf {
			if cx.st.Position(p.Instance) > 0 && !cx.official(p.Instance) {
				lc.add(p.Instance, RolePatcher, fmt.Sprintf("patches ThinkTreeDef %s at %s:%d", m[1], p.File, p.Line))
			}
		}
	}
	if m := ctxDefNameRe.FindStringSubmatch(texts); m != nil {
		cx.definedBy(lc, m[1], false, "is the def the XML error is in")
	} else if m := ctxNameRe.FindStringSubmatch(texts); m != nil {
		cx.definedBy(lc, m[1], true, "is the abstract def the XML error is in")
	}
	cx.configError(lc)
}

// typeRules applies the assembly and type rules: a missing assembly dependency, assemblies
// whose types could not be listed, and missing types an installed mod provides.
func (cx *attrCtx) typeRules(lc *LogCluster) {
	e, ix := lc.First, cx.st.Ix
	// "Cannot resolve dependency to assembly 'X'" (FileNotFoundException, ReflectionOnly APIs).
	if m := asmDepRe.FindStringSubmatch(e.Message + "\n" + strings.Join(e.Extra, "\n")); m != nil {
		cx.missingAssembly(lc, m[1])
	}
	// Assemblies whose types could not be listed; type references into Harmony 1.x.
	skipProviders := cx.assemblyRules(lc)
	var owners [][2]string // a missing type's only enabled Mod, and why
	// Missing types ("Could not find type named NS.T", "expected class 'NS.T' in assembly 'A'"):
	// an installed mod that provides the type but is not enabled is a missing dependency.
	for _, m := range missingTypeRe.FindAllStringSubmatch(e.Message+"\n"+strings.Join(e.Extra, "\n"), -1) {
		if skipProviders {
			break
		}
		t := m[1] + m[2] + m[3]
		ids := cx.types(t)
		if lc.typeProvided == nil {
			lc.typeProvided, lc.providers = map[string]bool{}, map[string]bool{}
		}
		if _, seen := lc.typeProvided[t]; !seen {
			lc.typeProvided[t] = false
		}
		if len(ids) == 0 && !slices.Contains(lc.missingTypes, t) {
			lc.missingTypes = append(lc.missingTypes, t)
			if near := cx.nearTypes(t); len(near) > 0 {
				lc.Details = append(lc.Details, "did you mean: "+strings.Join(near, ", "))
			}
		}
		if m[3] == "" && len(ids) > 0 && cx.st.Position(cx.enabledFirst(ids)[0]) == 0 && !slices.Contains(lc.offTypes, t) {
			lc.offTypes = append(lc.offTypes, t)
		}
		for _, id := range ids {
			if cx.st.Position(id) == 0 {
				lc.add(id, RoleDependency, "provides type "+t+" but is not enabled")
				lc.next("archo enable " + ix.Ref(id))
			} else if sh, why, prov := cx.shadowing(t, id); sh != "" {
				lc.add(sh, RoleSource, why)
				lc.add(id, RoleMentioned, prov)
				lc.next("archo mod " + ix.Ref(sh))
			} else {
				why := "provides type " + t + " and is enabled (a version mismatch?)"
				lc.add(id, RoleMentioned, why)
				if m[3] == "" && len(cx.enabledFirst(ids)) == 1 {
					owners = append(owners, [2]string{id, why})
				}
				lc.typeProvided[t], lc.providers[id] = true, true
			}
		}
	}
	// The XML asks for the type rightly: the Mod's current DLL has it. The game did not get it,
	// so the DLL failed to load (a base type of another Mod that loads later, say) or the
	// player's copy is older: that Mod is the source. Not when a Mod patches the type lookup
	// itself, which can lose any type, or when another missing type has no such Mod (06 §2).
	for _, provided := range lc.typeProvided {
		if !provided {
			return
		}
	}
	if slices.ContainsFunc(e.Frames, func(fr logs.Frame) bool { return fr.Type == "Verse.GenTypes" && len(fr.Harmony) > 0 }) {
		return
	}
	for _, o := range owners {
		lc.add(o[0], RoleSource, o[1])
	}
}

// monitorPatchWhy is the evidence suffix of Archo Monitor's own Harmony lines.
const monitorPatchWhy = "Archo Monitor's own tracking patch: it records what loads and changes nothing"

// loaderPatchWhy is the evidence a loader patcher gets when it is listed (06 §3).
const loaderPatchWhy = "a patch on the loader; the missing type comes from an enabled Mod"

// monitorFrames reports a stack with a frame of Archo Monitor's own code (its patch method
// threw, or code it called): then its patch lines are evidence like any mod's.
func monitorFrames(e *logs.Entry) bool {
	for _, fr := range e.Frames {
		if strings.HasPrefix(fr.Type, "ArchoMonitor.") {
			return true
		}
	}
	return false
}

// monitorPatch reports a patch line of RimArcho's own monitor (19 §6), by Harmony ID or by
// its patch class's namespace.
func monitorPatch(p logs.Patch) bool {
	return strings.HasPrefix(strings.ToLower(p.Owner), MonitorPackage) || strings.HasPrefix(p.PatchType, "ArchoMonitor.")
}

// loaderCaller reports a def-loader method above the type lookup: the game's XML loading
// (DirectXmlToObject, DirectXmlToObjectNew, DirectXmlLoader, LoadedModManager,
// XmlInheritance, PlayDataLoader), not a method that resolves types itself (GenTypes,
// ParseHelper, a method named …Type…), where a postfix can change the result.
func loaderCaller(target string) bool {
	if strings.Contains(target, "Type") {
		return false
	}
	for _, p := range []string{"Verse.DirectXmlToObject.", "Verse.DirectXmlToObjectNew.", "Verse.DirectXmlLoader.", "Verse.LoadedModManager.", "Verse.XmlInheritance.", "Verse.PlayDataLoader."} {
		if strings.HasPrefix(target, p) {
			return true
		}
	}
	return false
}

// cannotSkip reports a patch line that cannot keep the original from running: a postfix or
// a finalizer, or a prefix the line shows returns void. A bool prefix can skip the loader,
// and a line without a return type (older Harmony) might: both stay patcher.
func cannotSkip(p logs.Patch) bool {
	switch p.Kind {
	case "postfix", "finalizer":
		return true
	case "prefix":
		_, rest, ok := strings.Cut(p.Text, p.Owner+":")
		f := strings.Fields(rest)
		return ok && len(f) > 1 && (f[0] == "Void" || f[0] == "System.Void")
	}
	return false
}

// demoteLoaderPatchers lists the patchers of missing types that enabled mods define, when
// their evidence is only wraps that cannot lose a type (wrapEv), with at most the
// companion's "patches code or defs in this error" beside them, which names no method
// (VM round 2026-12-02: Dubs Bad Hygiene blamed for Storefront's types). A cluster with a
// missing type no enabled mod defines keeps them: they may be all there is. A provider
// that also wraps the loader goes back to mentioned, never below it. A transpiler, a bool
// prefix and a patch on the type lookup itself stay patcher (06 §3).
func demoteLoaderPatchers(lc *LogCluster) {
	if len(lc.typeProvided) == 0 || len(lc.wrapEv) == 0 {
		return
	}
	for _, ok := range lc.typeProvided {
		if !ok {
			return
		}
	}
	for _, at := range lc.Attr {
		if at.Role != RolePatcher {
			continue
		}
		wraps, other := 0, false
		for _, ev := range at.Evidence {
			switch {
			case lc.wrapEv[ev]:
				wraps++
			case strings.HasSuffix(ev, ": patches code or defs in this error"):
			case lc.providers[at.Instance] && (strings.HasPrefix(ev, "provides type ") || strings.HasPrefix(ev, "log message names type ")):
			default:
				other = true
			}
		}
		if wraps == 0 || other {
			continue
		}
		at.Role = RoleListed
		if lc.providers[at.Instance] {
			at.Role = RoleMentioned
		}
		at.Evidence = append(at.Evidence, loaderPatchWhy)
	}
}

// frameRules attributes the stack frames and their Harmony lines; hot tells whether a frame
// is one of the tick hot spots.
func (cx *attrCtx) frameRules(lc *LogCluster) (hot bool) {
	e, ix := lc.First, cx.st.Ix
	firstMod := true
	throwing, own := cx.throwingModFrame(e), cx.ownFrames(e)
	for i, fr := range e.Frames {
		target := fr.Type + "." + fr.Method
		if hotSpots[strings.ReplaceAll(target, "+", ".")] {
			hot = true
		}
		for _, p := range fr.Harmony {
			cx.harmonyLine(lc, i, target, p, throwing, own)
		}
		if logs.GameNamespace(fr.Type) {
			continue
		}
		ids := cx.ran(fr.Type)
		if len(ids) == 0 {
			ids = cx.frameDLL(fr)
		}
		if len(ids) == 0 && strings.HasPrefix(fr.Type, "ArchoMonitor.") {
			// Archo Monitor's own code, also when its DLL was not analysed
			for _, m := range cx.byPkg[MonitorPackage] {
				ids = append(ids, m.ID)
			}
		}
		if lib := cx.library(fr.Type); lib != "" {
			for _, id := range ids {
				lc.add(id, RoleMentioned, fmt.Sprintf("log frame %d %s (library %s, shipped by %d enabled mods)", i+1, target, lib, len(ids)))
			}
			continue
		}
		for _, id := range ids {
			if firstMod {
				lc.add(id, RoleSource, fmt.Sprintf("log frame %d %s (topmost mod code in the stack)", i+1, target))
				lc.next(fmt.Sprintf("archo source %s --type %s", ix.Ref(id), outerType(fr.Type)))
			} else {
				lc.add(id, RoleMentioned, fmt.Sprintf("log frame %d %s", i+1, target))
			}
		}
		if len(ids) > 0 {
			firstMod = false
		}
	}
	return hot
}

// harmonyLine attributes one Harmony patch line p of frame i (0-based), whose method is target.
func (cx *attrCtx) harmonyLine(lc *LogCluster, i int, target string, p logs.Patch, throwing int, own map[string]bool) {
	ix := cx.st.Ix
	ids, via := cx.harmonyOwners(p)
	dynamic, listed := false, len(ids) > 0
	for _, id := range ids {
		ev := fmt.Sprintf("log harmony:%s#%s %q (%s)", target, p.Kind, "- "+strings.ToUpper(p.Kind)+" "+p.Owner, via)
		if monitorPatch(p) && !monitorFrames(lc.First) {
			// RimArcho's own monitor: XmlTracker's prefix and finalizer on the def loader are in
			// every load error's stack, and only record what loads (VM round 2026-12-02). When
			// its own code is in the stack, it is attributed like any other mod.
			lc.add(id, RoleListed, ev+"; "+monitorPatchWhy)
			continue
		}
		if callerPatch(i, throwing, p.Kind, own[id]) {
			lc.add(id, RoleListed, ev+"; a patch on a caller of the throwing frame, no frame of its own in the stack")
		} else {
			lc.add(id, RolePatcher, ev)
			listed = false
			if loaderCaller(target) && cannotSkip(p) {
				if lc.wrapEv == nil {
					lc.wrapEv = map[string]bool{}
				}
				lc.wrapEv[ev] = true
			}
		}
		if cx.dynamicPatch(id, p.PatchType) {
			// TargetMethod() the analysis could not read: --target finds no row (MCP eval h4).
			dynamic = true
			lc.next("archo harmony --mod "+ix.Ref(id), fmt.Sprintf("archo source %s --type %s", ix.Ref(id), outerType(p.PatchType)))
		}
	}
	if len(ids) == 0 {
		d := fmt.Sprintf("harmony owner %q on %s: no installed mod matches", p.Owner, target)
		if na := cx.notAnalysed(); na != "" {
			d += " (" + na + ")"
		}
		lc.Details = append(lc.Details, d)
	}
	if !dynamic && !listed {
		lc.next("archo harmony --target " + strings.ReplaceAll(target, "+", "."))
	}
}

// messageTypes attributes the type names in the message ("Error while instantiating a mod
// of type X").
func (cx *attrCtx) messageTypes(lc *LogCluster) {
	e, ix := lc.First, cx.st.Ix
	// 4. Type names in the message ("Error while instantiating a mod of type X").
	for _, t := range typeTokRe.FindAllString(e.Message, -1) {
		if logs.GameNamespace(t) || !strings.Contains(t, ".") {
			continue
		}
		ids := cx.typeOrDeclaring(t)
		if u := logs.Unglue(t); len(ids) == 0 && u != t {
			// "lord jobNs.LordJob_X": the game glued a word to the name.
			if logs.GameNamespace(u) {
				continue
			}
			t, ids = u, cx.typeOrDeclaring(u)
		}
		role := RoleMentioned
		if strings.Contains(e.Message, "instantiating a mod of type "+t) || strings.Contains(e.Message, "static constructor of "+t) ||
			// Lord.AddPawn: the code adding the pawn is the lord's own (its LordJob or LordToil).
			// The other lord, the one the pawn is already in, did nothing wrong (Progression:
			// Education's class lord in 9 corpus logs, against five different other lords).
			lordAddRe.MatchString(e.Message) && (strings.Contains(e.Message, "to lord with lord job"+t+" ") || strings.Contains(e.Message, "to lord with lord job "+t+" ")) {
			role = RoleSource
		}
		for _, id := range ids {
			lc.add(id, role, "log message names type "+t)
			if role == RoleSource {
				lc.next(fmt.Sprintf("archo source %s --type %s", ix.Ref(id), outerType(t)))
			}
		}
	}
}

// clusterConfidence sets an ordered cluster's confidence from its first candidate.
func clusterConfidence(lc *LogCluster) {
	switch {
	case len(lc.Attr) > 0 && lc.Attr[0].Role == RoleDependency && lc.providerOff:
		lc.Confidence, lc.Why = finding.Likely, whyProviderOff
	case len(lc.Attr) > 0 && lc.Attr[0].Role == RoleSource:
		lc.Confidence, lc.Why = finding.Likely, ""
		for _, ev := range lc.Attr[0].Evidence {
			if strings.HasPrefix(ev, "log file ") || strings.HasPrefix(ev, "patch ") {
				lc.Confidence = finding.Certain
			}
		}
	case len(lc.Attr) > 0:
		lc.Confidence, lc.Why = finding.Possible, "no source identified"
	default:
		lc.Confidence, lc.Why = finding.Possible, "no mod identified"
	}
}

// definedBy makes the enabled mods (not Core or a DLC) that define a def the source of a
// cluster; byName looks the name up as an abstract Name="…".
func (cx *attrCtx) definedBy(lc *LogCluster, name string, byName bool, why string) {
	ds, _ := cx.defsNamed(name, byName)
	for _, d := range ds {
		if cx.st.Position(d.Instance) > 0 && !cx.official(d.Instance) {
			lc.add(d.Instance, RoleSource, fmt.Sprintf("defines %s %s (%s:%d), which %s", d.Type, name, d.File, d.Line, why))
		}
	}
}

// defsNamed is Store.DefsNamed, once per name and attribution: clusters of one log name
// the same defs again and again.
func (cx *attrCtx) defsNamed(name string, byName bool) ([]analyze.DefFact, error) {
	k := "n|" + name
	if byName {
		k = "N|" + name
	}
	if ds, ok := cx.defMemo[k]; ok {
		return ds, nil
	}
	ds, err := cx.a.Store.DefsNamed(name, byName)
	if err == nil {
		cx.defMemo[k] = ds
	}
	return ds, err
}

// official reports Core and the DLCs.
func (cx *attrCtx) official(inst string) bool {
	m := cx.st.Ix.ByID[inst]
	return m != nil && strings.HasPrefix(strings.ToLower(m.PackageID), "ludeon.rimworld")
}

func hasSource(lc *LogCluster) bool {
	for _, at := range lc.Attr {
		if at.Role == RoleSource {
			return true
		}
	}
	return false
}

func outerType(t string) string {
	if i := strings.IndexByte(t, '+'); i >= 0 {
		return t[:i]
	}
	return t
}

func (cx *attrCtx) patchFailure(lc *LogCluster, failAt map[string]analyze.LogFailure) {
	e := lc.First
	m := bracketRe.FindStringSubmatch(e.Message)
	desc := e.Message
	if i := strings.Index(desc, "Patch operation "); i >= 0 {
		desc = strings.TrimSuffix(desc[i+len("Patch operation "):], " failed")
	}
	var lf analyze.LogFailure
	ok := false
	if m != nil {
		lf, ok = failAt[m[1]+"|"+desc]
	}
	if !ok || lf.File == "" {
		for _, x := range e.Extra {
			if strings.HasPrefix(x, "file: ") {
				lf.File, ok = strings.TrimPrefix(x, "file: "), true
				lf.Desc = desc
			}
		}
	}
	byXPath := func() {
		// XML Extensions logs each failure as Verse.PatchOperationX(xpath="…"): Failed …, in a
		// block after "[Mod] " (logs.Parser).
		body := e.Message
		if i := strings.Index(body, "] Verse.PatchOperation"); i >= 0 {
			body = body[i+2:]
		}
		if m := xmlExtRe.FindStringSubmatch(body); m != nil {
			for _, p := range cx.byXPath[m[1]] {
				lc.add(p.Instance, RoleSource, fmt.Sprintf("patch %s:%d %s (matched by XPath)", p.File, p.Line, p.Class))
				lc.Details = append(lc.Details, fmt.Sprintf("simulation: %s:%d fails (patch.no-match: %s)", p.File, p.Line, strings.Join(p.Reasons, ", ")))
				lc.next("archo patches --mod " + cx.st.Ix.Ref(p.Instance) + " --failed")
			}
		}
	}
	if !ok || lf.File == "" {
		byXPath()
		return
	}
	id, rel := cx.dirOwner(lf.File)
	if id == "" {
		// A shared log's path: match the mod folder instead (the simulation's failure keys are
		// local paths, so only the file is evidence here).
		if fid, frel := cx.folderOwner(lf.File); fid != "" {
			lc.add(fid, RoleSource, "patch file "+frel+" (by mod folder)")
			lc.Details = append(lc.Details, "the failed operation is in this mod's file: the mod stays the source even when the simulation of the installed copy does not fail (the player's copy, list or order may differ); the reason is what remains to find")
			lc.next("archo patches --mod " + cx.st.Ix.Ref(fid) + " --failed")
		} else {
			byXPath()
		}
		return
	}
	if p := cx.fails[analyze.FailKey(lf.File, lf.Desc)]; p != nil {
		lc.add(id, RoleSource, fmt.Sprintf("patch %s:%d %s", p.File, p.Line, p.Class))
		lc.Details = append(lc.Details, fmt.Sprintf("simulation: %s:%d fails (patch.no-match: %s)", p.File, p.Line, strings.Join(p.Reasons, ", ")))
		if p.Detail != "" {
			lc.Details = append(lc.Details, finding.Expand(p.Detail, cx.st.Ix.Ref))
		}
		for _, tok := range regexp.MustCompile(`@\{[a-z0-9]+\}`).FindAllString(p.Detail, -1) {
			if inst := finding.InstID(tok); inst != "" && cx.st.Position(inst) == 0 {
				lc.add(inst, RoleDependency, "the patch targets a def it provides")
				lc.next("archo enable " + cx.st.Ix.Ref(inst))
			}
		}
	} else {
		lc.add(id, RoleSource, "patch file "+rel)
		if cx.run != nil {
			lc.Details = append(lc.Details, "simulation: this operation does not fail now (the mod or the Loadout changed since the log); the failed operation is still this mod's, so it stays the source")
		}
	}
	lc.next("archo patches --mod "+cx.st.Ix.Ref(id)+" --failed", fmt.Sprintf("archo files search %q --mod %s", lastToken(lf.Desc), cx.st.Ix.Ref(id)))
}

func lastToken(desc string) string {
	if m := regexp.MustCompile(`(?:defName|@Name)\s*=\s*["']([^"']+)`).FindStringSubmatch(desc); m != nil {
		return m[1]
	}
	return desc
}

var logSeverity = map[string]string{
	logs.ClassException: finding.Error, logs.ClassHarmony: finding.Error, logs.ClassXMLLoad: finding.Error,
	logs.ClassPatchFailed: finding.Warning, logs.ClassXrefMissing: finding.Warning, logs.ClassMaterial: finding.Warning,
	logs.ClassTexture: finding.Warning, logs.ClassSave: finding.Warning, logs.ClassGameError: finding.Warning,
	logs.ClassModReport: finding.Info, logs.ClassOther: finding.Info, logs.ClassNoise: finding.Info,
}

// LogSeverity is how RimArcho rates a cluster of a class: finding.Error, finding.Warning (a
// failed patch, a missing reference: the game goes on without that content) or finding.Info.
func LogSeverity(class string) string { return logSeverity[class] }

// findingKey keeps a log problem's ref (and an ignore of it) stable across logs and
// install locations: the cluster key with each absolute path cut to its last three parts.
func findingKey(key string) string {
	cut := func(p string) string {
		parts := strings.FieldsFunc(p, func(r rune) bool { return r == '\\' || r == '/' })
		if len(parts) > 3 {
			parts = parts[len(parts)-3:]
		}
		return strings.ToLower(strings.Join(parts, "/"))
	}
	key = winPathRe.ReplaceAllStringFunc(key, cut)
	key = unixPathRe.ReplaceAllStringFunc(key, func(m string) string {
		i := strings.IndexByte(m, '/')
		return m[:i] + cut(m[i:])
	})
	return key
}

// logPaths lists the absolute file paths in a log line: drive paths (Windows, Wine),
// and off Windows native paths too.
func logPaths(t string) []string {
	out := winPathRe.FindAllString(t, -1)
	if runtime.GOOS != "windows" {
		for _, m := range unixPathRe.FindAllString(t, -1) {
			out = append(out, m[strings.IndexByte(m, '/'):])
		}
	}
	return out
}

func (cx *attrCtx) toFinding(lc *LogCluster) *finding.Finding {
	msg := lc.First.Message
	if len(msg) > 160 {
		msg = msg[:157] + "..."
	}
	f := &finding.Finding{Code: "log." + lc.Class, Severity: logSeverity[lc.Class], Layer: "log", Key: findingKey(lc.Key), Confidence: lc.Confidence,
		Claim: fmt.Sprintf("log:%s x%d: %s%s", lc.ID, lc.Count, msg, logs.PhaseSummary(lc.Phases))}
	for _, at := range lc.Attr {
		// A mod only named by the message or a lower frame, or with only a patch on a caller,
		// stays in the evidence, not among the subjects: the cluster is not its problem (06 §3).
		if at.Role != RoleMentioned && at.Role != RoleListed {
			f.Subjects = append(f.Subjects, finding.Inst(at.Instance))
		}
		for _, ev := range at.Evidence {
			f.Evidence = append(f.Evidence, finding.Evidence{Source: finding.Log, Ref: finding.Inst(at.Instance), Text: at.Role + ": " + ev})
		}
	}
	if len(f.Subjects) == 0 {
		f.Subjects = []string{"log:" + lc.ID}
	}
	for _, d := range lc.Details {
		f.Evidence = append(f.Evidence, finding.Evidence{Source: finding.Inferred, Text: d})
	}
	f.Suggestions = append([]string{"archo log --cluster " + lc.ID}, lc.Next...)
	return f
}

func uniqStr(l []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range l {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// SelectedLog is the log whose clusters `problems` includes ("" if none) (16 §2).
//
// A selection of a 1.7 -NoFileLog exit stub (noFileLogStub; one made before the stub was
// known, or the file that took the path of a selected log) is no selection: the stub is
// nobody's run, and being written at exit it is newer than the run's own log, so it would
// win in ProblemLog (pre-release VM round 2026-12-15, Player-Test).
func (a *App) SelectedLog(st *LoadoutState) string {
	p := a.Store.Meta("log.selected:" + st.Ix.Env.ID)
	if p != "" && noFileLogStub(p) {
		return ""
	}
	return p
}

// SelectLog makes problems include a log's clusters and records its mtime as seen.
func (a *App) SelectLog(st *LoadoutState, path string) error {
	if err := a.CheckLogOwner(st, path); err != nil {
		return err
	}
	if noFileLogStub(path) {
		return fmt.Errorf("%s is the short file RimWorld 1.7 writes at exit after a start with -NoFileLog, not a run's log", path)
	}
	if err := a.Store.SetMeta("log.selected:"+st.Ix.Env.ID, path); err != nil {
		return err
	}
	if fi, err := os.Stat(path); err == nil {
		return a.Store.SetMeta("log.seen:"+st.Ix.Env.ID, fmt.Sprint(fi.ModTime().Unix()))
	}
	return nil
}

// NewLog reports whether the current Player.log is newer than the last launch and the
// last log the player looked at (16 §5).
func (a *App) NewLog(st *LoadoutState) (string, bool) {
	cur, _ := a.LogPaths(st)
	if cur == "" {
		return "", false
	}
	fi, err := os.Stat(cur)
	if err != nil {
		return "", false
	}
	var seen int64
	fmt.Sscan(a.Store.Meta("log.seen:"+st.Ix.Env.ID), &seen)
	if fi.ModTime().Unix() <= seen {
		return cur, false
	}
	if l := a.Store.LastLaunch(st.Ix.Env.ID); !l.IsZero() && fi.ModTime().Before(l) {
		return cur, false
	}
	return cur, true
}

// LiveLog is the log the current environment's running game writes ("" when none runs):
// this run, which is not a last run until the game exits (06 §4).
func (a *App) LiveLog(st *LoadoutState) string {
	if st == nil || st.Ix == nil || st.Ix.Env == nil {
		return ""
	}
	// Log selection only needs this installation; probing unrelated games can wait
	// behind their preparation while the current page must remain readable.
	r := a.readProbe()(st.Ix.Env.GameRoot)
	if r == nil {
		return ""
	}
	g, err := a.runningGame(func(root string) *GameRun {
		if samePath(root, st.Ix.Env.GameRoot) {
			return r
		}
		return nil
	})
	if err != nil || g == nil || g.UnknownEnv || g.Env.ID != st.Ix.Env.ID {
		return ""
	}
	return a.RunLog(st, g.What)
}

// sameLog: two log paths name one file ("" names none).
func sameLog(a, b string) bool { return a != "" && b != "" && env.PathKey(a) == env.PathKey(b) }

// selectionRewritten: the selected log was written again since it was selected, by a run on
// a data folder that is not st's (its 1.7 header names it). A selection is a path, and every
// 1.7 run started by hand or through Steam rewrites the default folder's one.
func (a *App) selectionRewritten(st *LoadoutState, sel string) bool {
	data, ok := waylithHeaderData(logHeader(sel))
	if !ok || a.usesDataFunc(data, true)(st.Ix.Env) {
		return false
	}
	var seen int64
	fmt.Sscan(a.Store.Meta("log.seen:"+st.Ix.Env.ID), &seen)
	fi, err := os.Stat(sel)
	return err == nil && fi.ModTime().Unix() > seen
}

// ProblemLog is the log whose clusters join the problems (06 §4): the
// selected one, or the current Player.log when that is newer. While the game writes
// Player.log, the last run is the one it moved to Player-prev.log: the run in progress is
// listed as this run, not again as the last (VM run 2026-10-28).
func (a *App) ProblemLog(st *LoadoutState) string {
	sel := a.SelectedLog(st)
	foreign := sel != "" && (a.CheckLogOwner(st, sel) != nil || a.selectionRewritten(st, sel))
	if foreign {
		sel = ""
	}
	live := ""
	if !a.LazyLog || sel != "" || foreign {
		live = a.LiveLog(st)
	}
	if a.LazyLog {
		if foreign {
			cur, prev := a.LogPaths(st)
			if cur != "" && !sameLog(cur, live) {
				return cur
			}
			return prev
		}
		if !sameLog(sel, live) {
			return sel
		}
		// the game writes the selected log: the last run is the one it moved aside, whose
		// report the refresh during this run stored (the sidebar's count reads it)
		_, prev := a.LogPaths(st)
		return prev
	}
	if sameLog(sel, live) {
		sel = ""
	}
	cur, prev := a.LogPaths(st)
	if sameLog(cur, live) {
		cur = prev
	}
	if cur == "" {
		cur = prev
	}
	switch {
	case cur == "":
		return sel
	case sel == "":
		return cur
	}
	fc, err1 := os.Stat(cur)
	fs, err2 := os.Stat(sel)
	if err2 != nil || (err1 == nil && fc.ModTime().After(fs.ModTime())) {
		return cur
	}
	return sel
}

// hotMethod is a method that appears in a log cluster (a frame, or the frame a Harmony
// patch line belongs to), with the cluster that shows it.
type hotMethod struct {
	cluster string
	count   int
}

// LogRun is a log whose clusters join the problems, the run it belongs to, and whether it
// still describes the analysed plan (06 §4). A stale log's problems are listed apart and
// not counted.
type LogRun struct {
	Phases map[string][]logs.PhaseCount `json:",omitempty"` // finding key → observed counts
	// Marks are the run's phase boundaries in order (06 §7), nil without markers.
	Marks       []*logs.Phase `json:"-"`
	Path, Label string
	Version     string
	ModTime     time.Time
	MM, EnvMM   string // the log's and the environment's major.minor
	// Source is the launch (or, without one, the ModsConfig.xml write) the log maps to.
	Source *RunSource
	// The stale reasons (06 §4 new rule):
	OtherGame bool   // written by another game version
	OtherRun  bool   // its run is not the analysed plan: another plan, environment or a pack
	OtherEnv  string // the other environment's name, when that is the reason
	Changed   bool   // the plan's enabled list changed since that run
	Unknown   bool   // no launch or write record matches: the source is unknown
	// UnknownGame: with Unknown, the game folder the log's header names when no
	// environment has it (UnregisteredLogGame).
	UnknownGame string `json:",omitempty"`
	// Pending: a cache-only problem list (status, mod) found no stored report; the log's
	// problems are not in the list until a log or problems command analyses it.
	Pending      bool
	OmittedBytes int64 `json:",omitempty"`
	Trimmed      bool  `json:",omitempty"`
}

// Stale reports whether the log's problems describe another run or an earlier state. A log
// of this game whose run no record matches (a Steam launch before RimArcho ever wrote the
// list) is not stale: it is the only evidence there is, and leaving it out made status and
// list_problems say "0 error" over a log with errors (MCP review round 2 P25). A log whose
// header names a game folder no environment has stays stale.
func (r *LogRun) Stale() bool {
	return r.OtherGame || r.OtherRun || r.Changed || r.Unknown && r.UnknownGame != ""
}

func (a *App) logRun(st *LoadoutState, path, version string, mod time.Time) *LogRun {
	r := &LogRun{Path: path, Label: filepath.Base(path), Version: version, ModTime: mod, MM: LogMM(version), EnvMM: st.GameMM()}
	a.judge(st, r)
	return r
}

// LogRunOf judges a log file against st's plan without analysing it (the log page's
// headers and the per-plan rows).
func (a *App) LogRunOf(st *LoadoutState, path string) *LogRun {
	fi, err := os.Stat(path)
	if err != nil {
		return nil
	}
	return a.logRun(st, path, LogVersionOf(path), fi.ModTime())
}

// logFindings returns the problem log's clusters as findings (informational ones left out),
// the methods its error clusters pass through, and the log run. With LogCacheOnly the log
// is not parsed: a log without a stored report comes back Pending, and so does one whose
// reference index is still being built.
func (a *App) logFindings(st *LoadoutState) ([]*finding.Finding, map[string]hotMethod, *LogRun) {
	path := a.ProblemLog(st)
	if path == "" {
		return nil, nil, nil
	}
	var rep *LogReport
	var err error
	if a.LogCacheOnly {
		rep, err = a.CachedLog(path)
	} else {
		rep, err = a.AnalyzeLog(path)
	}
	if err != nil {
		fi, serr := os.Stat(path)
		if serr != nil || !errors.Is(err, ErrLogNotCached) && !errors.Is(err, ErrRefIndexBuilding) {
			return nil, nil, nil
		}
		r := a.logRun(st, path, LogVersionOf(path), fi.ModTime())
		r.Pending = true
		return nil, nil, r
	}
	run := a.logRun(st, path, rep.Version, rep.ModTime)
	run.OmittedBytes, run.Trimmed = rep.OmittedBytes, rep.Trimmed
	if rep.HasPhases {
		run.Phases = map[string][]logs.PhaseCount{}
		run.Marks = rep.Phases
	}
	var out []*finding.Finding
	hot := map[string]hotMethod{}
	for _, lc := range rep.Clusters {
		if logs.Informational(lc.Class) {
			continue
		}
		if lc.Finding != nil {
			if rep.HasPhases {
				run.Phases[lc.Finding.Key] = lc.Phases
			}
			out = append(out, lc.Finding)
		}
		for _, fr := range lc.First.Frames {
			if fr.Type == "" || fr.Method == "" {
				continue
			}
			m := strings.ReplaceAll(fr.Type, "+", ".") + "." + fr.Method
			if _, ok := hot[m]; !ok {
				hot[m] = hotMethod{"log:" + lc.ID, lc.Count}
			}
		}
	}
	return out, hot, run
}

// escalateSkips raises harmony.skip-prefix and harmony.multi-transpiler to warning when their
// method is in a log cluster (05 §4.5): a bool prefix or two transpilers on one method are
// ordinary until a stack trace passes through it.
func escalateSkips(fs []*finding.Finding, hot map[string]hotMethod) []*finding.Finding {
	if len(hot) == 0 {
		return fs
	}
	for i, f := range fs {
		if f.Code != "harmony.skip-prefix" && f.Code != "harmony.multi-transpiler" {
			continue
		}
		t, _, _ := strings.Cut(f.Key, "|")
		if j := strings.IndexByte(t, '('); j >= 0 {
			t = t[:j]
		}
		h, ok := hot[t]
		if !ok {
			continue
		}
		c := *f
		c.Severity = finding.Warning
		c.Evidence = append(append([]finding.Evidence{}, f.Evidence...), finding.Evidence{Source: finding.Log, Ref: h.cluster,
			Text: fmt.Sprintf("%s is in the stack of %s (x%d)", t, h.cluster, h.count)})
		c.Suggestions = append([]string{"archo log --cluster " + strings.TrimPrefix(h.cluster, "log:")}, f.Suggestions...)
		fs[i] = &c
	}
	return fs
}

func logStamp(path string) string {
	if fi, err := os.Stat(path); err == nil {
		return fmt.Sprintf("%d.%d", fi.Size(), fi.ModTime().UnixNano())
	}
	return ""
}

func uniq(xs ...string) []string {
	var out []string
	for _, x := range xs {
		if x != "" && !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}
