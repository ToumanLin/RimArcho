package app

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/fileop"
	"github.com/ToumanLin/RimArcho/internal/gametest"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Launcher starts a process without waiting for it. Tests replace it; nothing in the test
// suite ever starts the game.
type Launcher func(exe string, args []string, dir string) error

// startReapedTo starts the program detached from RimArcho and waits for it in the background;
// the channel closes when it has exited and been reaped. Unwaited, a game that exits stays a
// zombie child of a long-lived RimArcho (the window) on Linux and macOS until RimArcho exits
// (09 §4). Its output goes to out (nil: none), and it gets the environment entries besides
// RimArcho's own ("" is none).
func startReapedTo(exe string, args []string, dir string, out *os.File, envEntries ...string) (<-chan struct{}, error) {
	cmd := exec.Command(exe, args...)
	cmd.Dir = dir
	if out != nil {
		cmd.Stdout, cmd.Stderr = out, out
	}
	for _, entry := range envEntries {
		if entry != "" {
			cmd.Env = append(cmd.Environ(), entry)
		}
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait() // the game's exit code is not RimArcho's business
		close(done)
	}()
	return done, nil
}

// LaunchPlan is what Launch runs (or would run).
type LaunchPlan struct {
	Method string
	Exe    string
	Args   []string
	Dir    string
	// SteamOff: the Game Config launches through Steam, but the Steam client is not
	// running, so the game starts directly (09 §2 "Without Steam"). The game itself still
	// asks at its main menu on every start without Steam (SteamClientMissing in
	// UIRoot_Entry.Init, Quit / Ignore); RimArcho cannot suppress that without changing the
	// game, and warns about nothing else a game without Steam lacks. Proton never falls back.
	SteamOff bool
	// SteamNoExe: the Game Config launches through Steam, but this Steam game folder lacks
	// the executable Steam's default launch entry starts (steamDefaultExe: RimWorld.exe on
	// Windows since 1.7), so Steam would fail with "missing executable"; the game starts
	// directly instead (09 §2 "Steam's launch entry", GitHub #55). Holds that file's name.
	SteamNoExe string
	// Workshop: a direct launch without the Steam client, so the list's Workshop Mods are
	// linked into Mods/ (09 §3); the game cannot list subscriptions without Steam.
	Workshop bool
	// AppID is steam_appid.txt to write before a direct start ("" when it exists or the
	// launch goes through Steam): without it the game's Steamworks restarts it through
	// Steam (09 §2, 02 §1).
	AppID string
	// SteamEnv is the environment entry that names RimWorld to Steam ("" none). The Mac
	// bundle's own steam_appid.txt says 999999999 (1.7.5028, 1.7.5041), so without it a
	// direct start has no Steam and the game loads no Workshop Mod. The variable comes
	// before the file, and the game's file is left alone.
	SteamEnv string
	// Console is the Player.log a 1.7 game's console is written to ("" none): Waylith writes
	// its file log to the default folder's Logs/ whatever -logfile says (03 §6.3), so a pack
	// or a Game Config with its own data folder started directly gets -NoFileLog and its
	// console in its own data folder instead, as a test run does (10 §3, 20 §2). RimArcho
	// writes the log's header; the game appends.
	Console string
	// consoleEnv is the environment entry that loads the UTF-8 console hook (Console);
	// consoleGame the game folder, whose version and RimWorld.dll the log's header names.
	consoleEnv, consoleGame string
	// saves is the Saves folder the game will use; its newest save is copied when the game
	// starts (12 §4.4).
	saves string
	// copyAlways: copy the newest save even when saves.launch_copy is off (a pack launched
	// without DLC it needs, 10 §3: a save made then can be undone).
	copyAlways bool
}

// Command renders the plan as a command line.
func (p *LaunchPlan) Command() string {
	parts := []string{quoteArg(p.Exe)}
	for _, a := range p.Args {
		parts = append(parts, quoteArg(a))
	}
	return strings.Join(parts, " ")
}

func quoteArg(s string) string {
	if strings.ContainsAny(s, " \t") {
		return `"` + s + `"`
	}
	return s
}

// ErrLaunchBlocked is wrapped by Launch refusals.
var ErrLaunchBlocked = errors.New("launch blocked")

