// Package app holds the operations behind every command: environments, scanning and
// reconciliation, reference resolution and identity maintenance. Surfaces reach it only
// through internal/cmds.
package app

import (
	"bufio"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ToumanLin/RimArcho/internal/corpus"
	"github.com/ToumanLin/RimArcho/internal/deps"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/gametest"
	"github.com/ToumanLin/RimArcho/internal/ids"
	"github.com/ToumanLin/RimArcho/internal/imgtext"
	"github.com/ToumanLin/RimArcho/internal/looks"
	"github.com/ToumanLin/RimArcho/internal/machine"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/perftrace"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/textures"
	"github.com/ToumanLin/RimArcho/internal/updatechannel"
)

// Config is config.toml (17 §3). Only keys used by M1 are read.
type Config struct {
	TombstoneDays int // 04 §2.5, default 90
}

// DefaultConfig is written on first start.
const DefaultConfig = `# RimArcho configuration
# Days a vanished mod is kept as a tombstone before "archo gc" may remove it (04 §2.5).
tombstone_days = 90
`

// App is one opened RimArcho data directory.
type App struct {
	// SteamPrompt embeds player approval in the GUI. Only approval waits for a choice.
	SteamPrompt   func(context.Context, SteamPrompt) string
	steamWarm     warmSteam
	borrowedSteam *warmSteam
	// modVers caches About.xml's modVersion by snapshot id (modversion.go): a snapshot never
	// changes, so the library reads each one once per process.
	modVers sync.Map
	// MemoryProbe replaces cached hardware observations in synthetic tests.
	MemoryProbe       func() machine.Memory
	checkContext      context.Context // automatic worker cancellation; never shared with pages
	dataKey           string          // community data generation read by this connection's compact indexes
	workspaceSnapshot bool
	storedWorkspace   bool
	tryWorkspaceSync  bool
	// LaunchWait reports a launch waiting for the cross-process handoff lock.
	LaunchWait func(string)
	// launchMu guards launchDepth and launchUnlock. A session has one caller at a time, but
	// a UI may still reach it from two goroutines (a stand-in check beside a page read).
	launchMu        sync.Mutex
	launchDepth     int
	launchUnlock    func()
	launchWaitLimit time.Duration // tests may shorten the production ten-second limit

	Home                string
	Store               *store.Store
	StartupLinkRecovery []*GameLink // read-only startup snapshot; Problems probes afresh
	Config              Config
	Now                 func() time.Time
	Rand                io.Reader
	Loc                 *time.Location // time zone for printed times
	// EnvName overrides the current environment for one invocation (--env).
	EnvName string
	// OpenPlan is the list this session shows and edits in place of the environment's
	// current one (07 §1.3): the GUI opens a list from the sidebar without choosing it to
	// play. 0, or a plan of another environment, is the current one. PlanName (--open-plan)
	// names it for one invocation; OpenPlan wins.
	OpenPlan int64
	PlanName string
	// perfLists are the derived lists test runs of a performance report take (perfListRef).
	perfLists map[string]perfDerived
	// Detect configures environment detection (tests point it at fixtures).
	Detect env.DetectOptions
	// Launcher starts the game; nil means startReapedTo.
	Launcher Launcher
	// launchCopies are automatic save copies still running (12 §4.4); Close waits.
	launchCopies sync.WaitGroup
	// SteamRunning reports whether the Steam client runs; nil means the process table
	// (tests replace it). A Steam launch without it starts the game directly (09 §2).
	SteamRunning func() bool
	// AnalyzeRunner brings the Def/Patch analysis up to date; nil means the `archo analyze`
	// child process (05 §3). Tests run it in-process (InProcessAnalyze). from says what to
	// analyse, as the child's arguments do: its EnvName, open list and GameVersion. It is
	// the caller's (AnalyzeFrom when the runner goes on another goroutine): the runner
	// reads it and does not keep it.
	AnalyzeRunner func(from *App, progress func(string)) error
	// ScanProgress hears the scans this App runs without a Progress of their own, such as
	// the rescan after Archo Monitor is installed (`scan --progress`).
	ScanProgress func(ScanProgress)
	// AnalyzeExe is the archo executable the default runner starts; "" is this one.
	AnalyzeExe string
	// AnalyzeBackground marks an automatic check (16 §8.9): the default runner starts the
	// child with `--background` (SetAnalyzeBackground). An AnalyzeRunner reads it on from.
	AnalyzeBackground bool
	// Background is the threads of background work (SetBackground: a rescan or check the
	// player did not start); 0 is work the player started.
	Background int
	// AnalyzeWorkers: the analysis's parsing workers; 0 is the analyzer's default.
	AnalyzeWorkers int
	// AnalyzeReaders: files the analysis opens at once (0: AnalyzeReaders by disk)
	AnalyzeReaders int
	// OpenedIn is how long OpenWith took (the slow-check report's open phase, 16 §2.14).
	OpenedIn time.Duration
	// SavesIndexRunner reads saves into the full-read cache (12 §1.7), the given saves
	// first; nil means the `archo saves index` child process. Tests run it in-process.
	SavesIndexRunner func(first []string, progress func(string)) error
	// Pace tells this program's running check whether the player looks at it, and when the
	// game starts (CheckPace); nil in a one-shot command.
	Pace *CheckPace
	// steps tells this program's list edits from another process's (stepauthor.go).
	steps *stepAuthors
	pace  *checkPace // this process's own, in a check's process (FollowPace)
	// Refs builds the log's reference index after this program's checks; nil in a one-shot
	// command, which builds it only when its log query needs it.
	Refs *RefBuilds
	// RefIndexWait bounds how long a log waits for the reference index another process builds
	// (ErrRefIndexBuilding); 0: as AnalyzeWait. NoRefIndexWait: a reader that shows what there
	// is, builds nothing and reads again later.
	RefIndexWait time.Duration
	// RefIndexRunner replaces the background child of Refs (tests). from is as AnalyzeRunner's.
	RefIndexRunner func(ctx context.Context, from *App) error
	// FreeSpace tells the free space of a folder's drive for a pack build (tests); nil
	// means DiskFree.
	FreeSpace func(dir string) int64
	// Decompile replaces ilspycmd (tests); nil means ILSpyDecompiler.
	Decompile Decompiler
	// Dotnet replaces the dotnet SDK lookup of a Mod's build information (tests); nil means
	// csproj.Dotnet.
	Dotnet func() string
	// GameVersion ("X.Y") overrides the environment's game version for analysis commands.
	GameVersion string
	// AnalyzeWait bounds how long a command waits for an out-of-date analysis (14 §1:
	// MCP returns the finished part after 10 s and the analysis continues in the
	// background). 0 waits until it is done (CLI).
	AnalyzeWait time.Duration
	// LazyLog keeps the newest Player.log out of Problems until the player opens the
	// Problems view (the TUI; 06 §4: parse lazily to keep idle memory down).
	// An explicitly selected log is always included.
	LazyLog bool
	// LogCacheOnly makes Problems use a stored log report only, never parse the log
	// (status and mod: commands that are not about the log).
	LogCacheOnly bool
	// HTTP and SteamAPI reach the Steam Workshop for descriptions (16 §4.3); nil and ""
	// mean a 15-second client and the public endpoint. Tests replace both.
	// GameProbe finds the running game of a game folder; nil means the process table
	// (tests replace it).
	GameProbe func(gameRoot string) *GameRun
	// LagRunner replaces one lag analysis of a performance report (tests); nil runs the game.
	LagRunner func(context.Context, LagOptions) (*LagResult, error)
	perfMu    sync.Mutex
	perfCache map[string]perfCached // the report list's summaries, by id (perfreports.go)
	// TestGameStart replaces cmd.Start for isolated test runs (20 §2).
	TestGameStart func(*exec.Cmd) error
	// TestGameStartHidden replaces the hidden-desktop start of 1.7 test runs (20 §2).
	TestGameStartHidden func(*exec.Cmd) (gametest.Process, string, error)
	// TestGameTie replaces the tie that kills a test game with RimArcho (20 §2).
	TestGameTie func(pid int) error
	// TestDisplaysOff replaces the check whether the displays are off, when a test run
	// skips the screenshot (20 §2).
	TestDisplaysOff func() bool
	// TrashFunc moves a folder to the recycle bin; nil means source.Trash (tests replace it).
	TrashFunc func(path string) error
	// RenameFunc renames a pack folder or file into place; nil means os.Rename (tests replace
	// it to stand for a file another program holds).
	RenameFunc func(from, to string) error
	// Ops is the operation log (13 §1.3); nil records nothing (a bare App in tests).
	Ops *oplog.Log
	// SameVolume says whether a folder can be renamed from one path to another (MoveDirectory);
	// nil uses source.SameVolume (tests replace it to copy on one volume).
	SameVolume func(from, to string) bool
	// trashAllow replaces the recycle bin's allow-list check (02 §3) in tests of a bare App
	// with no store; nil means trashAllowed.
	trashAllow func(path string) error
	// SteamWorker runs `archo steam-worker <args>` in the Steam runtime folder and returns
	// its output; nil starts this executable (tests fake Steam with it, 16 §2.9).
	SteamWorker func(dir string, args []string) (string, error)
	// SwitchSetup adjusts each Steam switch runner (tests: Steam's exit, the connector, stops).
	SwitchSetup func(*SwitchRunner)
	// SteamLibCheck decides whether the game's Steam API library may be copied and loaded;
	// nil is steamworks.CheckLib (on Windows: Valve's signature). Fixtures' stand-in DLLs pass it.
	SteamLibCheck func(path string) error
	// SteamWorkerStream replaces the live, cancellable download worker in tests.
	SteamWorkerStream func(ctx context.Context, dir string, args []string, line func(string)) error
	// LockBase replaces %LOCALAPPDATA% when finding the default lock library and monitor
	// folder (tests).
	LockBase string
	// MonitorBundle is the bundled Archo Monitor folder (19 §6): "" searches the usual
	// places, MonitorNone turns it off (tests).
	MonitorBundle string
	// VolumeRoot is the root folder of a path's volume and HardLink makes a hard link (the
	// looks directory and its files, 21 §4); nil means the path's volume name and os.Link
	// (tests act out a game on another volume, and a volume without hard links).
	VolumeRoot func(path string) string
	HardLink   func(oldname, newname string) error
	// FixedVolume says whether a path is on a fixed drive (a Mod download folder's default
	// on the game's drive, 11 §1); nil means source.FixedVolume.
	FixedVolume func(path string) bool
	// LooksCache keeps a plan's looks index between calls (21 §2.5): given LooksKey and the
	// build, it returns the index kept under that key or builds and keeps it. nil: every
	// call builds. The window sets it, so an apply reuses the index the page already has.
	LooksCache func(key string, build func() (*looks.Index, error)) (*looks.Index, error)
	// LooksScans keeps each Mod's part of the last looks index build, so that the next build
	// (a save after an edit, with a generated Mod in the list) reads only the Mods that
	// changed. nil: every build reads every Mod. Sessions share it (ReadOptions).
	LooksScans *looks.ScanCache
	// VolumeFS names the file system of a folder's volume; nil means source.VolumeFS
	// (tests act out exFAT with it).
	VolumeFS func(dir string) string
	// SteamCMDStart and SteamCMDRun replace starting SteamCMD (tests fake it, 11 §3);
	// SteamCMDZip replaces Valve's download URL, SteamCMDPoll how often its log is read,
	// SteamCMDNoPath leaves PATH out when looking for it.
	SteamCMDStart func(exe string, args []string, console bool) (SteamCMDProc, error)
	// SteamCMDSignIn is told when a signed-in SteamCMD run that may ask for the password
	// starts (true) and ends (false), so the surface can show the password hints (11 §3).
	SteamCMDSignIn func(open bool)
	// SteamCMDPrompter answers SteamCMD's password and Steam Guard prompts by typing into its
	// console (11 §3); nil leaves them to the player. SteamCMDShareConsole: a signed-in
	// Workshop download runs in this process's console instead of a window of its own (the
	// CLI, whose prompter asked before SteamCMD started).
	SteamCMDPrompter     SteamCMDPrompter
	SteamCMDShareConsole bool
	// SteamCMDCallerConsole replaces asking whether this process's input and output are a
	// console the player types into (tests act out the CLI); a signed-in download without one
	// runs hidden and is never left at a password prompt (11 §3).
	SteamCMDCallerConsole func() bool
	// steamConsole replaces reading and typing into SteamCMD's console; internal tests fake it.
	steamConsole *steamConsoleIO
	SteamCMDRun  func(exe string, args []string) (string, error)
	SteamCMDZip  string
	SteamCMDPoll time.Duration
	// SteamCMDStall replaces how long a hidden signed-in run may stay silent before it signed in
	// (steamHiddenStall); tests shorten it.
	SteamCMDStall time.Duration
	// SteamCMDWait replaces the Workshop retry backoff in tests; nil uses time.Sleep.
	SteamCMDWait func(time.Duration)
	// sendSteamCMDRecord replaces sending a SteamCMD download record (steamcmdrecord.go); tests
	// set it to see what would go, at once.
	sendSteamCMDRecord func(context.Context, feedback.SteamCMDRecord) error
	SteamCMDNoPath     bool
	// SteamSignedIn replaces asking which account the running Steam client is signed in
	// with (env.SteamSignedIn); tests fake it.
	SteamSignedIn func() (account string, ok bool)
	// SteamSignedInID replaces env.SteamSignedInID (the Archo Agent's redaction list); tests fake it.
	SteamSignedInID func() uint64
	HTTP            *http.Client
	// FindTool delegates dependency lookup; subscriptions never install tools.
	FindTool func(name string) (path string, ok bool)
	pageRepo func(string) string // resolved-repository override in local tests
	SteamAPI string
	// WorkshopSearch is the Workshop's search page the translation-pack fallback reads
	// (05 §5.8); "" means the public one. Tests point it at a fake server.
	WorkshopSearch string
	// GitHubAPI and GitLabAPI reach the repositories' change notes (16 §2.9); "" means
	// the public APIs. Tests point them at fake servers.
	GitHubAPI, GitLabAPI string
	// SteamClientRoots lists the Steam client folders whose logs/workshop_log.txt names a
	// refused download (11 §2.3); nil means env.SteamClientRoots (tests replace it).
	SteamClientRoots func() []string
	// The image text reader (imagetext.go): its helper process, the files it downloads and
	// its time limit per picture (tests).
	ImageTextRunner func(ctx context.Context, args []string, line func(string)) error
	ImageTextFiles  []imgtext.File
	ImageTextLimit  time.Duration

	// Texture optimisation (textures.go): TextureEncoder replaces todds, ToddsZip its download URL,
	// ToddsNoPath leaves PATH out when looking for it (tests).
	TextureEncoder textures.Encoder
	ToddsZip       string
	ToddsNoPath    bool
	// ToddsSystem replaces textures.ToddsRunsHere: whether the pinned todds release runs on
	// this system (tests; testkit says yes).
	ToddsSystem func() bool
	depFinder   *deps.Finder
	depFake     bool
	// SteamCollectionAPI reads Workshop collections (07 §7.5); "" is the public endpoint.
	SteamCollectionAPI string
	// Uninstall (uninstall.go): UninstallExe is the program to remove ("" this one; a
	// development build is never removed), UninstallKeepBase replaces Documents as the
	// default home of kept saves and packs, ArchoProbe lists the other RimArcho processes and
	// AfterExitFunc replaces starting the clean-up script (tests).
	UninstallExe      string
	UninstallKeepBase string
	UninstallLog      string // where the script lists what it could not delete ("" %TEMP%)
	ArchoProbe        func() []int
	AfterExitFunc     func(AfterExit) error
	UninstallReadDir  func(string) ([]os.DirEntry, error) // nil uses os.ReadDir for the pack and save inventories
	// Uninstalled is set once an uninstall has run: every command is refused after it.
	Uninstalled bool
	// Self-update (selfupdate.go, 17 §5.1), all for tests: SelfUpdateAPI replaces GitHub's
	// API root, SelfVersion the running version, SelfProgram the program folder,
	// SelfVersionOf asking the new program its version, SelfOthers listing the other
	// RimArcho processes in a folder, SelfWaitPoll how often that is asked while waiting.
	SelfUpdateAPI string
	feedTest      *feedFixture
	// ConnectorDownload hears of RSC's own download (connectordownload.go) when one starts:
	// stop ends it, step gets its bytes so far and in all, end its result. nil: nobody watches.
	ConnectorDownload func(stop func()) (step func(done, total int64), end func(error))
	SelfLanzou        updatechannel.LanzouClient // Synthetic tests; nil uses Lanzou's bounded client.
	SelfVersion       string
	SelfProgram       string
	// AppImage replaces the .AppImage file this program runs from (appimage.go; tests).
	AppImage      string
	SelfVersionOf func(ctx context.Context, exe string) (string, error)
	SelfOthers    func(dir string) []*GameRun
	SelfWaitPoll  time.Duration
	// ShellFolders replaces the Windows known-folder lookup (selfupdate.KnownShellFolders)
	// that decides whether an update installs in place (selfmove.go).
	ShellFolders func() []selfupdate.ShellFolder
	// The signed known-bad list (knownbadfetch.go, 05 §5.7), for tests: KnownBadKey replaces
	// the embedded public key, KnownBadBase the GitHub download folder.
	KnownBadKey  []byte
	KnownBadBase string

	analyzing *pendingAnalysis

	dataIdx *dataIndex // community data indexes (08 §2.3), loaded on first use

	ixCache *Index
	decl    *declReads // shared with read sessions (shared.go)
	ownDecl bool       // this App opened the directory and closes decl
	// linkInst: InspectGameLinks, keyed like ixCache; atomic, as a page read and a scan on
	// the same App can both look (CI race job, 2026-12-11)
	linkInst atomic.Pointer[linkInstances]
	ixKey    string
	// pngSnaps: the snapshots with PNG textures (Texture optimisation), until the snapshots change
	pngSnaps           map[int64]bool
	pngSnapsKey        string
	stCache            *LoadoutState
	stKey              string
	saveHeads          saveHeadCache           // save heads by path, size and mtime (saves.go)
	saveOwners         saveOwnerMemo           // Def and class lookups of save attribution (saveowners.go)
	saveLoads          map[string]*storedLoads // the logs' loads of saves, by log path (saveload.go)
	modsCopies         map[string]*modsCopiesCache
	linkRepairPreviews map[string]*LinkRepairPlan
	linkRepairSerial   uint64
	prCache            *ProblemSet
	prKey              string
	planPS             map[int64]*planProblems // PlanProblems, by plan
	secMu              sync.Mutex              // secMemo (security.go)
	secMemo            *secMemo
	badList            *badList // the known-bad list (knownbad.go), read once per stamp
	// knownBadStoreMu: one compare-and-store of the signed list at a time, downloaded or
	// taken from a Monitor (knownbadfetch.go, knownbadmonitor.go).
	knownBadStoreMu sync.Mutex

	relMu   sync.Mutex
	relMemo *relationsMemo // relations.go

	logCache          *logCacheEntry
	subscriptionCache map[string]subscriptionCacheEntry
	// histSteps are the undo and redo steps History worked out last, by plan (historyKey)
	histSteps map[int64]historySteps
	// downloadPending: download folders a running first download chose and has not stored
	// yet, by setting (downloaddirs.go).
	downloadMu      sync.Mutex
	downloadPending map[string]string
	// fullLogReads: analyse every log from its first byte, reusing nothing (the differential
	// test of growing logs compares the two ways).
	fullLogReads bool

	// Corpus data (corpus.go), chosen for the environment last asked about. This App's own:
	// never process-wide, so Apps of different game versions in one process do not mix.
	corpusMu     sync.Mutex
	corpusKey    string
	corpusChoice corpus.Choice
	corpusData   *corpus.Active
	corpusSet    bool
}

