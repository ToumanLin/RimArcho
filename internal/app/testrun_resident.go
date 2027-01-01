package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/fileop"
	"github.com/ToumanLin/RimArcho/internal/gametest"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// A resident session (20 §2) keeps one offline, hidden 1.7 game alive at the main menu so
// that test runs of the same Mod list skip the cold start. Its supervisor is an archo process
// of its own (`archo test session serve`): it starts the game, which dies with it (a job
// object, gametest), and ends the session when it is idle too long, when it is asked to stop,
// when its owner (the archo mcp that started it) is gone, or when the game exits, crashes or
// touches Steam. Runs and queries are other archo processes: they talk to the game's test hook
// through files in the session folder, one at a time (the session lock). A run whose plan's
// Mod list or Mod files differ from the session's is refused: a resident game never tests a
// stale list.

// residentDir is a Game Config's session folder under its test folder.
const residentDir = "resident"

// ResidentIdleDefault ends a session nobody used for this long: the maintainer kept 30
// minutes for every session, MCP ones included (2026-12-11).
const ResidentIdleDefault = 30 * time.Minute

// ResidentOptions start a session.
type ResidentOptions struct {
	Env, Plan string
	// Idle: end the session after this long without a run or query (default 30 minutes).
	Idle    time.Duration
	Visible bool
	// Owner: end the session when this process exits (0: none). An MCP server passes its own.
	Owner    int
	Timeout  time.Duration // the cold start's limit (default 10 minutes)
	Progress func(string)
}

// ResidentSession is a session's record, session.json in its folder.
type ResidentSession struct {
	Env         string `json:"env"`
	Plan        string `json:"plan"`
	GameVersion string `json:"game_version"`
	// State: starting, ready or ended (EndReason says why).
	State      string `json:"state"`
	EndReason  string `json:"end_reason,omitempty"`
	Supervisor int    `json:"supervisor_pid"`
	Owner      int    `json:"owner_pid,omitempty"`
	GamePID    int    `json:"game_pid,omitempty"`
	Started    string `json:"started"`
	// ColdSeconds: the game's launch to the main menu.
	ColdSeconds float64 `json:"cold_seconds,omitempty"`
	IdleSeconds int     `json:"idle_seconds"`
	Window      string  `json:"window"`
	// List: the session's Mods in load order (packageIds); Stamps: each Mod folder's files,
	// as a count, total size and newest change (residentStamp).
	List    []string          `json:"list"`
	Stamps  map[string]string `json:"stamps"`
	Missing []TestRunMissing  `json:"missing,omitempty"`
	Mods    string            `json:"mods_folder"`
	Data    string            `json:"data"`
	Game    string            `json:"game_dir"` // the hook's folder: Player.log, request.txt, response.json
	LogPath string            `json:"log_path"`
	// LoadBytes: the log up to the main menu (Mod loading); every run's log starts with it,
	// so a run reports the list's load errors as a cold run does.
	LoadBytes int64                     `json:"load_bytes"`
	Offline   *gametest.OfflineEvidence `json:"offline,omitempty"`
	Error     string                    `json:"error,omitempty"`
	// Alive and IdleFor are filled when the record is read: the supervisor runs, and the
	// time since the last run or query.
	Alive   bool    `json:"alive"`
	IdleFor float64 `json:"idle_for_seconds,omitempty"`
	dir     string
}

func (a *App) residentBase(envID string) string {
	return filepath.Join(a.Home, "tests", envID, residentDir)
}

// readResident reads a session folder's record; nil when there is none.
func readResident(dir string) (*ResidentSession, error) {
	b, err := os.ReadFile(filepath.Join(dir, "session.json"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var s ResidentSession
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("test session: reading %s: %w", dir, err)
	}
	s.dir = dir
	s.Alive = s.State != "ended" && store.ProcessAlive(s.Supervisor)
	if s.State != "ended" && !s.Alive {
		s.State, s.EndReason = "ended", "its supervisor is gone (killed); its game went with it"
	}
	if st, err := os.Stat(filepath.Join(dir, "activity")); err == nil && s.Alive {
		s.IdleFor = time.Since(st.ModTime()).Round(time.Second).Seconds()
	}
	return &s, nil
}

func writeResident(s *ResidentSession) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(s.dir, "session.json")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return renameRead(tmp, path)
}

// renameRead renames from over to, a file other processes read at any moment. Windows refuses
// that while one has it open ("Access is denied"), for the length of a read: it is tried again
// for up to two seconds.
func renameRead(from, to string) error {
	for end := time.Now().Add(2 * time.Second); ; time.Sleep(10 * time.Millisecond) { // not scheduled: waits for a reader to close the file
		err := fileop.Rename(from, to)
		if err == nil || !os.IsPermission(err) && !sharingViolation(err) || time.Now().After(end) {
			return err
		}
	}
}