// ErrSteamNotFound is the refusal of a Steam launch with no Steam client to start it; the
// GUI offers to start the game directly instead (16 §2.3).
var ErrSteamNotFound = errors.New("Steam not found")

// Launch plays the current list (09 §2): no game may be running in any environment; then
// the list is written to the game exactly as archo save does (Mods/ links, ModsConfig.xml,
// a version with source "launch" unless the list equals the newest version), the launch is
// recorded and the game started. Nothing blocks on edits since the last write: launching is
// the write. dryRun computes the same preview and writes nothing.
func (a *App) Launch(dryRun bool) (*SaveResult, error) { return a.LaunchWith(dryRun, false) }

// LaunchWith is Launch that, with move, first moves plain Mods/ folders in the way of a
// deployed copy into the lock library (09 §3; --move-duplicates).
//
// The launch is a parent row in the operation log (13 §1.3); the ModsConfig.xml write and
// the link counts hang under it.
func (a *App) LaunchWith(dryRun, move bool) (res *SaveResult, err error) {
	o := a.opStart(dryRun, func() oplog.Row { return oplog.Row{Op: oplog.Launch, EnvID: a.opEnv()} })
	defer func() { o.end(err, launchDetail(res)) }()
	// A resident test session's game gives way to the player's (20 §2); before the launch
	// lock, which its supervisor's ending may take.
	stopped, err := a.residentStopAll("the player launched the game", dryRun)
	if err != nil {
		return nil, err
	}
	defer func() {
		if res != nil {
			res.StoppedSessions = stopped
		}
	}()
	unlock, err := a.waitLaunch()
	if err != nil {
		return nil, err
	}
	defer unlock()
	if err := a.checkLaunchArgs(); err != nil {
		return nil, err
	}
	if err := a.checkNoGame(); err != nil && !(dryRun && a.residentGame(err)) {
		return nil, err
	}
	st, err := a.Loadout() // step 2: an external change is attributed first (07 §4.3)
	if err != nil {
		return nil, err
	}
	e := st.Ix.Env
	if o != nil {
		o.note(func(r *oplog.Row) { r.EnvID, r.Subject = e.ID, st.Plan.Name })
		st.op = &opWrite{h: o.parent()}
		defer func() {
			if st.op.wrote {
				o.begin()
			}
		}()
	}
	if e.UserDataRoot == "" {
		return nil, errors.New("the Game Config has no user data directory; set one with archo env set --user-data <dir>")
	}
	// The command first: a missing Steam or executable refuses before anything is written.
	p, err := a.gamePlan(e, e.UserDataRoot)
	if err != nil {
		return nil, err
	}
	// 1.7 ignores -logfile: a direct start in the Game Config's own data folder writes its
	// console to that folder's Player.log, as a pack does (03 §6.3, 10 §3)
	p.useConsoleLog(e.GameRoot, isWaylith(e))
	st.workshopLinks = p.Workshop
	r, err := a.writeGame(st, dryRun, true, move)
	if err != nil {
		return nil, err
	}
	r.Warnings = sameWarnings(r.Warnings)
	// A launch past a warning that may cost a save copies the newest save as the game starts,
	// even with automatic copies off (12 §4.4).
	p.copyAlways = launchRisks(r.Warnings, func(id string) bool { return st.List.Index(id) >= 0 })
	r.Launch = p
	if dryRun {
		return r, nil
	}
	o.begin()
	if p.Console != "" {
		if err := a.keepDefaultLogs(e); err != nil {
			r.Warnings = append(r.Warnings, Warning{Kind: "log-pending", Text: "Game log recovery pending: " + err.Error(), Args: []string{err.Error()}})
		}
	}
	if err := a.startGame(p); err != nil {
		return r, err
	}
	// Recorded once the game started, so a failed start leaves no launch for logs to match.
	// The record names the plan, the list's fingerprint and the version played (09 §1).
	vn := r.Version
	if r.Unchanged && st.Latest != nil {
		vn = st.Latest.N
	}
	record := &store.LaunchRecord{EnvID: e.ID, GameID: e.GameID, UserDataRoot: e.UserDataRoot, EnvName: e.Name, PlanID: st.Plan.ID, Started: a.Now().UTC(),
		Method: p.Method, Command: p.Command(), Fingerprint: ListFingerprint(st.List), VersionN: vn}
	if err := a.Store.AddLaunchRecord(record); err != nil {
		return r, err
	}
	var enabled []string
	for _, en := range st.List {
		enabled = append(enabled, en.Instance)
	}
	if err := a.Store.CountCreditSession(record.ID, enabled); err != nil {
		log.Printf("game started; cannot count credit session for launch %d: %v", record.ID, err)
	}
	return r, nil
}