// Open opens (creating if needed) the data directory home.
func Open(home string) (*App, error) { return OpenWith(home, OpenOptions{}) }

// OpenOptions are the optional parts of opening the data directory.
type OpenOptions struct {
	// Upgrade receives the progress of a database upgrade while Open runs one (04 §4);
	// the surfaces show it (cli.upgradeReport).
	Upgrade func(store.UpgradeProgress)
}

// OpenWith is Open with options.
func OpenWith(home string, o OpenOptions) (a *App, err error) {
	defer perftrace.Span("app-open")()
	opened := time.Now()
	defer func() {
		if a != nil {
			a.OpenedIn = time.Since(opened)
		}
	}()
	if err := os.MkdirAll(home, 0o755); err != nil {
		return nil, err
	}
	cfgPath := filepath.Join(home, "config.toml")
	if _, err := os.Stat(cfgPath); errors.Is(err, os.ErrNotExist) {
		os.WriteFile(cfgPath, []byte(DefaultConfig), 0o644)
	}
	cfg, err := LoadConfig(cfgPath)
	if err != nil {
		return nil, err
	}
	dbDone := perftrace.Span("db-open-migrate")
	st, err := store.OpenUpgrading(filepath.Join(home, "archo.db"), o.Upgrade)
	dbDone()
	if err != nil {
		return nil, err
	}
	a = &App{Home: home, Store: st, Config: cfg, Now: time.Now, Rand: rand.Reader, Loc: time.Local, steps: newStepAuthors(st)}
	a.Ops = oplog.New(st, oplog.OriginFromEnv(oplog.CLI))
	a.Ops.Now = func() time.Time { return a.Now() }
	a.ApplyNetwork()
	a.decl, a.ownDecl = &declReads{path: st.Path}, true
	if st.Meta("source-library:legacy-cleared") == "" {
		if err := os.RemoveAll(filepath.Join(home, "cache", "source")); err != nil {
			st.Close()
			return nil, fmt.Errorf("remove legacy source cache: %w", err)
		}
		if err := st.SetMeta("source-library:legacy-cleared", "true"); err != nil {
			st.Close()
			return nil, err
		}
	}
	// The interfaces check the managed directories at each start (ManagedDirectories is
	// read after Open, once overrides such as LockBase are installed); it never blocks.
	// Packs from older installations got their usage record and folder setting from store
	// schema 42; new packs record it when they are made.
	recoveryDone := perftrace.Span("startup-recovery")
	defer recoveryDone()
	rows, err := st.ManagedLinks()
	if err == nil {
		a.StartupLinkRecovery, err = a.linkRecoveries(rows)
	}
	if err != nil {
		st.Close()
		return nil, err
	}
	return a, nil
}

