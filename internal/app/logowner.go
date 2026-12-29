package app

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
)

// Unity prints this before loading mods. Do not infer a game root from paths in error
// messages or stack frames: those may refer to a mod author's build machine.
var monoGamePath = regexp.MustCompile(`(?m)^Mono path\[0\] = '([^'\r\n]+)'`)

// Waylith (1.7) names the program it started in its header: `Command:   <game>\RimWorld.dll
// <arguments>`. The arguments follow unquoted, the game folder may hold spaces, and a host
// program may come first (`C:\x\dotnet.exe D:\Games\RimWorld\RimWorld.dll`).
var (
	waylithCommandLine = regexp.MustCompile(`(?mi)^Command:[ \t]+(.+)$`)
	waylithProgram     = regexp.MustCompile(`(?i)[\\/]RimWorld\.(?:dll|exe)(?:"|[ \t]|$)`)
	absPathStart       = regexp.MustCompile(`(?:^|[\s"])(\\\\|[A-Za-z]:[\\/]|/)`)
	// -savedatafolder=<path> or -savedatafolder <path>, unquoted (spaces included) up to the
	// next argument, or quoted (the path, or the whole argument).
	waylithSaveData = regexp.MustCompile(`(?i)(?:^|\s)"?-savedatafolder(?:=|\s+)(?:"([^"]*)"|(.+?))(?:"|\s+-[A-Za-z]|\s*$)`)
)

// waylithHeaderData is the user data folder a Waylith header's Command: line started the
// game with: the -savedatafolder argument, or "" for the game's default folder. ok is false
// when the header has no Command: line (nothing is known).
func waylithHeaderData(header []byte) (data string, ok bool) {
	m := waylithCommandLine.FindSubmatch(waylithHeaderBlock(header))
	if m == nil {
		return "", false
	}
	line := strings.TrimRight(string(m[1]), "\r")
	d := waylithSaveData.FindStringSubmatch(line)
	if d == nil {
		return "", true
	}
	v := d[1]
	if v == "" {
		v = d[2]
	}
	return filepath.Clean(strings.TrimSpace(v)), true
}

// waylithHeaderBlock is a Waylith log's startup header: the lines after the first
// `=== Waylith log ===` up to the first blank line; nil for any other log. A
// line a Mod logs later, or a 1.6 log, never counts as the header (`Command:` included).
func waylithHeaderBlock(b []byte) []byte {
	if monoGamePath.Match(b) { // a Unity (1.6) log, whatever its Mods write
		return nil
	}
	lines := strings.Split(string(b), "\n")
	i := waylithBanner(lines)
	if i < 0 {
		return nil
	}
	out := []string{}
	for _, l := range lines[i+1:] {
		if strings.TrimSpace(l) == "" {
			break
		}
		out = append(out, l)
	}
	return []byte(strings.Join(out, "\n"))
}

// noFileLogStub says whether path is the stub a 1.7 game writes to the default folder's
// Logs/ when it exits after a start with -NoFileLog (a pack, a test run or a Game Config with
// its own data folder started directly, 03 §6.3): a short file under its own banner
// (`=== RimWorld by Ludeon Studios log ===`) with only what was logged before the command
// line was read, and it moves the player's Player.log to Player-prev.log. Its run's log is
// the console log in the data folder the Command: line names, so the stub is never a run's
// log (release VM round 2026-12-14). RimArcho's own console log carries the same Command:
// line but sits in that data folder.
func noFileLogStub(path string) bool {
	header, _ := readLogHeader(path)
	return stubHeader(path, header)
}

func stubHeader(path string, header []byte) bool {
	lines := strings.Split(string(header), "\n")
	if len(lines) > 40 {
		lines = lines[:40]
	}
	i := -1
	for j, l := range lines {
		if strings.HasPrefix(l, "=== ") && strings.HasSuffix(strings.TrimRight(l, "\r"), " log ===") {
			i = j
			break
		}
	}
	if i < 0 {
		return false
	}
	for _, l := range lines[i+1:] {
		l = strings.TrimRight(l, "\r")
		if strings.TrimSpace(l) == "" {
			return false
		}
		m := waylithCommandLine.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		if !noFileLogArg.MatchString(m[1]) {
			return false
		}
		d := waylithSaveData.FindStringSubmatch(m[1])
		if d == nil {
			return true // the default folder itself never runs with -NoFileLog
		}
		data := d[1]
		if data == "" {
			data = d[2]
		}
		return !samePath(filepath.Dir(path), filepath.Clean(strings.TrimSpace(data)))
	}
	return false
}