func (a *App) startGame(p *LaunchPlan) error {
	if err := a.writeAppID(p); err != nil {
		return err
	}
	// Unity truncates an explicit -logfile instead of preserving the previous run, so the
	// log moves to Player-prev.log first. A launcher that fails started no game: the logs
	// go back where they were (03 §6.3).
	var rotated []*logRotation
	restore := func() {
		for i := len(rotated) - 1; i >= 0; i-- {
			rotated[i].undo()
		}
	}
	var logPaths []string
	for i, arg := range p.Args {
		if arg == "-logfile" && i+1 < len(p.Args) {
			logPaths = append(logPaths, p.Args[i+1])
		}
	}
	if p.Console != "" {
		logPaths = append(logPaths, p.Console)
	}
	for _, path := range logPaths {
		r, err := rotatePlayerLog(path)
		if err != nil {
			restore()
			return err
		}
		rotated = append(rotated, r)
	}
	var console *os.File
	if p.Console != "" {
		f, err := a.openConsoleLog(p)
		if err != nil {
			restore()
			return err
		}
		console = f
		defer console.Close() // the game holds its own handle
		prev := restore
		restore = func() {
			console.Close()
			fileop.Remove(p.Console)
			prev()
		}
	}
	// The newest save is copied alongside the start, never before it (12 §4.4): a copy
	// that fails or is slow does not hold the game back.
	a.startLaunchCopy(p.saves, p.copyAlways)
	var err error
	switch {
	case a.Launcher != nil:
		err = a.Launcher(p.Exe, p.Args, p.Dir)
	case console != nil:
		var done <-chan struct{}
		done, err = startReapedTo(p.Exe, p.Args, p.Dir, console, p.consoleEnv, p.SteamEnv)
		if err == nil {
			// the exit stub is written now: the player's own logs go back (keepDefaultLogs)
			go func() { <-done; a.restoreDefaultLogs(nil) }()
		}
	default:
		_, err = startReapedTo(p.Exe, p.Args, p.Dir, nil, p.SteamEnv)
	}
	if err != nil {
		restore()
		return err
	}
	a.Pace.GameStarted()
	for _, r := range rotated {
		r.done()
	}
	return nil
}

// logRotation is one Player.log moved to Player-prev.log before a launch; the older
// Player-prev.log waits beside it until the launch is known.
type logRotation struct{ path, prev, kept string }