// writeWhole writes a file whole or not at all: a RimArcho that ends in between leaves the one
// before.
func writeWhole(path string, data []byte) error {
	tmp := path + ".rimarcho-tmp"
	if err := fileop.WriteFile(tmp, data, 0o644); err != nil {
		_ = fileop.Remove(tmp)
		return err
	}
	if err := renameRead(tmp, path); err != nil {
		_ = fileop.Remove(tmp)
		return err
	}
	return nil
}

// touchResident marks the session used now (the idle timeout counts from here).
func touchResident(dir string) {
	path := filepath.Join(dir, "activity")
	now := time.Now()
	if os.Chtimes(path, now, now) != nil {
		os.WriteFile(path, nil, 0o644)
	}
}

// ResidentSessions lists the sessions of every Game Config, live ones first.
func (a *App) ResidentSessions() ([]*ResidentSession, error) {
	dirs, _ := filepath.Glob(filepath.Join(a.Home, "tests", "*", residentDir))
	var out []*ResidentSession
	for _, d := range dirs {
		s, err := readResident(d)
		if err != nil {
			return nil, err
		}
		if s != nil {
			out = append(out, s)
		}
	}
	slices.SortStableFunc(out, func(x, y *ResidentSession) int {
		if x.Alive != y.Alive {
			if x.Alive {
				return -1
			}
			return 1
		}
		return strings.Compare(x.Env, y.Env)
	})
	return out, nil
}

// residentEnd is why a session ends now, or "": stop asked (stopWhy: why, when the stop file
// says), the owner gone, idle too long, or the game's own end (gameEnd from
// gametest.Live.Watch).
func residentEnd(now, lastUse time.Time, idle time.Duration, stopAsked bool, stopWhy string, ownerGone bool, gameEnd string) string {
	switch {
	case gameEnd != "":
		return "the game ended: " + gameEnd
	case stopAsked && stopWhy != "":
		return "stopped: " + stopWhy
	case stopAsked:
		return "stopped"
	case ownerGone:
		return "the archo process that owned it exited"
	case idle > 0 && now.Sub(lastUse) >= idle:
		return fmt.Sprintf("idle for %s", idle)
	}
	return ""
}

// residentStamp sums up a Mod folder's files: how many, their total size and the newest
// change. Any edit, addition or removal in the folder changes it.
func residentStamp(dir string) string {
	var n, size int64
	var newest time.Time
	filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		n++
		size += info.Size()
		if info.ModTime().After(newest) {
			newest = info.ModTime()
		}
		return nil
	})
	return fmt.Sprintf("%d files, %d bytes, newest %s", n, size, newest.UTC().Format(time.RFC3339Nano))
}

// residentStampWorkers is how many Mod folders residentStamps reads at once: on a 1,140-Mod
// list (149,815 files) one after another took 4-12 s per resident run, 16 at once 1.2-1.7 s
// (decision 2026-12-12).
const residentStampWorkers = 16

// residentStamps stamps each folder in dirs (packageId -> folder), residentStampWorkers at a time.
func residentStamps(dirs map[string]string) map[string]string {
	stamps := make(map[string]string, len(dirs))
	type job struct{ pkg, dir string }
	jobs := make(chan job)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for w := 0; w < min(residentStampWorkers, len(dirs)); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				s := residentStamp(j.dir)
				mu.Lock()
				stamps[j.pkg] = s
				mu.Unlock()
			}
		}()
	}
	for pkg, dir := range dirs {
		jobs <- job{pkg, dir}
	}
	close(jobs)
	wg.Wait()
	return stamps
}

// residentList is a plan's Mods in order and the stamps of the folders the game would load.
func residentList(st *LoadoutState) ([]string, map[string]string) {
	var list []string
	dirs := map[string]string{}
	for _, e := range st.List {
		m := st.Ix.ByID[e.Instance]
		if m == nil {
			list = append(list, "missing:"+normPkg(e.Missing))
			continue
		}
		pkg := normPkg(m.PackageID)
		list = append(list, pkg)
		if m.Kind == source.Official {
			continue // changes only with the game, whose version the session also compares
		}
		if real, err := source.RealPath(st.Ix.ModDir(m)); err == nil {
			dirs[pkg] = real
		}
	}
	return list, residentStamps(dirs)
}