// noFileLogArg is the -NoFileLog argument on a Command: line.
var noFileLogArg = regexp.MustCompile(`(?i)(?:^|\s)"?-NoFileLog(?:"|\s|$)`)

// waylithBanner is the index of the first `=== Waylith log ===` line, -1 when none.
// Anywhere in the head read (logHeader): a log HugsLib uploaded whose preface has no
// "Log file contents:" line still has its own lines before it (06 §1, §4).
func waylithBanner(lines []string) int {
	for i, l := range lines {
		if strings.HasPrefix(l, "=== Waylith log ===") {
			return i
		}
	}
	return -1
}

// hugsPrefaceMax bounds how far logHeader reads a HugsLib upload's preface looking for the
// game's log.
const hugsPrefaceMax = 16 << 20

// logHeader is the first 64 KiB of a log, where the startup header is. A log HugsLib
// uploaded starts with "Log uploaded on …", its Mod list and Harmony patches, which can be
// longer than that; the game's log follows "Log file contents:", so the head is read from
// there, as internal/logs reads it (06 §1). An upload without that line is read from the
// start.
func logHeader(path string) []byte { b, _ := readLogHeader(path); return b }

func readLogHeader(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var from int64
	r := bufio.NewReaderSize(f, 64<<10)
	if first, _ := r.Peek(len(hugsUploaded)); string(first) == hugsUploaded {
		from = max(hugsContentsAt(r), 0)
	}
	if _, err := f.Seek(from, io.SeekStart); err != nil {
		return nil, err
	}
	return io.ReadAll(io.LimitReader(f, 64<<10))
}

const hugsUploaded = "Log uploaded on "

// hugsContentsAt is the offset just after HugsLib's "Log file contents:" line, -1 when it
// is not within hugsPrefaceMax.
func hugsContentsAt(r *bufio.Reader) int64 {
	var off int64
	for off < hugsPrefaceMax {
		l, err := r.ReadSlice('\n')
		off += int64(len(l))
		if err == bufio.ErrBufferFull { // the rest of a long line
			for err == bufio.ErrBufferFull {
				l, err = r.ReadSlice('\n')
				off += int64(len(l))
			}
			if err != nil {
				return -1
			}
			continue
		}
		if bytes.HasPrefix(l, []byte("Log file contents:")) {
			return off
		}
		if err != nil {
			return -1
		}
	}
	return -1
}