// rotatePlayerLog moves path to Player-prev.log beside it (nil when path does not exist).
func rotatePlayerLog(path string) (*logRotation, error) {
	dir := filepath.Dir(path)
	r := &logRotation{path: path, prev: filepath.Join(dir, "Player-prev.log"), kept: filepath.Join(dir, "Player-prev.log.rimarcho-kept")}
	if err := r.recover(); err != nil {
		return nil, err
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	// A kept log a started game left is older than Player-prev.log.
	if err := fileop.Remove(r.kept); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if err := fileop.Rename(r.prev, r.kept); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if err := fileop.Rename(path, r.prev); err != nil {
		_ = fileop.Rename(r.kept, r.prev)
		return nil, err
	}
	return r, nil
}

// recover puts both logs back where a RimArcho that ended before its game started left them:
// moved on, with no log of a game in their place. Without it the next launch would push out
// the last game's log.
func (r *logRotation) recover() error {
	fi, err := os.Stat(r.path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	kept := exists(r.kept)
	if err == nil {
		if !onlyConsoleHeader(r.path, fi.Size()) {
			if kept && !exists(r.prev) {
				return fileop.Rename(r.kept, r.prev)
			}
			return nil
		}
		if err := fileop.Remove(r.path); err != nil {
			return err
		}
	} else if !kept {
		return nil // the game's first log, or the player took it away
	}
	if err := fileop.Rename(r.prev, r.path); err != nil && !os.IsNotExist(err) {
		return err
	}
	if kept {
		return fileop.Rename(r.kept, r.prev)
	}
	return nil
}

// onlyConsoleHeader: the console log openConsoleLog made, to which no game wrote a line.
func onlyConsoleHeader(path string, size int64) bool {
	if size == 0 {
		return true
	}
	if size > 64<<10 {
		return false
	}
	b, err := os.ReadFile(path)
	if err != nil || !bytes.HasPrefix(b, []byte("=== Waylith log ===\n")) {
		return false
	}
	_, after, ok := bytes.Cut(b, []byte("\nCommand:   "))
	_, rest, _ := bytes.Cut(after, []byte("\n"))
	return ok && len(bytes.TrimSpace(rest)) == 0
}

// undo puts both logs back after a failed launch.
func (r *logRotation) undo() {
	if r == nil {
		return
	}
	if err := fileop.Rename(r.prev, r.path); err == nil {
		_ = fileop.Rename(r.kept, r.prev)
	}
}

// done forgets the older log once the game started.
func (r *logRotation) done() {
	if r != nil {
		_ = fileop.Remove(r.kept)
	}
}

// gamePlan is how the environment's game is started with userData as its data folder:
// Steam or the executable, -savedatafolder when it is not the default, the launch arguments.
func (a *App) gamePlan(e *env.Environment, userData string) (*LaunchPlan, error) {
	if err := validateStoredLaunchArgs(e.Name, a.LaunchArgs(e.ID)); err != nil {
		return nil, err
	}
	p := &LaunchPlan{Method: e.Launch, Dir: e.GameRoot}
	if userData != "" {
		p.saves = filepath.Join(userData, "Saves")
	}
	goos := a.Detect.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	proton := goos == "linux" && env.IsProtonGame(e.GameRoot)
	method := e.Launch
	steamOn := proton || a.steamRunning()
	if method == "steam" && !steamOn {
		// Without Steam (09 §2): the Steam client is not running, so the game starts
		// directly instead of Steam starting first. Proton games always need Steam.
		method, p.SteamOff = "direct", true
	}
	if method == "steam" && !proton {
		if exe := steamDefaultExe(goos); exe != "" && inSteamLibrary(e.GameRoot) && !fileExists(filepath.Join(e.GameRoot, exe)) {
			method, p.SteamNoExe = "direct", exe
		}
	}
	defaultUserData := a.launchDefaultUserData(e.GameRoot, method)
	if proton && method != "steam" {
		return nil, fmt.Errorf("%w: Proton games must launch through Steam; use archo env set --launch steam", ErrLaunchBlocked)
	}
	var extra []string
	if userData != "" && env.PathKey(userData) != env.PathKey(defaultUserData) {
		extra = append(extra, "-savedatafolder="+userData, "-logfile", filepath.Join(userData, "Player.log"))
	}
	argv, err := storedLaunchArgs(a.LaunchArgs(e.ID))
	if err != nil {
		return nil, err
	}
	extra = append(extra, argv...) // 16 §2.14
	if proton {
		extra = protonDataArgs(extra)
	}
	switch method {
	case "steam":
		p.Exe, p.Args = env.SteamCommand(a.Detect)
		if p.Exe == "" {
			if proton {
				return nil, fmt.Errorf("%w: Steam is required for Proton games; install Steam or add it to PATH", ErrLaunchBlocked)
			}
			return nil, fmt.Errorf("%w: %w; use archo env set --launch direct", ErrLaunchBlocked, ErrSteamNotFound)
		}
		p.Args = append(p.Args, "-applaunch", env.WorkshopAppID)
		p.Args = append(p.Args, extra...)
	default:
		p.Method = "direct"
		// 1.7 is RimWorld.exe, 1.6 RimWorldWin64.exe; a 1.6 install updated to 1.7 can
		// keep the old program, which must not start in its place
		win := []string{"RimWorldWin64.exe", "RimWorld.exe"}
		if env.WaylithVersion(env.ReadGameVersion(e.GameRoot)) {
			win = []string{"RimWorld.exe", "RimWorldWin64.exe"}
		}
		names := append(win, "RimWorldLinux")
		if goos == "linux" {
			names = win
			// native first: 1.7's RimWorld or 1.6's RimWorldLinux (Steam's Linux 1.7, VM 2026-12-10)
			if exe := env.LinuxProgram(e.GameRoot); exe != "" {
				names = append([]string{filepath.Base(exe)}, win...)
			}
		}
		if goos == "darwin" {
			names = nil
			// A bundle is a folder: its program is Contents/MacOS/<CFBundleExecutable>,
			// started as `open` would, with the arguments.
			if b := env.MacBundle(e.GameRoot, e.GameVersion); b != "" {
				if p.Exe = env.BundleExecutable(b); p.Exe == "" {
					return nil, fmt.Errorf("%w: %s has no program in Contents/MacOS", ErrLaunchBlocked, b)
				}
			}
		}
		for _, name := range names {
			if st, err := os.Stat(filepath.Join(e.GameRoot, name)); err == nil && !st.IsDir() {
				p.Exe = filepath.Join(e.GameRoot, name)
				break
			}
		}
		if p.Exe == "" {
			return nil, fmt.Errorf("%w: no game executable in %s", ErrLaunchBlocked, e.GameRoot)
		}
		p.Args = extra
		p.Workshop = !steamOn
		// Steamworks reads steam_appid.txt from the working folder. 1.7's Mac bundle ships
		// one beside its program (real Mac, 2026-12-08): the program starts there and
		// nothing is written.
		if dir := filepath.Dir(p.Exe); goos == "darwin" && fileExists(filepath.Join(dir, AppIDFile)) {
			p.Dir = dir
			if b, err := os.ReadFile(filepath.Join(dir, AppIDFile)); err == nil && strings.TrimSpace(string(b)) != env.WorkshopAppID {
				p.SteamEnv = "SteamAppId=" + env.WorkshopAppID
			}
		} else if appid := filepath.Join(e.GameRoot, AppIDFile); !fileExists(appid) {
			p.AppID = appid
		}
	}
	return p, nil
}

// protonDataArgs gives a Proton game its data and log folders as Wine sees them (09 §2):
// the host path on drive Z:, which every Proton prefix maps to /, so
// -savedatafolder=/home/me/x becomes -savedatafolder=Z:\home\me\x. Relative and Windows
// paths are left alone.
func protonDataArgs(args []string) []string {
	out := append([]string(nil), args...)
	z := func(p string) string {
		if !strings.HasPrefix(p, "/") {
			return p
		}
		return "Z:" + strings.ReplaceAll(path.Clean(p), "/", `\`)
	}
	for i := 0; i < len(out); i++ {
		key := strings.ToLower(out[i])
		switch {
		case strings.HasPrefix(key, "-savedatafolder="):
			n := len("-savedatafolder=")
			out[i] = out[i][:n] + z(out[i][n:])
		case (key == "-savedatafolder" || key == "-logfile") && i+1 < len(out):
			i++
			out[i] = z(out[i])
		}
	}
	return out
}

// steamDefaultExe is the executable of RimWorld's default Steam launch entry for the
// system, the one `steam -applaunch 294100` starts (09 §2 "Steam's launch entry"). Since
// 1.7 (2026-12-03) Steam's app info for 294100 names RimWorld.exe for 64-bit Windows; the
// 1.6-and-earlier branches have their own entry (RimWorldWin64.exe) that only the library's
// Play button picks. macOS (app info read on the real Mac, 2026-12-08): the default entry is
// RimWorld.app, "RimWorld (1.6 and earlier)" RimWorldMac.app. Linux: "" (not checked).
func steamDefaultExe(goos string) string {
	switch goos {
	case "windows":
		return "RimWorld.exe"
	case "darwin":
		return "RimWorld.app"
	}
	return ""
}

// inSteamLibrary: the game folder is Steam's own copy (…/steamapps/common/<folder>), the one
// a Steam launch starts.
func inSteamLibrary(gameRoot string) bool {
	common := filepath.Dir(filepath.Clean(gameRoot))
	return strings.EqualFold(filepath.Base(common), "common") && strings.EqualFold(filepath.Base(filepath.Dir(common)), "steamapps")
}

// AppIDFile is the file that tells the game's Steamworks it was started on purpose
// outside Steam. Without it SteamAPI_RestartAppIfNecessary (Verse.Steam.SteamManager)
// quits the game and starts it again through Steam, so "direct" would still launch Steam.
const AppIDFile = "steam_appid.txt"

// appIDMeta records that RimArcho wrote a game's steam_appid.txt (uninstall removes it).
func appIDMeta(gameRoot string) string { return "steam-appid:" + env.PathKey(gameRoot) }

// writeAppID writes steam_appid.txt for a direct start (09 §2, 02 §1): only when it is
// missing, never over the player's or another tool's file, and recorded as RimArcho's.
func (a *App) writeAppID(p *LaunchPlan) error {
	if p.AppID == "" || fileExists(p.AppID) {
		return nil
	}
	if err := writeWhole(p.AppID, []byte(env.WorkshopAppID)); err != nil {
		return fmt.Errorf("cannot write %s (the game would restart through Steam without it): %w", p.AppID, err)
	}
	return a.Store.SetMeta(appIDMeta(filepath.Dir(p.AppID)), "1")
}

// steamRunning reports whether the Steam client runs (SteamRunning in tests).
func (a *App) steamRunning() bool {
	if a.SteamRunning != nil {
		return a.SteamRunning()
	}
	return steamClientRunning()
}

// launchDefaultUserData is the folder a launch by method leaves without -savedatafolder:
// the game's default, except that a native Linux game started directly (not through
// Steam's runtime) uses the home's default.
func (a *App) launchDefaultUserData(gameRoot, method string) string {
	goos := a.Detect.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	if goos == "linux" && method != "steam" && !env.IsProtonGame(gameRoot) {
		return a.DefaultUserData()
	}
	return a.DefaultUserData(gameRoot)
}

// launchDefaultUserDatas is every folder launchDefaultUserData gives for gameRoot, by any
// method: what a log header without -savedatafolder can mean.
func (a *App) launchDefaultUserDatas(gameRoot string) []string {
	d := a.launchDefaultUserData(gameRoot, "steam")
	if o := a.launchDefaultUserData(gameRoot, "direct"); env.PathKey(o) != env.PathKey(d) {
		return []string{d, o}
	}
	return []string{d}
}

// useConsoleLog makes a direct 1.7 start write its log to its own data folder (Console):
// -logfile, which Waylith ignores, gives way to -NoFileLog, and the console goes to the
// path -logfile named. Other plans are left as they are; a start through Steam cannot hand
// the game its output and keeps -logfile.
func (p *LaunchPlan) useConsoleLog(gameRoot string, waylith bool) {
	if !waylith || p.Method != "direct" {
		return
	}
	p.consoleGame = gameRoot
	for i := 0; i+1 < len(p.Args); i++ {
		if p.Args[i] == "-logfile" {
			p.Console = p.Args[i+1]
			p.Args = append(append(append([]string(nil), p.Args[:i]...), "-NoFileLog"), p.Args[i+2:]...)
			return
		}
	}
}

// openConsoleLog creates p.Console with the header of the game's own log (the version, the
// command line, which says whose run it is, 03 §6.3) and the console hook beside it.
func (a *App) openConsoleLog(p *LaunchPlan) (*os.File, error) {
	dir := filepath.Dir(p.Console)
	if err := fileop.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	hook, err := gametest.UTF8ConsoleEnv(dir)
	if err != nil {
		return nil, err
	}
	p.consoleEnv = hook
	f, err := os.OpenFile(p.Console, os.O_WRONLY|os.O_CREATE|os.O_TRUNC|os.O_APPEND, 0o644)
	if err != nil {
		return nil, err
	}
	fileop.Done("create", p.Console)
	version := strings.TrimSpace(env.ReadGameVersion(p.consoleGame))
	version = consoleVersionRev.ReplaceAllString(version, `${1}.${2}`)
	// The command as Waylith's own header writes it: the game's RimWorld.dll and the arguments.
	command := (&LaunchPlan{Exe: filepath.Join(env.ProgramDir(p.consoleGame), "RimWorld.dll"), Args: p.Args}).Command()
	if _, err := fmt.Fprintf(f, "=== Waylith log ===\nStarted:   %s\nVersion:   %s\nLog file:  %s\nCommand:   %s\n\n",
		a.Now().Format("2006-01-02 15:04:05.000 -07:00"), version, p.Console, command); err != nil {
		f.Close()
		return nil, err
	}
	fileop.Done("write", p.Console)
	return f, nil
}

// consoleVersionRev turns Version.txt's "1.7.5028 rev893" into the log header's 1.7.5028.893.
var consoleVersionRev = regexp.MustCompile(`^(\d+\.\d+\.\d+) rev(\d+)$`)