// residentStale says why a session cannot test this plan's list now, or "".
func residentStale(s *ResidentSession, gameVersion string, list []string, stamps map[string]string) string {
	if s.GameVersion != gameVersion {
		return fmt.Sprintf("the game is %s now; the session's game was %s", gameVersion, s.GameVersion)
	}
	if !slices.Equal(s.List, list) {
		for i := 0; i < max(len(list), len(s.List)); i++ {
			if i >= len(list) || i >= len(s.List) || list[i] != s.List[i] {
				was, now := "(end)", "(end)"
				if i < len(s.List) {
					was = s.List[i]
				}
				if i < len(list) {
					now = list[i]
				}
				return fmt.Sprintf("the Mod list differs from the session's at position %d: %s, the session has %s", i+1, now, was)
			}
		}
	}
	keys := make([]string, 0, len(stamps))
	for k := range stamps {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		if s.Stamps[k] != stamps[k] {
			return fmt.Sprintf("the files of %s changed since the session started (now %s; at its start %s)", k, stamps[k], s.Stamps[k])
		}
	}
	return ""
}

// residentLock takes the session's lock for one run or query; the returned func releases it.
func residentLock(ctx context.Context, dir string, wait time.Duration) (func(), error) {
	path := filepath.Join(dir, "lock")
	end := time.Now().Add(wait)
	for {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			fmt.Fprintf(f, "%d\n", os.Getpid())
			f.Close()
			return func() { os.Remove(path) }, nil
		}
		var pid int
		if b, err := os.ReadFile(path); err == nil {
			fmt.Sscanf(string(b), "%d", &pid)
			if pid > 0 && !store.ProcessAlive(pid) {
				os.Remove(path) // its holder was killed
				continue
			}
		}
		if time.Now().After(end) {
			return nil, fmt.Errorf("test session: another run or query (process %d) is using the session; try again when it is done", pid)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// ResidentServe is the supervisor (`archo test session serve`): it starts the plan's game
// offline and hidden, keeps it until the session ends, then stops it and removes its links.
func (a *App) ResidentServe(ctx context.Context, o ResidentOptions) (err error) {
	prevEnv := a.EnvName
	if o.Env != "" {
		a.EnvName = o.Env
		defer func() { a.EnvName = prevEnv }()
	}
	e, err := a.Env()
	if err != nil {
		return err
	}
	dir := a.residentBase(e.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	s := &ResidentSession{Env: e.Name, GameVersion: e.GameVersion, State: "starting", Supervisor: os.Getpid(), Owner: o.Owner,
		Started: a.Now().UTC().Format(time.RFC3339), IdleSeconds: int(o.Idle.Seconds()), Window: "hidden", dir: dir,
		Mods: filepath.Join(dir, offlineModsDir), Data: filepath.Join(dir, "userdata"), Game: filepath.Join(dir, "game")}
	if o.Visible {
		s.Window = "visible"
	}
	os.Remove(filepath.Join(dir, "stop"))
	os.Remove(filepath.Join(dir, "lock"))
	touchResident(dir)
	if err := writeResident(s); err != nil {
		return err
	}
	end := func(reason string, cause error) error {
		s.State, s.EndReason, s.Alive = "ended", reason, false
		if cause != nil {
			s.Error = cause.Error()
		}
		return errors.Join(cause, writeResident(s))
	}
	live, undo, err := a.residentStart(ctx, o, s)
	if err != nil {
		return end("it did not start", err)
	}
	s.State = "ready"
	touchResident(dir) // the idle time counts from here, not from the cold start
	if err := writeResident(s); err != nil {
		return errors.Join(err, live.Stop(), undo())
	}
	if o.Progress != nil {
		o.Progress(fmt.Sprintf("session ready: game %d at the main menu after %.0f s", s.GamePID, s.ColdSeconds))
	}
	reason := ""
	tick := time.NewTicker(time.Second) // not scheduled: the supervisor's poll of its game and the stop, idle and owner checks
	defer tick.Stop()
	for reason == "" {
		select {
		case <-ctx.Done():
			reason = "the supervisor was cancelled"
		case <-tick.C:
		}
		if reason != "" {
			break
		}
		lastUse := time.Now()
		if st, err := os.Stat(filepath.Join(dir, "activity")); err == nil {
			lastUse = st.ModTime()
		}
		why, stopErr := os.ReadFile(filepath.Join(dir, "stop"))
		reason = residentEnd(time.Now(), lastUse, o.Idle, stopErr == nil, strings.TrimSpace(string(why)), o.Owner > 0 && !store.ProcessAlive(o.Owner), live.Watch())
		if reason == "" {
			a.residentRecover(ctx, s, o.Progress)
		}
	}
	s.Offline = live.Evidence()
	stopErr := errors.Join(live.Stop(), undo())
	os.Remove(filepath.Join(dir, "stop"))
	return end(reason, stopErr)
}

// residentStart prepares the session's data and links and starts the game to the menu.
func (a *App) residentStart(ctx context.Context, o ResidentOptions, s *ResidentSession) (*gametest.Live, func() error, error) {
	unlock, err := a.lockLaunch()
	if err != nil {
		return nil, nil, err
	}
	defer unlock()
	st, err := a.testRunState(TestRunOptions{Plan: o.Plan})
	if err != nil {
		return nil, nil, err
	}
	e := st.Ix.Env
	if !waylithGame(e) {
		return nil, nil, fmt.Errorf("test session: a resident game needs RimWorld 1.7 (the test hook keeps it off Steam); this Game Config has %s", e.GameVersion)
	}
	s.Plan = PlanRef(st.Plan)
	s.List, s.Stamps = residentList(st)
	base := filepath.Join(a.Home, "tests", e.ID)
	protected := []string{e.GameRoot, e.UserDataRoot, a.DefaultUserData(e.GameRoot)}
	for _, path := range []string{base, s.dir, s.Data, s.Game} {
		if err := testRunPath(a.Home, path, protected); err != nil {
			return nil, nil, err
		}
	}
	if err := a.removeTestLinks(s.dir); err != nil { // a killed supervisor's
		return nil, nil, err
	}
	off, blocked, err := a.planOffline(st, s.dir, nil)
	if err != nil {
		return nil, nil, err
	}
	undo, err := a.startOffline(s.dir, off)
	if err != nil {
		return nil, nil, err
	}
	st.testOffline = off.mods
	s.Missing = testRunMissing(st, blocked)
	fail := func(err error) (*gametest.Live, func() error, error) { return nil, nil, errors.Join(err, undo()) }
	if err := a.prepareTestConfig(st, s.Data, protected, nil); err != nil {
		return fail(err)
	}
	if _, err := a.copyTestTextures(ctx, e, s.Data, off.mods, off.add, o.Progress); err != nil {
		return fail(err)
	}
	hidden := hiddenRun(TestRunOptions{Visible: o.Visible}, true, a.testRunGOOS())
	if !hidden {
		s.Window = "visible"
	}
	// The map runs' self-check compares with the game without Mods: get it now, once per build.
	if o.Progress != nil {
		o.Progress("self-check baseline: the game's own issues without Mods (once per game build)")
	}
	if _, err := a.selfCheckBaseline(ctx, st, base, off, hidden); err != nil {
		return fail(fmt.Errorf("test session: %w", err))
	}
	if err := os.MkdirAll(s.Game, 0o755); err != nil {
		return fail(err)
	}
	timeout := o.Timeout
	if timeout == 0 {
		timeout = 10 * time.Minute
	}
	if o.Progress != nil {
		o.Progress(fmt.Sprintf("starting the resident game (at most %s)", timeout))
	}
	a.keepDefaultLogs(e) // put back at the next read of the logs once the game has exited
	live, raw, err := gametest.Start(ctx, gametest.Options{GameRoot: e.GameRoot, GameVersion: e.GameVersion, DataDir: s.Data, RunDir: s.Game,
		Timeout: timeout, Offline: &gametest.Offline{Mods: off.mods, Harmony: off.harmony}, Hidden: hidden,
		Start: a.TestGameStart, StartHidden: a.TestGameStartHidden, TieToOwner: a.TestGameTie})
	if live == nil {
		why := "no result"
		if raw != nil {
			why = "status " + raw.Status
			if raw.Offline != nil && raw.Offline.Error != "" {
				why += ": " + raw.Offline.Error
			}
			s.Offline = raw.Offline
		}
		return fail(errors.Join(fmt.Errorf("test session: the game did not reach the main menu (%s)", why), err))
	}
	s.GamePID, s.LogPath, s.ColdSeconds, s.Offline = live.Pid(), live.LogPath(), raw.LoadSeconds, raw.Offline
	s.LoadBytes = fileSize(s.LogPath)
	return live, undo, nil
}

// ResidentStart starts the session of a Game Config in a supervisor of its own and waits until
// its game is at the main menu. A live session with the same list is kept; one with another
// list is stopped first.
func (a *App) ResidentStart(ctx context.Context, o ResidentOptions, exe string) (*ResidentSession, error) {
	prevEnv := a.EnvName
	if o.Env != "" {
		a.EnvName = o.Env
		defer func() { a.EnvName = prevEnv }()
	}
	st, err := a.testRunPlan(o.Plan)
	if err != nil {
		return nil, err
	}
	e := st.Ix.Env
	if !waylithGame(e) {
		return nil, fmt.Errorf("test session: a resident game needs RimWorld 1.7 (the test hook keeps it off Steam); Game Config %s has %s", e.Name, e.GameVersion)
	}
	dir := a.residentBase(e.ID)
	if s, err := readResident(dir); err != nil {
		return nil, err
	} else if s != nil && s.Alive {
		list, stamps := residentList(st)
		if s.State == "ready" && s.Plan == PlanRef(st.Plan) && residentStale(s, e.GameVersion, list, stamps) == "" {
			touchResident(dir)
			return s, nil
		}
		if o.Progress != nil {
			o.Progress("stopping the session of " + s.Plan + " first")
		}
		if _, err := a.ResidentStop(e.Name); err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	args := []string{"test", "session", "serve", "--env", e.Name}
	if o.Plan != "" {
		args = append(args, o.Plan)
	}
	if o.Idle > 0 {
		args = append(args, "--idle", o.Idle.String())
	}
	if o.Visible {
		args = append(args, "--visible")
	}
	if o.Owner > 0 {
		args = append(args, "--owner", fmt.Sprint(o.Owner))
	}
	os.Remove(filepath.Join(dir, "session.json"))
	pid, err := startSupervisor(exe, a.Home, args, filepath.Join(dir, "supervisor.log"))
	if err != nil {
		return nil, fmt.Errorf("test session: start its supervisor: %w", err)
	}
	timeout := o.Timeout
	if timeout == 0 {
		timeout = 10 * time.Minute
	}
	// The baseline run without Mods may come first (once per game build).
	end := time.Now().Add(2*timeout + time.Minute)
	last := ""
	for {
		s, err := readResident(dir)
		if err == nil && s != nil && s.Supervisor == pid {
			if s.State != "starting" {
				return s, nil
			}
			if o.Progress != nil && last == "" {
				last = "starting"
				o.Progress("waiting for the resident game to reach the main menu")
			}
		} else if !store.ProcessAlive(pid) {
			b, _ := os.ReadFile(filepath.Join(dir, "supervisor.log"))
			return nil, fmt.Errorf("test session: its supervisor exited before it started the game: %s", strings.TrimSpace(string(b)))
		}
		if time.Now().After(end) {
			return nil, fmt.Errorf("test session: the game was not at the main menu after %s; see %s", time.Since(end.Add(-2*timeout-time.Minute)).Round(time.Second), dir)
		}
		select {
		case <-ctx.Done():
			a.ResidentStop(e.Name)
			return nil, ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// ResidentStop ends a Game Config's session: it asks the supervisor, then kills it after 30 s
// (the game dies with it). It returns the ended record, or nil when there was no live session.
func (a *App) ResidentStop(envName string) (*ResidentSession, error) {
	return a.residentStop(envName, "")
}

// askResidentStop leaves the stop file for the session in dir. It appears whole: a supervisor
// that read it between its creation and its text would end the session without the reason.
func askResidentStop(dir, why string) error {
	return writeFileAtomic(filepath.Join(dir, "stop"), []byte(why))
}

// residentStop is ResidentStop; why, when given, is the session's end reason after "stopped: ".
func (a *App) residentStop(envName, why string) (*ResidentSession, error) {
	prevEnv := a.EnvName
	if envName != "" {
		a.EnvName = envName
		defer func() { a.EnvName = prevEnv }()
	}
	e, err := a.Env()
	if err != nil {
		return nil, err
	}
	dir := a.residentBase(e.ID)
	s, err := readResident(dir)
	if err != nil || s == nil || !s.Alive {
		return nil, err
	}
	if err := askResidentStop(dir, why); err != nil {
		return nil, err
	}
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		if s, err := readResident(dir); err == nil && s != nil && !s.Alive {
			return s, nil
		}
	}
	if err := killProcess(s.Supervisor); err != nil {
		return nil, fmt.Errorf("test session: the supervisor (process %d) did not stop: %w", s.Supervisor, err)
	}
	s, err = readResident(dir)
	if s != nil && why != "" {
		s.EndReason = "stopped: " + why
	}
	return s, err
}

// residentStopAll stops every live resident session before a game starts that is not one of
// theirs (a launch, a cold test run): only one game runs at a time (09 §1), and a session's
// game is RimArcho's own, kept for later runs, so it gives way instead of refusing the start
// (maintainer, 2026-12-11). It returns one line per session it stopped, for the result; with
// dryRun it stops nothing and returns the sessions it would stop.
func (a *App) residentStopAll(why string, dryRun bool) ([]string, error) {
	ss, err := a.ResidentSessions()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, s := range ss {
		if !s.Alive {
			continue
		}
		line := fmt.Sprintf("the resident test session of Game Config %s (%s, game process %d)", s.Env, s.Plan, s.GamePID)
		if dryRun {
			out = append(out, "would stop "+line)
			continue
		}
		if _, err := a.residentStop(s.Env, why); err != nil {
			return out, fmt.Errorf("stopping %s first: %w", line, err)
		}
		out = append(out, "stopped "+line+": "+why)
	}
	return out, nil
}

// coldRunStopsResidents: a cold run starts a game of its own, so a resident session's game
// gives way (20 §2); the lines say which, as progress and in the report.
func (a *App) coldRunStopsResidents(o TestRunOptions) ([]string, error) {
	stopped, err := a.residentStopAll("a cold test run started", false)
	for _, l := range stopped {
		if o.Progress != nil {
			o.Progress(l)
		}
	}
	return stopped, err
}

// residentGame: err refuses a start because of a live resident session's game, which a
// launch would stop first (residentStopAll), so its dry run goes past it.
func (a *App) residentGame(err error) bool {
	var running *GameRunningError
	if !errors.As(err, &running) || running.Game == nil || running.Game.Run == nil {
		return false
	}
	ss, _ := a.ResidentSessions()
	for _, s := range ss {
		if s.Alive && s.GamePID == running.Game.Run.PID {
			return true
		}
	}
	return false
}

// residentRecover puts the game back at the main menu when a run was cancelled by killing its
// archo (an MCP job's cancel, a closed terminal): the run's lock is left with a holder that is
// gone. The supervisor takes the lock and sends the game to the menu, so a session does not
// play on, at Ultrafast, until its next run.
func (a *App) residentRecover(ctx context.Context, s *ResidentSession, progress func(string)) {
	b, err := os.ReadFile(filepath.Join(s.dir, "lock"))
	if err != nil {
		return
	}
	var pid int
	if fmt.Sscanf(string(b), "%d", &pid); pid <= 0 || store.ProcessAlive(pid) {
		return
	}
	release, err := residentLock(ctx, s.dir, 0)
	if err != nil {
		return
	}
	defer release()
	if residentToMenu(ctx, s) && progress != nil {
		progress(fmt.Sprintf("the run of process %d was cancelled: the game is back at the main menu", pid))
	}
}

// residentToMenu sends the game to the main menu when it is in a game; true when it did.
// It runs after a cancel, so it does not stop at ctx's end (30 s at most).
func residentToMenu(ctx context.Context, s *ResidentSession) bool {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	st, err := residentStateNow(ctx, s)
	if err != nil || !st.Game {
		return false
	}
	_, err = residentAsk(ctx, s, "menu", "")
	return err == nil
}

// testRunPlan is the loadout of the plan a run or session tests, without the checks of a start.
func (a *App) testRunPlan(plan string) (*LoadoutState, error) {
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	if plan != "" {
		p, err := a.FindPlan(plan)
		if err != nil {
			return nil, err
		}
		if st, err = a.PlanState(st, p); err != nil {
			return nil, err
		}
	}
	if st.Plan == nil {
		return nil, fmt.Errorf("test run: no current plan (archo plan list)")
	}
	return st, nil
}

// residentFor returns the live, ready session a run of st may use, or why not.
func (a *App) residentFor(st *LoadoutState) (*ResidentSession, error) {
	e := st.Ix.Env
	s, err := readResident(a.residentBase(e.ID))
	if err != nil {
		return nil, err
	}
	if s == nil || !s.Alive {
		return nil, fmt.Errorf("test run: Game Config %s has no resident session; start one with `archo test session start %s`", e.Name, PlanRef(st.Plan))
	}
	if s.State != "ready" {
		return nil, fmt.Errorf("test run: the resident session of %s is still starting; try again when `archo test session list` says ready", e.Name)
	}
	list, stamps := residentList(st)
	if why := residentStale(s, e.GameVersion, list, stamps); why != "" {
		return nil, fmt.Errorf("test run: the resident session cannot test %s: %s. Restart it with `archo test session start %s`", PlanRef(st.Plan), why, PlanRef(st.Plan))
	}
	return s, nil
}

// residentAlive: the session's game and supervisor still run.
func residentAlive(s *ResidentSession) func() bool {
	return func() bool { return store.ProcessAlive(s.Supervisor) && store.ProcessAlive(s.GamePID) }
}

// residentState is the hook's state answer.
type residentState struct {
	ProgramState string `json:"program_state"`
	LongEvent    bool   `json:"long_event"`
	Game         bool   `json:"game"`
	Ticks        int    `json:"ticks"`
	Map          *struct {
		Size string `json:"size"`
	} `json:"map"`
}

func residentAsk(ctx context.Context, s *ResidentSession, cmd, arg string) (*gametest.Reply, error) {
	r, err := gametest.Ask(ctx, s.Game, gametest.Request{Cmd: cmd, Arg: arg}, 30*time.Second, residentAlive(s))
	if err != nil {
		return nil, err
	}
	if msg := r.ResultError(); msg != "" {
		return r, fmt.Errorf("test session: %s: %s", cmd, msg)
	}
	return r, nil
}

func residentStateNow(ctx context.Context, s *ResidentSession) (*residentState, error) {
	r, err := residentAsk(ctx, s, "state", "")
	if err != nil {
		return nil, err
	}
	var st residentState
	return &st, json.Unmarshal(r.Result, &st)
}

// residentWait asks for the state until ok says the game got there, or until the deadline.
func residentWait(ctx context.Context, s *ResidentSession, deadline time.Time, ok func(*residentState) bool) (*residentState, error) {
	for {
		st, err := residentStateNow(ctx, s)
		if err != nil {
			return nil, err
		}
		if ok(st) {
			return st, nil
		}
		touchResident(s.dir) // a run longer than the idle time is use, not idleness
		if time.Now().After(deadline) {
			return st, context.DeadlineExceeded
		}
		select {
		case <-ctx.Done():
			return st, ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func atMenu(st *residentState) bool { return !st.Game && !st.LongEvent && st.ProgramState == "Entry" }
func onMap(st *residentState) bool {
	return st.Game && !st.LongEvent && st.ProgramState == "Playing" && st.Map != nil
}
func fileSize(path string) int64 {
	st, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return st.Size()
}

// testRunResident runs a test on the plan's resident session (20 §2): to the menu, a new quick
// test map or a save, plays the ticks, takes the screenshot and the self-checks, and reports
// as a cold run does. The game stays alive, paused, for the next run.
func (a *App) testRunResident(ctx context.Context, o TestRunOptions) (*TestRunReport, error) {
	if o.Probe != "" {
		return nil, fmt.Errorf("test run: a probe changes the Mod list, so it cannot run on a resident session; run it cold")
	}
	if o.Online || o.Visible {
		return nil, fmt.Errorf("test run: a resident run uses its session's game; --online and --visible belong to `test session start`")
	}
	st, err := a.testRunPlan(o.Plan)
	if err != nil {
		return nil, err
	}
	s, err := a.residentFor(st)
	if err != nil {
		return nil, err
	}
	release, err := residentLock(ctx, s.dir, 10*time.Second)
	if err != nil {
		return nil, err
	}
	defer release()
	touchResident(s.dir)
	defer touchResident(s.dir)
	e := st.Ix.Env
	st.testOffline = s.Mods
	c := &testRunSetup{st: st, o: o, data: s.Data, offline: true, hidden: s.Window == "hidden",
		off: &offlineSetup{mods: s.Mods}, missing: s.Missing}
	if o.Save != "" {
		if c.save, err = a.testRunSave(st, o.Save); err != nil {
			return nil, err
		}
		if c.o.Ticks == 0 {
			c.o.Ticks = testRunSaveTicks
		}
	}
	base := filepath.Join(a.Home, "tests", e.ID)
	c.runs = filepath.Join(base, "runs")
	c.seen = testRunFolders(st)
	if err := os.MkdirAll(c.runs, 0o755); err != nil {
		return nil, err
	}
	if c.runDir, err = newTestRunDir(c.runs, a.Now().UTC()); err != nil {
		return nil, err
	}
	c.mode = testRunMode(c.o.Map, c.save)
	c.timeout = c.o.Timeout
	if c.timeout == 0 {
		c.timeout = 10 * time.Minute
	}
	if c.mode == "map" {
		c.baseline, c.baselineErr = a.selfCheckBaseline(ctx, st, base, c.off, c.hidden) // cached by the session's start
	}
	if o.Progress != nil {
		o.Progress(fmt.Sprintf("test run on the resident session (game %d): %s", s.GamePID, c.mode))
	}
	raw := a.residentPlay(ctx, s, c)
	r, errs := a.reportTestRun(ctx, c, raw)
	if r != nil {
		r.Resident = &TestRunResident{GamePID: s.GamePID, Started: s.Started, ColdSeconds: s.ColdSeconds}
		if b, err := json.MarshalIndent(r, "", "  "); err == nil {
			os.WriteFile(filepath.Join(c.runDir, "report.json"), append(b, '\n'), 0o644)
		}
	}
	return r, errors.Join(errs...)
}

// TestRunResident: the run used a resident session's game, already running.
type TestRunResident struct {
	GamePID     int     `json:"game_pid"`
	Started     string  `json:"session_started"`
	ColdSeconds float64 `json:"session_cold_seconds"`
}

// residentPlay drives the session's game through one run and returns what a cold run's
// gametest.Result would hold, its log being the session log's part written meanwhile.
func (a *App) residentPlay(ctx context.Context, s *ResidentSession, c *testRunSetup) *gametest.Result {
	start := time.Now()
	deadline := start.Add(c.timeout)
	offset := fileSize(s.LogPath)
	raw := &gametest.Result{Status: "timeout", Phase: "menu", LogPath: filepath.Join(c.runDir, "Player.log"), Waylith: true,
		Exe: "resident session", Offline: &gametest.OfflineEvidence{}}
	if s.Offline != nil {
		*raw.Offline = *s.Offline
	}
	if s.Window == "hidden" {
		raw.Desktop = "resident"
	}
	fail := func(err error) *gametest.Result {
		if ctx.Err() != nil {
			// Cancelled: back to the menu at once, so the game does not play on until the next run.
			residentToMenu(ctx, s)
		}
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			raw.Status = "timeout"
		case !residentAlive(s)():
			raw.Status = "exited"
		default:
			raw.Status = "timeout"
			raw.LastLine = err.Error()
		}
		return a.residentFinish(ctx, s, c, raw, start, offset)
	}
	st, err := residentStateNow(ctx, s)
	if err != nil {
		return fail(err)
	}
	if st.Game || c.mode == "menu" {
		if st.Game {
			if _, err := residentAsk(ctx, s, "menu", ""); err != nil {
				return fail(err)
			}
		}
		if _, err := residentWait(ctx, s, deadline, atMenu); err != nil {
			return fail(err)
		}
	}
	arrived := time.Now()
	switch c.mode {
	case "map":
		if _, err := residentAsk(ctx, s, "quickmap", ""); err != nil {
			return fail(err)
		}
		raw.Phase = "new"
	case "save":
		name := "ArchoResident"
		if err := copyRunFile(c.save.Path, filepath.Join(s.Data, "Saves", name+".rws")); err != nil {
			return fail(err)
		}
		if _, err := residentAsk(ctx, s, "load", name); err != nil {
			return fail(err)
		}
		raw.Phase = "save"
	}
	if c.mode != "menu" {
		mapStart := time.Now()
		if st, err = residentWait(ctx, s, deadline, onMap); err != nil {
			return fail(err)
		}
		arrived = time.Now()
		raw.MapSeconds = arrived.Sub(mapStart).Seconds()
		if c.o.Ticks > 0 {
			from := st.Ticks
			if _, err := residentAsk(ctx, s, "speed", "4"); err != nil { // Ultrafast
				return fail(err)
			}
			if _, err := residentWait(ctx, s, deadline, func(st *residentState) bool { return st.Ticks-from >= c.o.Ticks }); err != nil {
				return fail(err)
			}
			raw.TicksReached = c.o.Ticks
			arrived = time.Now()
		}
		// Paused between runs: an idle session does not play on.
		residentAsk(ctx, s, "speed", "0")
	}
	raw.Status = c.mode
	raw.LoadSeconds = arrived.Sub(start).Seconds()
	return a.residentFinish(ctx, s, c, raw, start, offset)
}

// residentFinish takes the screenshot (and a map's self-checks) and cuts the run's log.
func (a *App) residentFinish(ctx context.Context, s *ResidentSession, c *testRunSetup, raw *gametest.Result, start time.Time, offset int64) *gametest.Result {
	if residentAlive(s)() {
		shot := filepath.Join(c.runDir, "screenshot-"+raw.Status+".png")
		if gametest.DisplaysOff(a.TestDisplaysOff) {
			// The game writes none with the displays off: no wait for it (20 §2).
			shot, raw.ShotSkipped = "", gametest.DisplaysOffNote
		}
		if r, err := gametest.Ask(ctx, s.Game, gametest.Request{Shot: shot, Check: c.mode == "map" && raw.Status == "map"}, 60*time.Second, residentAlive(s)); err == nil {
			raw.Offline.SteamInitialized = r.SteamInitialized
			// The session's refusals so far: a Mod asks at start-up, before any run.
			raw.Offline.SteamRefused = gametest.ReadSteamRefused(s.Game)
			if r.Check != nil {
				raw.SelfCheck = r.Check
			}
			if shot != "" && r.ShotError == "" && fileSize(shot) > 0 {
				raw.Screenshots = append(raw.Screenshots, shot)
			}
		}
	}
	// The run's log: the session's start up to the main menu (Mod loading, as a cold run logs
	// it), then what the game logged since this run began.
	if out, err := os.Create(raw.LogPath); err == nil {
		if in, err := os.Open(s.LogPath); err == nil {
			io.CopyN(out, in, s.LoadBytes)
			in.Seek(max(offset, s.LoadBytes), io.SeekStart)
			io.Copy(out, in)
			in.Close()
		}
		out.Close()
	}
	raw.TotalSeconds = time.Since(start).Seconds()
	return raw
}

func copyRunFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o644)
}