// waylithCommandRoot is the game folder of the first RimWorld.dll / RimWorld.exe on the
// header's Command: line (the program; later ones are arguments), starting at the last
// absolute path before it, a drive, UNC or Unix path ("" when none).
func waylithCommandRoot(header []byte) string {
	m := waylithCommandLine.FindSubmatch(waylithHeaderBlock(header))
	if m == nil {
		return ""
	}
	line := strings.TrimRight(string(m[1]), "\r")
	progs := waylithProgram.FindAllStringIndex(line, -1)
	if progs == nil {
		return ""
	}
	end := progs[0][0] // the separator before RimWorld.dll
	starts := absPathStart.FindAllStringSubmatchIndex(line[:end], -1)
	if starts == nil {
		return ""
	}
	p := filepath.Clean(line[starts[len(starts)-1][2]:end])
	if !strings.HasPrefix(p, `\\`) {
		p = filepath.Clean(filepath.FromSlash(strings.ReplaceAll(p, `\`, "/")))
	}
	if !filepath.IsAbs(p) {
		return ""
	}
	return env.BundleGameRoot(p) // macOS: RimWorld.app/Contents/MacOS/RimWorld.dll
}

// logGameRoot reads only the startup header: Unity's `Mono path[0]` (1.6 and earlier) or
// Waylith's `Command:` line (1.7). Relative placeholders (the synthetic fixture's 'x', for
// example) cannot identify a game. Synthetic Waylith fixtures without a `Command:` line use
// the launch records instead.
func logGameRoot(path string) string {
	b := logHeader(path)
	m := monoGamePath.FindSubmatch(b)
	if m == nil {
		// 1.7: every 1.7 game writes the default folder's Logs/Player.log, whatever its
		// -savedatafolder or -logfile (03 §6.3), so two 1.7 games overwrite one file.
		return waylithCommandRoot(b)
	}
	p := filepath.FromSlash(strings.ReplaceAll(string(m[1]), `\`, "/"))
	if !filepath.IsAbs(p) || !strings.EqualFold(filepath.Base(p), "Managed") {
		return ""
	}
	// macOS: RimWorldMac.app/Contents/Resources/Data/Managed
	if root := env.BundleGameRoot(p); root != p {
		return root
	}
	if !strings.HasSuffix(strings.ToLower(filepath.Base(filepath.Dir(p))), "_data") {
		return ""
	}
	return filepath.Dir(filepath.Dir(p))
}

// CheckLogOwner excludes another game's log before analysis, attribution, cache reads
// or marking it seen (06 §4). A startup game path is stronger evidence than a launch
// matched by time (the player may have launched from Steam since). Version alone is
// insufficient: this game directory may have been upgraded since writing the log.
// Unknown ownership retains the existing source-unknown/stale handling.
func (a *App) CheckLogOwner(st *LoadoutState, path string) error {
	_, err := a.logOwner(st, path)
	return err
}

// logOwner distinguishes positive ownership from an unknown owner. Both may be read,
// but only a positive match may request analysis for another game version.
func (a *App) logOwner(st *LoadoutState, path string) (own bool, err error) {
	if path == "" {
		return false, nil
	}
	game := "" // the game folder the header names, when it is this one
	// 1.7: the data folder the header's command line names; only the Game Configs on that
	// folder can own the log (03 §6.3, 06 §4; VM 2026-12-03).
	data, hasData := waylithHeaderData(logHeader(path))
	usesData := a.usesDataFunc(data, hasData)
	if root := logGameRoot(path); root != "" {
		if sameGameRoot(root, st.Ix.Env.GameRoot) {
			game = root
			es, err := a.Store.Envs()
			if err != nil {
				return false, err
			}
			if !usesData(st.Ix.Env) {
				var owners []*env.Environment
				for _, e := range es {
					if e.GameID == st.Ix.Env.GameID && usesData(e) {
						owners = append(owners, e)
					}
				}
				if len(owners) > 0 {
					return false, a.belongsTo(owners, path)
				}
				// Another data folder on this game that no Game Config has (the exe started
				// by hand with -savedatafolder): unknown owner, never this Game Config's run.
				return false, nil
			}
			siblings := 0
			for _, e := range es {
				if e.GameID == st.Ix.Env.GameID && usesData(e) {
					siblings++
				}
			}
			if siblings < 2 {
				return true, nil
			}
		} else {
			if owners := a.envsWithGame(root, usesData); len(owners) > 0 {
				return false, a.belongsTo(owners, path)
			}
			// Another registered game's run on a data folder none of its Game Configs has (its
			// exe started by hand with -savedatafolder): no Game Config is named, as on this
			// game (above), but the log is still not this one's.
			if a.envWithGame(root) != nil {
				return false, fmt.Errorf("log belongs to the game in %s, on a data folder no Game Config uses", root)
			}
			// A game folder no environment has (a log someone sent, a corpus log, or this
			// game before it moved): unknown owner, not another environment's. It can be read
			// and is attributed against this environment, but it is not counted and requests
			// no analysis of another game version. A 1.7 log goes on to the launch records:
			// every 1.7 game writes the same default Logs/Player.log, so another 1.7 Game
			// Config's newer launch still owns it (03 §6.3).
			if !waylithLogFile(path) {
				return false, nil
			}
		}
	}
	if fi, err := os.Stat(path); err == nil {
		if o := a.waylithLogOwner(st.Ix.Env, game, usesData, path, fi.ModTime()); o != nil {
			return false, fmt.Errorf("log belongs to Game Config %s", o.Name)
		}
		src := a.logSource(st, path, fi.ModTime())
		if src.EnvID != "" && src.EnvID != st.Ix.Env.ID {
			if es, err := a.Store.Envs(); err == nil {
				for _, e := range es {
					if e.ID == src.EnvID {
						return false, fmt.Errorf("log belongs to Game Config %s", e.Name)
					}
				}
			}
			return false, fmt.Errorf("log belongs to another Game Config")
		}
		return src.EnvID == st.Ix.Env.ID, nil
	}
	return false, nil
}

// waylithLogOwner is the 1.7+ Game Config whose launch wrote a Waylith-format log that
// a pre-1.7 Game Config would otherwise read: both installs share the default folder, and
// 1.6 never writes that format (VM round 2026-11-22). The owner is the Game Config of the
// newest Waylith launch before the file was written, as for own-folder 1.7 logs (03 §6.3);
// nil when the log is not Waylith's or no Waylith launch precedes it.
//
// For a 1.7+ e the same holds for the default folder's Logs/Player.log, which every 1.7 game
// writes: the newest Waylith launch before the file (e's own included) owns it. This is the
// fallback when the log's header names no registered game (03 §6.3). When the header names
// this game's folder (game, with siblings on it), only that folder's Game Configs compete:
// another 1.7 game's later launch never takes a log its header says this game wrote. Only
// Game Configs on the data folder the header names compete (usesData).
func (a *App) waylithLogOwner(e *env.Environment, game string, usesData func(*env.Environment) bool, path string, mod time.Time) *env.Environment {
	if !waylithLogFile(path) || isWaylith(e) && !strings.EqualFold(filepath.Base(filepath.Dir(path)), "Logs") {
		return nil
	}
	envs, err := a.Store.Envs()
	if err != nil {
		return nil
	}
	var ids []string
	for _, o := range envs {
		if isWaylith(o) && (game == "" || sameGameRoot(game, o.GameRoot)) && usesData(o) {
			ids = append(ids, o.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	r, err := a.Store.LaunchRecordBefore(ids, mod)
	if err != nil || r == nil || r.EnvID == e.ID {
		return nil
	}
	for _, o := range envs {
		if o.ID == r.EnvID {
			return o
		}
	}
	return nil
}

// waylithLogFile says whether path is a 1.7 log: its head (logHeader, past a HugsLib
// preface) has the Waylith banner and no Unity `Mono path[0]`, the search
// waylithHeaderBlock makes (06 §1).
func waylithLogFile(path string) bool {
	return waylithHeaderBlock(logHeader(path)) != nil
}

// envWithGame is the registered environment whose game folder is root (nil: none).
func (a *App) envWithGame(root string) *env.Environment {
	if es := a.envsWithGame(root, nil); len(es) > 0 {
		return es[0]
	}
	return nil
}

// envsWithGame are the registered environments whose game folder is root; with usesData,
// only those on the data folder the log's header names (none when no Game Config of that
// game uses it).
func (a *App) envsWithGame(root string, usesData func(*env.Environment) bool) []*env.Environment {
	es, err := a.Store.Envs()
	if err != nil {
		return nil
	}
	var on []*env.Environment
	for _, e := range es {
		if sameGameRoot(root, e.GameRoot) && (usesData == nil || usesData(e)) {
			on = append(on, e)
		}
	}
	return on
}

// UnregisteredLogGame is the game folder a log's startup header names when it is neither
// this environment's nor any other registered environment's ("" otherwise): a log someone
// sent, a corpus log, or this game before its folder moved. Such a log is attributed
// against this environment, its only candidate, and the output says so (06 §4).
func (a *App) UnregisteredLogGame(st *LoadoutState, path string) string {
	if path == "" {
		return ""
	}
	root := logGameRoot(path)
	if root == "" || sameGameRoot(root, st.Ix.Env.GameRoot) || a.envWithGame(root) != nil {
		return ""
	}
	return root
}

// EnsureLogFileAnalysis checks ownership before considering the log's version.
func (a *App) EnsureLogFileAnalysis(st *LoadoutState, path string, progress func(string)) error {
	own, err := a.logOwner(st, path)
	if err != nil {
		return err
	}
	if !own {
		return nil
	}
	return a.EnsureLogAnalysis(st, LogVersionOf(path), progress)
}

// EnsureAttributionAnalysis is what `archo log` (and MCP analyze_log) runs before
// attributing a log: EnsureLogFileAnalysis, and for logs of this environment's version the
// environment's analysis too. Assembly types and Harmony IDs come only from the analysis
// (06 §2); without it "static constructor of T" names no mod (MCP eval c3, 2026-11-02).
// path "" is pasted text of version textVersion. A log of unknown owner (no record says who
// wrote it, or its game folder is no environment's) is attributed against this environment,
// its only candidate, so it gets this environment's analysis too, but never an analysis of
// another game version. Another environment's log is refused (06 §4; MCP eval 2026-11-04).
func (a *App) EnsureAttributionAnalysis(st *LoadoutState, path, textVersion string, progress func(string)) error {
	version := textVersion
	if path != "" {
		own, err := a.logOwner(st, path)
		if err != nil {
			return err
		}
		version = LogVersionOf(path)
		if !own {
			if mm := LogMM(version); a.GameVersion == "" && mm != "" && mm != st.GameMM() {
				return nil // attributed with whatever facts of its version are stored
			}
			_, err := a.EnsureAnalysis(progress)
			return err
		}
	}
	if mm := LogMM(version); a.GameVersion == "" && mm != "" && mm != st.GameMM() {
		return a.EnsureLogAnalysis(st, version, progress)
	}
	_, err := a.EnsureAnalysis(progress)
	return err
}

// sameGameRoot compares a game folder a log names with a Game Config's, also through
// junctions and symbolic links (a game folder reached by another path).
func sameGameRoot(a, b string) bool {
	return env.PathKey(a) == env.PathKey(b) || env.PathKey(realOrAbs(a)) == env.PathKey(realOrAbs(b))
}

// sameUserData says whether o plays with the user data folder data, as a Waylith header
// names it ("" is the game's default folder: any folder a launch of o leaves without
// -savedatafolder, launchDefaultUserData).
func (a *App) sameUserData(o *env.Environment, data string) bool {
	if data == "" {
		if o.UserDataRoot == "" {
			return true
		}
		for _, d := range a.launchDefaultUserDatas(o.GameRoot) {
			if sameGameRoot(o.UserDataRoot, d) {
				return true
			}
		}
		return false
	}
	return o.UserDataRoot != "" && sameGameRoot(data, o.UserDataRoot)
}

// usesDataFunc says which Game Configs can have written a log whose Waylith header names
// the data folder data (all of them when hasData is false): those on that folder now, and
// those a launch record shows on it, a pack's own folder or the folder before an
// `env set --user-data` (06 §4, 10 §3).
func (a *App) usesDataFunc(data string, hasData bool) func(*env.Environment) bool {
	seen := map[string]bool{}
	return func(o *env.Environment) bool {
		if !hasData {
			return true
		}
		if v, ok := seen[o.ID]; ok {
			return v
		}
		v := a.sameUserData(o, data)
		if !v {
			roots, _ := a.Store.LaunchUserDataRoots(o.ID)
			for _, r := range roots {
				if a.sameUserData(&env.Environment{GameRoot: o.GameRoot, UserDataRoot: r}, data) {
					v = true
					break
				}
			}
		}
		seen[o.ID] = v
		return v
	}
}

// belongsTo is the refusal for a log one of owners wrote: the one whose launch came last
// before the log was written, or all of them when no launch says which.
func (a *App) belongsTo(owners []*env.Environment, path string) error {
	if len(owners) > 1 {
		if fi, err := os.Stat(path); err == nil {
			ids := make([]string, len(owners))
			for i, o := range owners {
				ids[i] = o.ID
			}
			if r, err := a.Store.LaunchRecordBefore(ids, fi.ModTime()); err == nil && r != nil {
				for _, o := range owners {
					if o.ID == r.EnvID {
						owners = []*env.Environment{o}
						break
					}
				}
			}
		}
	}
	names := make([]string, len(owners))
	for i, o := range owners {
		names[i] = o.Name
	}
	return fmt.Errorf("log belongs to Game Config %s", strings.Join(names, " or "))
}

// packOfData is the pack whose user data folder data is (<packs>/<name>/userdata), "" for
// any other folder.
func (a *App) packOfData(data string) string {
	if data == "" || !strings.EqualFold(filepath.Base(data), "userdata") {
		return ""
	}
	dir := filepath.Dir(data)
	if !samePath(filepath.Dir(dir), a.PacksDir()) {
		return ""
	}
	return filepath.Base(dir)
}