// Close releases the database.
func (a *App) Close() error {
	a.CloseWorkshopSession()
	a.launchCopies.Wait()
	if a.ownDecl {
		a.decl.close()
	}
	return a.Store.Close()
}

// LoadConfig reads the small TOML subset RimArcho uses: `key = value` lines and comments.
func LoadConfig(path string) (Config, error) {
	c := Config{TombstoneDays: 90}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for line := 1; sc.Scan(); line++ {
		t := sc.Text()
		if line == 1 {
			t = strings.TrimPrefix(t, string(rune(0xFEFF))) // a BOM from Notepad or PowerShell 5 (17 §3)
		}
		t = strings.TrimSpace(t)
		if i := strings.Index(t, "#"); i >= 0 {
			t = strings.TrimSpace(t[:i])
		}
		if t == "" || strings.HasPrefix(t, "[") {
			continue
		}
		k, v, ok := strings.Cut(t, "=")
		if !ok {
			return c, fmt.Errorf("%s:%d: expected key = value", path, line)
		}
		k, v = strings.TrimSpace(k), strings.Trim(strings.TrimSpace(v), `"`)
		switch k {
		case "tombstone_days":
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				return c, fmt.Errorf("%s:%d: tombstone_days must be a non-negative integer", path, line)
			}
			c.TombstoneDays = n
		}
	}
	return c, sc.Err()
}

// NewID mints an Instance/Lineage/environment/Source ID.
func (a *App) NewID() string { return ids.New(a.Rand) }

// ErrNoEnv is returned when no environment has been configured.
var ErrNoEnv = errors.New("no Game Config configured (archo env detect, then archo env add <name> --detected; or give the game folder yourself: archo env add <name> --game <dir>)")

// Env returns the environment for this invocation: --env, else the current one.
func (a *App) Env() (*env.Environment, error) {
	if a.EnvName != "" {
		e, err := a.envNamed(a.EnvName)
		if err != nil {
			return nil, err
		}
		a.CorpusFor(e)
		return e, nil
	}
	e, err := a.Store.CurrentEnv()
	if err != nil {
		return nil, err
	}
	if e == nil {
		return nil, ErrNoEnv
	}
	a.CorpusFor(e)
	return e, nil
}

// FormatTime prints a timestamp in the app's time zone.
func (a *App) FormatTime(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.In(a.Loc).Format("2006-01-02 15:04")
}

// FormatDate prints a date in the app's time zone.
func (a *App) FormatDate(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.In(a.Loc).Format("2006-01-02")
}

// ApplyNetwork hands the network settings to the process's requests (17 §2.2). Unchanged
// settings keep the routes remembered; another program's change (`archo config set` while
// the window runs) is taken by the next check that calls this.
func (a *App) ApplyNetwork() {
	s := netcfg.Settings{
		Proxy: a.Store.Meta("cfg:network.proxy"), Mirror: a.Store.Meta("cfg:network.github_mirror"),
		Fallback:      a.Store.Meta("cfg:network.fallback"),
		LanguageGroup: feedback.NetworkLanguageGroup(),
	}
	if !netcfg.Configured(s) {
		netcfg.Configure(s)
	}
}
