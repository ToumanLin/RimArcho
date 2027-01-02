//go:build windows || cgo

package gui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/bbcode"
	"github.com/ToumanLin/RimArcho/internal/buildinfo"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/looks"
	"github.com/ToumanLin/RimArcho/internal/modchanges"
	"github.com/ToumanLin/RimArcho/internal/perftrace"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// API is the service the page calls (16 §1, §3): every method returns view models from
// internal/view, or runs a view verb. No business rule lives here.
//
// The app is not safe for concurrent use and Wails calls methods concurrently, so each
// method locks its App. Slow texture/log reads use separate sessions; descriptions use
// a snapshot of the index. Only snapshotting settings/results needs the shared mu.
type API struct {
	// logShown is the analysis the game log page shows: its evidence and pattern cards are
	// read from it (16 §2.10); dropped when the player leaves the page.
	logShown atomic.Pointer[app.LogReport]
	// topics is the Group by topic preview last shown: its button applies that one (07 §2.7).
	topics atomic.Pointer[app.TopicPlan]
	// Last upstream timeline result, not the selected copy's installed manifest.
	workshopLatest atomic.Pointer[workshopLatest]

	// icon: the window's icon follows ui.archo.motion off (archoicon.go)
	icon archoIcon

	mu sync.Mutex
	// langSetting is the ui.lang the window last took (Init): another value, set in a
	// terminal meanwhile, switches the window's language at the page's next load.
	langSetting string
	actionMu    sync.Mutex // serializes game actions and save file operations
	// pinnedNeeds: a workspace reader's problems, taken from the window when they are for
	// the state as it is (workspaceRead); needsLocked returns them without reading.
	pinnedNeeds *needsSnapshot
	// lastLinks are the game links the window looked at last (pinNeeds): a page read pins
	// the problems with them and looks again after its reply (checkLinksAfterRead).
	// linksUnchecked is the read whose links are still to be looked at. Guarded by mu.
	lastLinks      []*app.GameLink
	linksUnchecked *needsKey
	launching      atomic.Bool
	packRestoring  atomic.Bool // a pack run's Mods/ is being put back (restorePackRuns)

	packRestoreWarning string // last warning, guarded by packRestoring

	actionsClosed   bool // guarded by mu
	launchCopies    sync.WaitGroup
	filesMu         sync.RWMutex // scans and file jobs; never acquired by page reads/edits
	a               *app.App
	emitFn          atomic.Pointer[func(name string, data any)] // Wails events; unset in tests (setEmit)
	open            func(url string) error                      // the system browser
	openDir         func(dir string) error                      // the file manager (nil: the system's)
	lib             *app.Library                                // Mod library, as of libAt
	libAt           string
	libGate         sync.Mutex // coalesces full inventory builds, never acquired by edits
	problemLookup   problemLookup
	search          fileSearch // Search files (filesearch.go)
	images          imageReads // the text in description images (imagetext.go)
	subRead         subscriptionReader
	copyRead        inventoryReader
	libRead         logReader
	plansRead       logReader
	workspaceReader logReader
	indexRead       logReader
	detailRead      logReader
	relRead         logReader // Relations
	board           *view.Board
	// voteMu guards voteDown: the last time a Workshop vote found Steam out of reach
	// (workshopvote.go), so reads stay quiet for a while.
	voteMu     sync.Mutex
	voteDown   *WorkshopVoteState
	voteDownAt time.Time
	slowCheck  string // the timings the slow-check prompt previews (slowcheck.go); guarded by mu
	boardAt    string
	needs      *view.Needs
	needsAt    string // the database state the needs were built at
	content    view.ContentCache
	busy       map[string]bool    // scan, analyze, pack
	pace       *app.CheckPace     // the running check's priority (LookAtCheck)
	recordTask string             // the running recording of settings windows (settingsrecord.go)
	recordStep app.RecordStep     // how far it is
	recordAt   time.Time          // its start
	lagTask    string             // the running lag analysis's task (LagStop), "" when none
	perfRun    *view.PerfRunState // what that analysis is at (PerfStart)
	// settingPlaces: PaletteOpen's
	settingPlaces atomic.Pointer[settingPlaces]
	flight        flights   // page reads on their way (flight.go)
	feedbackAt    time.Time // the last relay check of FeedbackCheck
	// analyzedKey, analyzedAt: the inputs and end of the last check that succeeded; check
	// again with the same inputs right after it does not start another (Analyze)
	analyzedKey     string
	analyzedAt      time.Time
	workspace       *workspaceSnapshot
	needsCache      map[string]*needsSnapshot
	needsJobs       sync.WaitGroup
	looksWarm       looksWarm    // the open list's looks, read after its first edit (looks_warm.go)
	needsActive     atomic.Int32 // needsJobs still running, for waits that may overlap an Add (tests)
	needsRefreshing bool
	// needsSaving, if set by a test, runs between a needs read's last check and its save
	needsSaving func()
	needsClosed bool
	// autoAnalyzed: the inputs (scope and analysis key) an automatic check already ran for
	// this session; the same inputs never start another by themselves.
	autoAnalyzed map[string]bool
	// analyzeTimer: the pending automatic check (autoAnalyzeLocked); analyzeAfter: one more
	// follows the running check; analyzeSettle: the edit settle time (0: analyzeSettle).
	analyzeTimer  *time.Timer
	analyzeAfter  bool
	analyzeSettle time.Duration
	// needsAsked: a page showing findings (Can it run, Launch) read them since the last
	// check started and the last list edit; with analysis.auto "save" only then does a
	// settled refresh check (an edit's refresh never does, 16 §8.9).
	needsAsked bool
	// sortSnap: the list before and after the last sort that changed it, for View changes
	// and its Undo (GitHub #82).
	sortSnap *view.SortSnapshot
	// stepped: an undo or redo changed the list since the last workspace read was sent. It
	// computed no problem summary (16 §2.5): that read brings the list's problems, as after
	// a history jump, and then the refresh an edit's summary starts (refreshAfterStep).
	stepped bool
	// autoMode is analysis.auto as last read outside s.mu (noteAnalysisAuto): the store has
	// one connection, so the setting is never read while s.mu is held
	autoMode      atomic.Pointer[string]
	needsSequence uint64
	listEdits     uint64
	editFrom      editStart                // where the call under lockEdit began (listshape.go)
	pageTable     atomic.Pointer[modTable] // of the last board read for the page (boardRead)
	// building is the pack this window's build child is making ("" none).
	building  string
	buildRead buildPageReader
	live      view.LiveTracker  // the running game's log (06 §6)
	liveSt    *app.LoadoutState // the loadout Live last followed the game with (liveStateLocked)
	logPath   string            // the log page's Player.log and its clusters' first lines
	logLinks  map[string]view.LogLink
	// monSent is the live Monitor section the log page has, at revision monRev
	// (LogMonitorSince sends what changed since).
	monSent *view.MonitorLog
	monRev  int
	warm    liveWarm // the running game's log kept analysed (livelogwarm.go)
	x       exchange // import and export (exchange.go)
	// removedRule is the rule the editor removed last, for its undo (rules.go).
	removedRule *store.UserRule
	free        releaser // returns memory to the OS after heavy work (memory.go)
	// bgs are the game installation bgsGame's backgrounds; bgPick the image rotation chose for
	// this window (background.go)
	bgs     []app.Background
	bgsGame string
	bgPick  string
	bgRead  backgroundReader
	// Exe runs the scan, analysis and pack build children; "" is this executable (the
	// development harness points it at archo.exe).
	Exe string

	environment      environmentWorker
	monitorOnce      sync.Once
	watchOnce        sync.Once // watchOutside and watchTaskRecord (04 §1.6, 16 §2.16)
	repliesOnce      sync.Once // checkFeedbackReplies (16 §2.14)
	autoOnce         sync.Once
	guideHold        atomic.Bool // the first run has not passed "Read the mods" (GuideHold)
	optInsAsked      atomic.Bool // the "not decided yet" popup was asked this start (OptInsAsk)
	driveAsked       atomic.Bool // the notice about Mods beside the game was asked this start (DriveMoveAsk)
	maintenanceOnce  sync.Once
	idlePass         sync.Mutex // database maintenance or the save upgrade (saveupgrade.go), one at a time
	saveUpgradeOnce  sync.Once
	maintenanceYield func() // called when the idle monitor cancels a pass (tests; nil otherwise)
	autoWG           sync.WaitGroup
	beta             betaSchedule
	rsc              rscBootstrap
	quit             func()             // closes the window (nil in the harness and in tests)
	leave            func()             // a second start no longer finds this window (nil as quit)
	windowTheme      func(bool, string) // synchronises the native frame with the resolved page scheme
	zoom             windowZoom         // settings › interface size (zoom.go)
	memTarget        *memoryTarget      // WebView2's memory target (winmem_policy.go); nil off Windows and in tests
	hidden           atomic.Bool        // the window is minimised or hidden: the watcher looks less often (outsidewatch.go)
	lastLook         atomic.Int64       // when the watcher last looked (Unix ns; 0 before its first look)
	// tasks is the Background tasks record and its lanes (tasks.go, 16 §2.16)
	tasks *app.Tasks
	// backupUsed: the copies the current list used when their backup was queued, "kind id"
	backupUsed   sync.Map
	taskEv       taskEvents
	creditID     string
	creditCancel context.CancelFunc
	creditWG     sync.WaitGroup
	creditClosed bool
	switchQueue  *switchWork // the Steam switch queue's worker (switch_queue.go)
	// PackRunner builds a pack in place of the child process (tests).
	PackRunner func(name string) error
	// TexRunner runs `archo textures optimize` in place of the child process (tests).
	TexRunner     func(args []string, progress func(string)) ([]string, error)
	texLast       TextureEvent       // the running conversion's last progress
	texStop       context.CancelFunc // conversion, separate from counting
	texCancel     context.CancelFunc
	texMeasure    textureMeasurement
	logRead       logReader
	launchMu      sync.Mutex // serializes reads of the current list on Launch
	needsRead     logReader
	texRead       logReader
	looks         looksCache // the looks view's index (looks.go)
	feedback      feedbackState
	costMeasure   loadCostMeasurement
	guideShown    atomic.Bool // GuideShown
	accountMu     sync.Mutex
	accountActive bool
	accountClosed bool
	ll            *subscribe.LoversLab

	uninstall      uninstallState
	saves          savesState  // the Saves page's reader and listing (saves.go)
	review         reviewState // Saves › Play review (savereview.go)
	uninstallSizes app.UninstallSizeCache
	uninstallRead  logReader

	branchCtx    context.Context
	branchCancel context.CancelFunc
	// ScanRunner scans an environment in place of the child process (tests).
	ScanRunner func(env string) (string, error)
	// PerfChild makes the window's performance reports in place of app.ChildPerf (tests).
	PerfChild func(ctx context.Context, exe, home string, spec app.PerfSpec, event func(app.PerfEvent)) error
	// RecordChild runs the window's recordings of settings windows in place of
	// app.ChildRecord (tests).
	RecordChild func(ctx context.Context, exe, home, env string, all bool, step func(app.RecordStep)) error
	// ScanChild runs the window's scans (Scan, RescanIfChanged) in place of
	// app.ChildScanContext (tests: the flags a scan starts with).
	ScanChild func(ctx context.Context, exe, home, env string, progress func(app.ScanProgress), flags ...string) (string, error)
	// SecurityChild reads new Mods for what they can do after a scan (readSecurity) in place
	// of app.ChildSecurityRead (tests). With ScanChild set and this nil, nothing is read.
	SecurityChild func(exe, home, env string, progress func(app.ScanProgress)) (string, error)
	scanStopped   bool // the last scan was stopped by the player (RescanIfChanged)
	securityAgain bool // a scan ended while readSecurity ran: once more after it
	// securityAfterCheck: a scan ended while a check ran; readSecurity starts when it ends
	securityAfterCheck bool

	subRevision     atomic.Uint64 // completed tasks may change files without a DB write
	command         commandWorker
	connectorDialog connectorDialog
	prompts         *steamPrompts // SteamCMD's password and Guard prompts (steamprompt.go)
}

func newAPI(a *app.App) *API {
	ctx, cancel := context.WithCancel(context.Background())
	a.Refs, a.Pace = &app.RefBuilds{}, &app.CheckPace{}
	s := &API{a: a, pace: a.Pace, open: openURL, busy: map[string]bool{}, branchCtx: ctx, branchCancel: cancel}
	s.noteAnalysisAuto(a)
	s.langSetting = cmds.Setting(a, "ui.lang")
	a.TryWorkspaceSync()
	a.LaunchWait = func(text string) { s.send("launch-wait", map[string]any{"text": view.T(text)}) }
	// A SteamCMD window that may ask for the password opens or closes (11 §3).
	a.SteamCMDSignIn = func(open bool) { s.send("steamcmd-signin", map[string]any{"open": open}) }
	s.prompts = &steamPrompts{s: s}
	a.SteamCMDPrompter = s.prompts
	a.SteamPrompt = s.promptConnector
	a.ConnectorDownload = s.watchConnector
	a.LooksCache = s.looksBuild
	s.looks.freed = s.free.soon
	a.LooksScans = &looks.ScanCache{Idle: readerIdle, Dropped: s.free.soon}
	s.startTasks()
	s.startCreditLocked()
	s.startSwitchQueueLocked()
	return s
}

// setEmit sets where events go; nil drops them. Safe while background tasks send.
func (s *API) setEmit(f func(name string, data any)) { s.emitFn.Store(&f) }

// send emits an event to the page; its data goes through Reply like a method's reply.
func (s *API) send(name string, data any) {
	if f := s.emitFn.Load(); f != nil && *f != nil {
		fill := perftrace.Span("reply-" + name)
		r := Reply(data)
		fill()
		defer perftrace.Span("emit-" + name)()
		(*f)(name, r)
	}
}

// ---- start ----

// processStart is when this process began (close enough: package initialisation).
var processStart = time.Now()

// Ready is called once the launch page or first-run guide has drawn; it logs the
// start-up time to <data>/logs/gui.log.
func (s *API) Ready() {
	defer perftrace.Span("Ready")()
	s.startAutomatic()
	s.startRSC()
	s.scheduleBeta()
	s.startMaintenance()
	s.startSaveUpgrade()
	go s.a.PruneOps()           // the operation log's retention (13 §1.3), after the first draw
	s.prepareBackgrounds(false) // menu extraction starts after the first draw (16 §3.1)
	s.monitorOnce.Do(s.checkMonitor)
	s.watchOnce.Do(func() { go s.watchOutside(); go s.watchTaskRecord() })
	s.repliesOnce.Do(s.checkFeedbackReplies)
	ms := time.Since(processStart).Milliseconds()
	dir := filepath.Join(s.a.Home, "logs")
	if os.MkdirAll(dir, 0o755) != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, "gui.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s ready %d ms (%s)\n", time.Now().Format(time.RFC3339), ms, buildinfo.String())
}

// checkMonitor installs or updates Archo Monitor in a child process once per window (19 §6)
// and, when that changed something, refreshes the page the way a scan does.
func (s *API) checkMonitor() {
	home, env, exe := s.a.Home, s.a.EnvName, s.Exe
	go func() {
		// Then the mod folders: what changed while RimArcho was closed (04 §1.6). After the
		// Monitor, so the two never scan at once.
		defer s.rescanIfChanged("window start")
		var out string
		var err error
		if exe != "" {
			out, err = app.ChildMonitorExe(exe, home, env)
		} else {
			out, err = app.ChildMonitor(home, env)
		}
		if err != nil || !monitorChanged(out) {
			return
		}
		s.mu.Lock()
		s.board, s.needs = nil, nil
		s.mu.Unlock()
		s.send("scan", map[string]any{"ok": true, "text": view.T("Archo Monitor is ready")})
	}()
}

// monitorChanged reports whether `monitor install` changed something the page shows: it
// copied or replaced the Monitor, registered or merged its source, or edited a plan
// (cmds.MonitorLines). The lines naming the plans it left alone ("plan:X: not added: no
// Harmony") and the deferred replacement while a game runs come on every start and change
// nothing; until 1.0.6 they dropped the window's board each time (VM round 1.0.6, B2).
func monitorChanged(out string) bool {
	return monitorChangeRe.MatchString(out)
}

var monitorChangeRe = regexp.MustCompile(`\binstalled \S+ to |\breplaced .*\(a development build changed\)|\bregistered src:|\bmerged \d+ older monitor|\(one undoable edit\)`)

// Start is what the page needs once: the language, its text table, the commands.
type Start struct {
	Lang        string `json:"lang"`
	Accent      string `json:"accent"`
	Theme       string `json:"theme"`
	ArchoMotion string `json:"archoMotion"` // ui.archo.motion: live, still, or off (no Archo, 16 §7.1)
	Motion      string `json:"motion"`
	TagRows     string `json:"tagRows"`  // ui.tagrows: band, background or title (16 §2.5)
	Thumbs      bool   `json:"thumbs"`   // ui.thumbs: a Mod's cover picture on its row (16 §2.5)
	RowPos      bool   `json:"rowPos"`   // ui.rowpos: the load-order number on Enabled's rows
	Search      string `json:"search"`   // ui.gui.search: both | enabled | disabled (16 §2.5, GitHub #81)
	RowIcons    bool   `json:"rowIcons"` // ui.rowicons: the source and category icons on the rows
	// ui.archo.side and ui.archo.quick: Archo in the sidebar and her quick buttons, in order
	// (16 §7.1 "Quick buttons")
	ArchoSide  bool              `json:"archoSide"`
	ArchoQuick []string          `json:"archoQuick"`
	Text       map[string]string `json:"text"`
	ExtraText  map[string]string `json:"extraText,omitempty"`
	Commands   []view.Command    `json:"commands"`
	Version    string            `json:"version"`
	// Ops is the op table both pages' menus, hint lines and keys come from (16 §8.5).
	Ops []view.Op `json:"ops"`
	// OS is runtime.GOOS: texts that name a program file say it as this system does.
	OS string `json:"os"`
	// ModTextNew: announce suggested names on the launch page (07 §6.1): they are off, the
	// interface's language is one they serve, and the player has not dismissed the hint
	ModTextNew bool `json:"modTextNew,omitempty"`
	// RowLookNew: announce the list appearance switches on the launch page (16 §2.15): the
	// player came from a version without them (never saw the first-run guide's "List
	// appearance"), changed none of them and has not dismissed the hint
	RowLookNew bool `json:"rowLookNew,omitempty"`
	// UsageGuideNew: offer the usage guide on the launch page (16 §2.19): the player has
	// not dismissed the line; the page shows it once there is a Game Config
	UsageGuideNew bool `json:"usageGuideNew,omitempty"`
}

// Init returns the page's start data.
func (s *API) Init() *Start {
	s.zoom.apply(ZoomFactor(s.a)) // the window opens zoomed; a change in Settings reaches it here (reaccent)
	defer perftrace.Span("Init")()
	s.guideShown.Store(false) // a page loaded again shows no guide
	s.mu.Lock()
	defer s.mu.Unlock()
	// The page asks at every load: a `config set ui.lang` made in a terminal reaches the
	// window at its next reload, as the accent and theme do (VM 2026-12-06 V1 bug 5).
	if v := cmds.Setting(s.a, "ui.lang"); v != s.langSetting {
		s.langSetting = v
		view.SetLang(v)
	}
	// Archo off also changes the window's icon at once (16 §7.1, §8.6)
	motion := cmds.Setting(s.a, "ui.archo.motion")
	s.icon.follow(motion != "off")
	return &Start{Lang: view.Lang(), Accent: cmds.Setting(s.a, "ui.accent"), Theme: cmds.Setting(s.a, "ui.theme"), ArchoMotion: motion, Motion: cmds.Setting(s.a, "ui.motion"), TagRows: cmds.Setting(s.a, "ui.tagrows"), Thumbs: cmds.Setting(s.a, "ui.thumbs") == "on", RowPos: cmds.Setting(s.a, "ui.rowpos") == "on", RowIcons: cmds.Setting(s.a, "ui.rowicons") != "off", Search: s.searchScope(), ArchoSide: cmds.Setting(s.a, "ui.archo.side") != "off", ArchoQuick: cmds.QuickActionList(s.a), Text: view.Table(), ExtraText: view.ExtraText(), Commands: view.Commands, Version: buildinfo.String(), Ops: view.OpTable(), OS: runtime.GOOS,
		ModTextNew: s.modTextNew(), RowLookNew: s.rowLookNew(), UsageGuideNew: s.usageGuideNew()}
}

// ---- the board ----

// Board is the three columns with what surrounds them.
type Board struct {
	Problems *view.ListProblems `json:"problems,omitempty"`
	*view.Board
	// the columns as places in the Mod table (boardwire.go)
	*BoardWire
	Status map[string]int `json:"status"` // row icons (16 §7)
	// Reasons are the items behind each row icon, for its hover / pinned popover (16 §4.2).
	// The page takes them from Problems, which carries the same map: sent twice it was half
	// of a 93 MB workspace read (18 §2 "Common operations").
	Reasons         view.ReasonMap `json:"-"`
	Needs           int            `json:"needs"` // the top bar's number
	Stamp           string         `json:"stamp"` // the database state: the page reloads when it changes
	EnvironmentRows []view.EnvRow  `json:"environmentRows"`
	Envs            []string       `json:"envs"`
	Error           string         `json:"error,omitempty"`
	Scanning        bool           `json:"scanning"`
	Analyzing       bool           `json:"analyzing"`
	Never           bool           `json:"neverScanned"`
}

// Board builds the columns (16 §2.5) and the counts from the workspace.
func (s *API) Board() *Board {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.free.soon()
	return s.boardLocked()
}

func (s *API) boardLocked() *Board {
	defer perftrace.Span("Board-build")()
	key, err := s.a.LoadoutKey()
	// the board holds worded text (a copy's label), so another language builds it again
	lang := "|" + view.Lang()
	key += lang
	b := s.board
	if err != nil || b == nil || key != s.boardAt {
		b, err = view.BuildBoard(s.a)
		if err == nil {
			s.boardAt, _ = s.a.LoadoutKey()
			s.boardAt += lang
		}
	}
	s.board = b
	wireDone := perftrace.Span("board-wire")
	out := &Board{Board: b, BoardWire: wireOf(b), Stamp: s.boardStamp(), Scanning: s.busy["scan"], Analyzing: s.busy["analyze"]}
	wireDone()
	if err != nil {
		out.Error = view.Humanize(nil, err.Error())
		return out
	}
	envs, err := s.a.Store.Envs()
	if err != nil {
		out.Error = view.ErrorText(err.Error())
		return out
	}
	cur, _ := s.a.Env()
	current := ""
	if cur != nil {
		current = cur.ID
	}
	out.EnvironmentRows = view.EnvironmentRows(s.a, current)
	out.Envs = make([]string, 0, len(envs))
	for _, e := range out.EnvironmentRows {
		out.Envs = append(out.Envs, e.Name)
	}
	if e, err := s.a.Env(); err == nil {
		sc, _, _ := s.a.LastScan(e.GameID)
		out.Never = sc == nil
	}
	n := s.needsLocked()
	if n.Error != "" {
		out.Error = n.Error
		return out
	}
	out.Problems = s.problemsNowLocked(n)
	out.Status, out.Reasons, out.Needs = n.Status, n.Reasons, n.Count
	return out
}

// Stamp is the database state; the page asks on focus and reloads when it changed (G8).
// PackList is the environment's packs, how many belong to other environments, and the
// builds running or cut short.
type PackList struct {
	Rows       []view.PackRow       `json:"rows"`
	Others     int                  `json:"others"`
	Unfinished []view.UnfinishedRow `json:"unfinished"`
	Building   string               `json:"building,omitempty"` // the build this window started
}

// Packs lists the current environment's packs (10).
func (s *API) Packs() (*PackList, error) {
	return join(&s.flight, "Packs", s.packsRead)
}

func (s *API) packsRead() (*PackList, error) {
	r, err := s.detachedReader()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	defer s.free.soon()
	rows, others, err := view.PackRows(r)
	if err != nil {
		return nil, err
	}
	un, err := view.UnfinishedRows(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	return &PackList{Rows: rows, Others: others, Unfinished: un, Building: s.building}, err
}

// PackNameCheck says what is wrong with a new pack's name ("" when it can be used).
func (s *API) PackNameCheck(name string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	name = strings.TrimSpace(name)
	if name == "" {
		return view.T("Name the pack")
	}
	if app.CheckPackName(name) != nil {
		return view.T("Only letters, digits, spaces and . _ - (up to 64)")
	}
	if _, err := s.a.ReadPack(name); err == nil {
		return view.T("A pack with this name already exists")
	}
	return ""
}

// PackRevision is the revision of the pack name (0: no such pack): the build page offers
// to make the next one (10 §2).
func (s *API) PackRevision(name string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, err := s.a.ReadPack(strings.TrimSpace(name)); err == nil && !p.Light {
		return p.Rev()
	}
	return 0
}

// packBuildFlags are a build's flags: textures, settings left out, a new revision, every
// game version's folders kept.
func packBuildFlags(tex int, noSettings, update, keep bool) []string {
	out := app.PackBuildArgs(view.PackTextureOptions(tex))
	if keep {
		out = append(out, "--keep-versions")
	}
	if noSettings {
		out = append(out, "--no-settings")
	}
	if update {
		out = append(out, "--update")
	}
	return out
}

// PackDryRun is preview the file list without writing to disk: the text of archo pack build --dry-run (nothing is written).
func (s *API) PackDryRun(name string, tex int, noSettings, update, keep bool) []string {
	r, err := s.detachedReader()
	if err != nil {
		return []string{view.ErrorText(err.Error())}
	}
	defer r.Close()
	argv := append([]string{"pack", "build", strings.TrimSpace(name), "--dry-run"}, packBuildFlags(tex, noSettings, update, keep)...)
	text, _ := cmds.Execute(r, argv)
	st, _ := r.Loadout()
	var out []string
	for _, l := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		if strings.HasPrefix(l, "usage:") {
			break // a refused build ends with the command's usage: not for the page
		}
		out = append(out, view.Humanize(st, l))
	}
	for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
		out = out[:len(out)-1]
	}
	return out
}

// Pack is one pack's page (16 §2.7).
func (s *API) Pack(name string) (*view.PackPage, error) {
	r, err := s.detachedReader()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	defer s.free.soon()
	return view.BuildPackPage(r, name)
}

// PackExport writes a pack to a file the player picks (pack export): the save dialog in
// the window; file is the typed path where there is none. "" when it was cancelled. With
// list it writes only the pack's list, as a RimArcho list.
func (s *API) PackExport(name, file string, list bool) (string, error) {
	ext := ".archopack"
	if list {
		ext = ".archolist.json"
	}
	if file == "" {
		if s.x.native == nil {
			return "", errors.New(view.T("No file dialog here. Use the desktop window"))
		}
		f, err := s.x.native.saveFile(view.T("Export pack"), name+ext, [][2]string{{"*" + ext, "*" + ext}, {"All files (*.*)", "*.*"}})
		if err != nil || f == "" {
			return "", err
		}
		file = f
	}
	r, err := s.detachedReader()
	if err != nil {
		return "", err
	}
	defer r.Close()
	n, err := r.ExportPack(name, file, list)
	if err != nil {
		return "", err
	}
	if list {
		return view.Tf("Exported the list of pack %s to %s", name, file), nil
	}
	return view.Tf("Exported pack %s to %s (%s)", name, file, view.SizeText(n)), nil
}

// PackBuild starts building the pack in an `archo pack build` child process and returns at
// once: the copy takes minutes and holds nothing here, so every page keeps working, and it
// goes on when the window closes. "pack" events carry the progress (view.PackProgress) and
// the end. One build at a time.
// noSettings leaves the list's Mod settings out; update makes the next revision of the
// existing pack name (its Mods replaced, its saves and settings kept); keep copies every
// Mod whole, with its folders for other game versions.
func (s *API) PackBuild(name string, tex int, noSettings, update, keep bool) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := app.CheckPackName(name); err != nil {
		return "", err
	}
	if s.busy["pack"] {
		return "", errors.New(view.T("Another pack is being created. Wait for it to finish."))
	}
	if un, err := s.a.UnfinishedPacks(); err == nil {
		for _, u := range un {
			if u.Running {
				return "", errors.New(view.T("Another pack is being created. Wait for it to finish."))
			}
		}
	}
	if _, err := s.a.ReadPack(name); err == nil && !update {
		return "", fmt.Errorf("pack %q exists; remove it first or pick another name", name)
	} else if err != nil && update {
		return "", err
	}
	s.busy["pack"], s.building = true, name
	tmp := filepath.Join(s.a.PacksDir(), name+app.TmpSuffix)
	logPath := filepath.Join(s.a.Home, "logs", "pack-build.log")
	run := s.PackRunner
	if run == nil {
		home, env, exe, plan := s.a.Home, s.a.EnvName, s.Exe, s.a.OpenPlanName()
		extra := packBuildFlags(tex, noSettings, update, keep)
		run = func(name string) error {
			if exe != "" {
				return app.ChildPackBuildExe(exe, home, env, plan, name, logPath, extra...)
			}
			return app.ChildPackBuild(home, env, plan, name, logPath, extra...)
		}
	}
	task := s.beginSelf(view.TaskPack, name, func() error { _, err := s.PackStop(name); return err })
	s.tasks.Update(task, func(t *app.Task) { t.Target, t.Detached = name, true })
	go s.watchBuild(task, name, tmp, logPath, run)
	return view.Tf("Creating pack %s in the background · other pages stay usable, and the window can close", name), nil
}

// watchBuild runs the build and passes its progress file on as events until it ends.
func (s *API) watchBuild(task, name, tmp, logPath string, run func(string) error) {
	done := make(chan error, 1)
	go func() { done <- run(name) }()
	t := time.NewTicker(300 * time.Millisecond)
	defer t.Stop()
	var last view.PackProgress
	for {
		select {
		case err := <-done:
			var report app.PackBuildReport
			if err == nil {
				var readErr error
				report, readErr = app.ReadPackBuildReport(logPath, name)
				if readErr != nil {
					report.Warnings = []string{view.T("Could not read the build report.") + " " + readErr.Error()}
				}
			}
			s.mu.Lock()
			s.busy["pack"], s.building = false, ""
			s.mu.Unlock()
			ev := view.PackProgress{Name: name, Done: true, Ok: err == nil, Step: 5, Frac: 1, Text: view.Tf("Created pack %s", name)}
			if err != nil {
				ev.Step, ev.Frac, ev.Text = last.Step, last.Frac, ""
				lines := strings.Split(view.Humanize(nil, err.Error()), "\n")
				for i, l := range lines {
					lines[i] = view.T(strings.TrimPrefix(strings.TrimSpace(l), "error: "))
				}
				reason := strings.Join(lines, "\n")
				ev.Error = failedText(view.TaskPack, name, reason)
				s.tasks.Update(task, func(t *app.Task) { t.Step = last.Step })
				end := app.TaskFailed
				if s.tasks.StopAsked(task) {
					end = app.TaskStopped
				}
				s.tasks.Finish(task, end, reason)
			} else {
				s.tasks.Update(task, func(t *app.Task) { t.Step = 5 })
				if report.Failed > 0 || len(report.Warnings) > 0 {
					ev.Partial = true
					for _, warning := range report.Warnings {
						ev.Text += "  " + view.ErrorText(warning)
					}
					if report.Failed > 0 {
						ev.Text += "  " + view.Tf("Textures that failed to convert: %d", report.Failed)
					}
					s.tasks.Finish(task, app.TaskPartial, ev.Text)
				} else {
					s.endSelf(task, nil, ev.Text)
				}
			}
			s.send("pack", ev)
			return
		case <-t.C:
			if p := app.ReadBuildProgress(tmp); p != nil {
				if pp := view.ProgressOf(p); pp != last {
					last = pp
					s.tasks.Update(task, func(t *app.Task) { t.Step, t.Frac, t.Phase = pp.Step, pp.Frac, pp.Text })
					s.send("pack", pp)
				}
			}
		}
	}
}

// PackStop asks a running build to stop (it removes what it copied).
func (s *API) PackStop(name string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.a.StopBuild(name); err != nil {
		return "", err
	}
	return view.Tf("Asked %s to stop", name), nil
}

// PackRemoveUnfinished deletes what a build cut short copied (its folder in the packs
// folder, nothing else).
func (s *API) PackRemoveUnfinished(name string) (string, error) {
	r, err := s.detachedReader()
	if err != nil {
		return "", err
	}
	defer r.Close()
	defer s.subRevision.Add(1)
	if err := r.RemoveUnfinished(name); err != nil {
		return "", err
	}
	return view.Tf("Deleted the unfinished pack %s", name), nil
}

// PackLaunch plays a pack. move: the player agreed to move the folders in the way into the
// lock library first (Outcome.Moves, 10 §3).
func (s *API) PackLaunch(name string, move bool) (*view.Outcome, error) {
	r, done, err := s.actionSession(true)
	if err != nil {
		return nil, err
	}
	defer done()
	return view.LaunchPack(r, name, move), nil
}

// PackIgnore stops a pack's warnings (16 §2.5): one press, no question.
func (s *API) PackIgnore(name string) (string, error) {
	defer s.subRevision.Add(1)
	s.mu.Lock()
	defer s.mu.Unlock()
	return view.IgnorePack(s.a, name)
}

// PackRemove moves a pack to the recycle bin.
func (s *API) PackRemove(name string) (string, error) {
	defer s.subRevision.Add(1)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.a.RemovePack(name, false); err != nil {
		return "", err
	}
	return view.Tf("Pack %s is in the recycle bin", name), nil
}

// Directories checks paths on disk even when no database row changed.
func (s *API) Directories() ([]app.ManagedDirectory, error) {
	defer perftrace.Span("Directories")()
	s.mu.Lock()
	defer s.mu.Unlock()
	// The startup check (16 §2.14) asks to locate only what Steam cannot tell: a game or
	// Workshop folder Steam moved (a reinstall into another library) is followed first, as
	// "folder set" would (03 §3.2 item 4); the next rescan reads it.
	if notes, err := s.a.FollowSteam(); err != nil {
		return nil, err
	} else if len(notes) > 0 {
		s.board, s.needs = nil, nil
	}
	dirs, err := s.a.ManagedDirectories()
	dirs = view.DirectoriesToLocate(dirs)
	for i := range dirs {
		dirs[i].Label = view.DirectoryLabel(dirs[i])
	}
	return dirs, err
}

// Settings is the settings page (16 §2.14).
func (s *API) Settings() []view.SettingGroup {
	v, _ := join(&s.flight, "Settings", func() ([]view.SettingGroup, error) { return s.settingsRead(), nil })
	return v
}

func (s *API) settingsRead() []view.SettingGroup {
	r, err := s.detachedReader()
	if err != nil {
		return nil
	}
	defer r.Close()
	defer s.free.soon()
	// The Game Config's own settings are on the Game Config page (16 §2.8), not here.
	defer r.UseStoredWorkspace()()
	return view.SettingsPage(r, nil)
}

// Environment is the environment page: the environments, the current one's folders and
// launch.
func (s *API) Environment() *view.EnvPage {
	v, _ := join(&s.flight, "Environment", func() (*view.EnvPage, error) { return s.environmentRead(), nil })
	return v
}

func (s *API) environmentRead() *view.EnvPage {
	r, err := s.detachedReader()
	if err != nil {
		return &view.EnvPage{}
	}
	defer r.Close()
	defer s.free.soon()
	// This view needs only the environment's settings, not every installed Mod.
	var st *app.LoadoutState
	if e, err := r.Env(); err == nil {
		st = &app.LoadoutState{Ix: &app.Index{Env: e}}
	}
	return view.BuildEnvPage(r, st)
}

// ToolInstallOffer reads download details only after an explicit installation request.
func (s *API) ToolInstallOffer(name string) (*app.SteamCMDOffer, error) {
	a, err := s.detachedReader()
	if err != nil {
		return nil, err
	}
	defer a.Close()
	return a.OfferDep(name)
}

// ApplySetting runs one of the settings page's commands, with value in place of {}.
func (s *API) ApplySetting(argv []string, value string) ([]string, error) {
	if err := view.SettingCommand(argv); err != nil {
		return nil, err
	}
	if argv[0] == "usage" {
		return s.usageAction(argv)
	}
	if len(argv) >= 2 && argv[0] == "env" && argv[1] == "set" {
		release, err := s.lockEdit()
		if err != nil {
			return nil, err
		}
		defer release()
	} else {
		s.mu.Lock()
		defer s.mu.Unlock()
	}
	run := make([]string, len(argv))
	for i, x := range argv {
		if x == "{}" {
			x = value
		}
		run[i] = x
	}
	if kind := view.SettingTask(run); kind != "" {
		t := s.queueSettingTaskLocked(kind, run, "")
		return []string{settingQueued(t)}, nil
	}
	text, code := cmds.Execute(s.a, run)
	if len(run) == 4 && run[0] == "config" && code == cmds.ExitOK {
		s.networkSettingLocked(run[2])
	}
	s.board, s.needs = nil, nil
	if len(run) == 4 && run[0] == "config" && run[2] == "analysis.auto" && code == cmds.ExitOK {
		v := run[3]
		s.autoMode.Store(&v)
	}
	if len(run) == 4 && run[0] == "config" && strings.HasPrefix(run[2], "modtext.") {
		s.lib = nil // the library's search reads the suggested names (07 §6.1)
	}
	// suggested names on, or another interface language while they are on (VM 2026-12-15
	// Windows bug D: changing the language downloaded nothing): RefreshModText does nothing
	// when they are off or the language's copy is fresh
	if len(run) == 4 && run[0] == "config" && code == cmds.ExitOK && (run[2] == app.ModTextSetting && run[3] == "on" || run[2] == "ui.lang") {
		s.lib = nil
		// the data file of the interface's language, fetched now rather than with the next
		// weekly update; the details show it once it is there. Its own goroutine: the
		// session is opened after this call lets go of s.mu (detachedReader takes it)
		go func() {
			r, err := s.detachedReader()
			if err != nil {
				return
			}
			defer r.Close()
			_ = r.RefreshModText(false) // a failure: the next weekly update tries again
		}()
	}
	if len(run) == 4 && run[0] == "config" && run[2] == "ui.lang" && code == cmds.ExitOK {
		view.SetLang(run[3])
	}
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if code != cmds.ExitOK {
		return nil, errors.New(view.Humanize(nil, strings.Join(lines, " ")))
	}
	// the status line reads the first line: never the CLI's own ("set ui.lang = zh",
	// "env:sim updated [current]"; VM rounds 12-03)
	if len(run) >= 2 && (run[0] == "config" && run[1] == "set" || run[0] == "env" && run[1] == "set") {
		return []string{view.T("Setting saved")}, nil
	}
	return view.Lines(lines), nil
}

// usageAction runs one of the privacy section's ID commands (16 §2.14 "Usage count": usage
// held, forget, reset-id) on a session of its own: held and forget wait up to 15 s for the
// feedback relay, and the window keeps answering meanwhile.
func (s *API) usageAction(argv []string) ([]string, error) {
	r, err := s.detachedReader()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	text, code := cmds.Execute(r, argv)
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if code != cmds.ExitOK {
		return nil, errors.New(view.Humanize(nil, strings.Join(lines, " ")))
	}
	return view.Lines(lines), nil
}

// History is the history area (16 §2.5): unsaved steps around now, then the versions.
func (s *API) History() ([]view.HistItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.board == nil || s.board.St == nil {
		return nil, nil
	}
	return view.HistoryItems(s.a, s.board.St)
}

// Live reports the running game and the errors its log gained (16 §2.1); the page asks
// every two seconds.
func (s *API) Live() (*view.Live, error) {
	defer perftrace.Span("Live")()
	s.mu.Lock()
	defer s.mu.Unlock()
	if l := s.outsideSwitchLocked(); l != nil {
		return l, nil
	}
	st := s.liveStateLocked()
	if st == nil {
		return &view.Live{}, nil
	}
	l, err := s.live.Update(s.a, st)
	if err == nil {
		s.warmLiveLogLocked(l.Running)
	}
	s.restorePackRuns()
	l.Cap(liveShown)
	return l, err
}

// outsideSwitchLocked: another process (`archo env use` or `env remove`, `archo plan use`, the
// TUI) chose another current Game Config, or another current list while the window shows the
// current one, or edited the shown list (`archo move`). The window follows as the TUI does (16 §9.1): a Game Config the window chose
// itself no longer holds it (VM V2 2026-12-14: it kept a removed Game Config and its pages said
// "no Game Config named"), and the page reads again (Live.Follow). nil: nothing moved.
// The window's own switches set the current Game Config together with the board they adopt,
// under s.mu, so they never show here; a list switch on its way does, and the page waits
// for its own switch then.
func (s *API) outsideSwitchLocked() *view.Live {
	var shown *app.LoadoutState
	if s.board != nil {
		shown = s.board.St
	}
	if shown == nil || shown.Ix == nil || shown.Ix.Env == nil {
		return nil
	}
	cur, err := s.a.Store.CurrentEnv()
	if err != nil || cur == nil {
		return nil
	}
	if cur.ID != shown.Ix.Env.ID {
		s.a.EnvName, s.a.PlanName, s.a.OpenPlan = "", "", 0
		s.board, s.needs, s.lib, s.liveSt = nil, nil, nil, nil
		return &view.Live{Follow: "env:" + cur.ID, FollowEnv: cur.Name}
	}
	// The shown list itself edited by another process (`archo move`, an agent): the board
	// reads it again (pre-release VM round 2026-12-15: a terminal move right after the
	// window's Save stayed unseen for a minute, Save saying "no changes"). The window's own
	// edits hold s.mu and drop the board, so they never show here.
	if shown.Plan != nil && shown.WS != nil {
		if key, moved := s.a.Store.WorkspaceMoved(shown.Plan.ID, shown.WS.Entries, shown.WS.Groups); moved {
			s.board, s.needs = nil, nil
			return &view.Live{Follow: "list:" + key}
		}
	}
	if shown.Plan == nil {
		return nil
	}
	p := s.a.Store.CurrentPlanID(cur.ID)
	opened := s.a.OpenPlan != 0 || s.a.PlanName != "" // stays open (07 §1.3)
	if !opened && p != 0 && p != shown.Plan.ID {
		return &view.Live{Follow: fmt.Sprintf("plan:%d", p)}
	}
	// Whether the game launches with the shown list is read again (VM V1 2026-12-23: its name
	// kept saying the game launches with another, until the window got the focus).
	if l := s.board.Lists; l != nil && (l.Current == shown.Plan.Name) != (p == shown.Plan.ID) {
		s.board, s.needs = nil, nil
		return &view.Live{Follow: fmt.Sprintf("current:%d", p)}
	}
	return nil
}

// restorePackRuns puts the Game Config's links back once a pack's game is gone (09 §3),
// in the background: Live follows the game every two seconds, so an exit or a crash is
// seen within that, and a window opened after the game ended restores at its first poll.
func (s *API) restorePackRuns() {
	if !s.a.PackRunPending() || !s.packRestoring.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer s.packRestoring.Store(false)
		if !s.a.PackRunsDue() { // the pack's game still runs: a process listing, no session
			return
		}
		r, done, err := s.actionSession(false) // never beside a launch or a save
		if err != nil {
			return
		}
		defer done()
		if _, err := r.RestorePackRuns(); err != nil {
			if msg := view.ErrorText(err.Error()); msg != s.packRestoreWarning {
				s.packRestoreWarning = msg
				s.send("pack-restore-warning", msg)
			}
		} else {
			s.packRestoreWarning = ""
		}
	}()
}

// liveShown is how many of this run's errors Live sends: Can it run shows a run block's first
// 50 (RUN_SHOWN in screens.js) and counts the rest (16 §2.4).
const liveShown = 50

// liveStateLocked is the loadout Live follows the game with: the board's, else the last one
// it used while that is still the current environment's. Invalidations drop the board until
// the page reads the workspace again; the running game must not vanish meanwhile (a poll
// then would also take the gap for the game's exit). VM round 1.0.6, B2.
func (s *API) liveStateLocked() *app.LoadoutState {
	if s.board != nil && s.board.St != nil {
		s.liveSt = s.board.St
		return s.liveSt
	}
	if s.liveSt == nil {
		return nil
	}
	if e, err := s.a.Env(); err != nil || e == nil || e.ID != s.liveSt.Ix.Env.ID {
		s.liveSt = nil
	}
	return s.liveSt
}

// CurrentEnv is the current Game Config's name, read now ("" when there is none). A page that
// must know which game it shows asks this, not the board on screen: a board read is skipped
// while a switch runs, edits are on their way or the data is held, so after a switch the board
// can still be the old game's (fulldetail.js reopen, 16 §4.2).
func (s *API) CurrentEnv() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, err := s.a.Env()
	if err != nil || e == nil {
		return ""
	}
	return e.Name
}

func (s *API) Stamp() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.boardStamp()
}

// boardStamp names the data a workspace read shows: the database, and the packs' folder,
// whose names the sidebar and Start list (a pack built or removed by the CLI or an agent
// writes no row).
func (s *API) boardStamp() string { return s.a.Store.ChangeKey() + "|" + s.packsStamp() }

// packsStamp changes when a pack's folder is added, renamed or removed; "" with no packs folder.
func (s *API) packsStamp() string {
	fi, err := os.Stat(s.a.PacksDir())
	if err != nil {
		return ""
	}
	return strconv.FormatInt(fi.ModTime().UnixNano(), 36)
}

// Filter returns the indexes of a column's rows that match the query (16 §3.7), and how
// many rows match in each column (for "other lists: …", 16 §3.7).
func (s *API) Filter(col int, query string) (*Filtered, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.board == nil || s.board.St == nil || col < 0 || col > 2 {
		return &Filtered{}, nil
	}
	q := view.ParseQuery(query)
	f := view.MatchFacts{Status: s.needsLocked().Status}
	if q.NeedsContent() {
		c, err := s.content.Get(s.a, s.board.St)
		if err != nil {
			return nil, err
		}
		f.Content = c
	}
	out := &Filtered{}
	var tags []string
	for k := range s.board.Cols {
		for i := range s.board.Cols[k] {
			tags = append(tags, s.board.Cols[k][i].InTags()...)
		}
	}
	out.Complete = view.CompleteQuery(query, tags)
	for k := range s.board.Cols {
		ix := q.Filter(s.board.Cols[k], f)
		out.Counts[k] = len(ix)
		if k == col {
			out.Rows = ix
		}
	}
	return out, nil
}

// Filtered is the result of a column search.
type Filtered struct {
	Rows   []int  `json:"rows"`
	Counts [3]int `json:"counts"`
	// Complete is the grey text after the query that tab accepts (16 §3.7).
	Complete string `json:"complete,omitempty"`
}

// ---- the detail ----

// Detail is one mod's detail (16 §4.1), in the order the page shows it.
type Detail struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	Authors    string      `json:"authors,omitempty"`
	Kind       string      `json:"kind"`
	Header     []string    `json:"header"`
	Status     int         `json:"status"`
	StatusText string      `json:"statusText"`
	Facts      []view.Fact `json:"facts"`
	// Fields is the detail's one field list (16 §4.1): Archo ID, package, location, Workshop,
	// tags, languages, dependencies, conflicts.
	Fields   []view.Field   `json:"fields"`
	Deps     []view.Dep     `json:"deps"`
	Show     string         `json:"show"`
	Note     string         `json:"note,omitempty"`
	State    string         `json:"state,omitempty"` // the Workshop page's state
	Fetch    bool           `json:"fetch,omitempty"` // fetch the Workshop page after the cursor rests (view.WantsFetch)
	About    []bbcode.Block `json:"about"`
	Workshop []bbcode.Block `json:"workshop"`
	// Page and PageTitle: a Git or download-page subscription's page text and its heading
	// (16 §4.3), after the others; none for other Mods.
	Page      []bbcode.Block `json:"page,omitempty"`
	PageTitle string         `json:"pageTitle,omitempty"`
	History   string         `json:"history,omitempty"`
	// Updated: the Mod has an update in its history, whose notes the detail asks for (16 §4.1)
	Updated     bool         `json:"updated,omitempty"`
	Missing     bool         `json:"missing,omitempty"`
	CanSeparate bool         `json:"canSeparate,omitempty"`
	URL         string       `json:"url,omitempty"` // the Workshop page
	Pos         int          `json:"pos,omitempty"`
	Version     *view.Reason `json:"version,omitempty"`
	// Data: Can it run's items about this Mod that rest on shared-log data or the
	// replacement library, each with "Data is outdated" (16 §2.9)
	Data []view.DataNote `json:"data,omitempty"`
	// Suggest: the Mod's suggested name and summary in the interface's language (07 §6.1), when
	// the setting is on; Name is "" when the Mod has an alias, Summary when the Workshop
	// page already shows Steam's own translation.
	Suggest *app.ModText `json:"suggest,omitempty"`

	LocalUpdated int64 `json:"localUpdated"` // observed update of this copy, not the Workshop publication date
}

// Detail returns the detail of an instance; fetch allows the network for the Workshop
// page (the page asks again after the cursor rested, 16 §4.3 item 3), refresh ignores the
// cache.
func (s *API) Detail(id string, staged, fetch, refresh bool) (*Detail, error) {
	defer perftrace.Span("Detail")()
	// Cursor reads retain their own caches. Network fetches get a short-lived
	// session so an earlier fetch cannot delay the next cursor's cached detail.
	var r *app.App
	var err error
	// The Mod's status and data notes come from the problems the window already shows
	// (the rows' marks): after a list edit or a sort, reading the whole list's problems
	// again here took 1.3–1.7 s on a 5,375-copy home before the description appeared
	// (18 §2 "Sort and list edits"). Only a window that has read none yet reads them here.
	var shown *view.Needs
	if fetch || refresh {
		s.mu.Lock()
		shown = s.shownNeedsLocked()
		r, err = s.readInventorySession()
		if err == nil {
			r.WorkshopSearch = s.a.WorkshopSearch
		}
		s.mu.Unlock()
		if err == nil {
			defer r.Close()
		}
	} else {
		w := &s.detailRead
		w.mu.Lock()
		defer w.mu.Unlock()
		defer s.retainReader(w)
		s.mu.Lock()
		shown = s.shownNeedsLocked()
		if w.a == nil {
			w.a, err = s.readInventorySession()
		} else {
			s.refreshInventorySession(w.a)
		}
		r = w.a
		s.mu.Unlock()
	}
	if err != nil {
		return nil, err
	}
	st, _ := r.Loadout()
	if st == nil {
		return nil, errors.New("no list")
	}
	mod := st.Ix.ByID[id]
	if mod == nil {
		return nil, fmt.Errorf("no mod %s", id)
	}
	n := shown
	if n == nil {
		n, _ = readNeeds(r, false)
	}
	pos := st.Position(id)
	item := view.ModItem(st, mod)

	data := view.LoadWindowDetail(r, st.Ix, mod, fetch, refresh) // off the lock: may use the network
	d := &Detail{ID: id, Name: mod.DisplayName(), Authors: strings.TrimSpace(mod.Authors), Kind: view.SourceKind(mod), Pos: pos,
		Header: view.HeaderFacts(mod, pos, staged), Facts: view.Facts(mod, data), Deps: view.Deps(r, st, data), Fields: view.ModFields(r, st, mod, data),
		Show: data.Desc.Show, Note: view.DescNote(data), State: data.Desc.WorkshopState, Fetch: view.WantsFetch(data) || data.PackFetch,
		About: data.About, Workshop: data.Workshop, Page: data.Page, History: view.HistoryLine(data.Events), Updated: view.HasUpdate(data.Events), CanSeparate: st.Ix.CanSeparate(mod)}
	d.Version = data.Version
	for i := len(data.Events) - 1; i >= 0; i-- {
		if event := data.Events[i]; event.Kind == "updated" {
			d.LocalUpdated = max(0, event.ScanTime.Unix())
			break
		}
	}
	if len(data.Page) > 0 {
		d.PageTitle = view.PageTitle(data.Desc.PageFrom)
	}
	d.Suggest = view.Suggest(st.Ix, mod, data)
	d.Data = view.DataNotes(n, st, id)
	d.Status = view.RowStatus(&item, n.Status)
	switch d.Status {
	case view.StatusNone:
		d.StatusText = view.T("No problems found")
	case view.StatusUnloadable:
		d.StatusText = view.UnloadableWhy(st, mod)
	default:
		d.StatusText = view.T("Needs attention")
	}
	if ws := mod.WorkshopID(); view.IsNumber(ws) {
		d.URL = view.WorkshopURL(ws)
	}
	return d, nil
}

// Sections are the full detail's sub-sections (16 §4.2), #refs replaced by names.
func (s *API) Sections(id string) ([]view.Section, error) {
	r, err := s.detachedReader()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	defer s.free.soon()
	r.WorkspaceSnapshot()
	st, err := r.Loadout()
	if err != nil {
		return nil, err
	}
	if st.Ix.ByID[id] == nil {
		return nil, fmt.Errorf("no mod %s", id)
	}
	secs := view.Sections(r, st.Ix, st.Ix.ByID[id])
	for i := range secs {
		for j, l := range secs[i].Lines {
			secs[i].Lines[j] = view.Humanize(st, l)
		}
	}
	return secs, nil
}

// Commands need the loadout, not thousands of rendered rows and problem summaries.
func (s *API) boardState() *app.LoadoutState {
	st, _ := s.a.LoadoutSnapshot()
	return st
}

// ---- verbs (16 §3.5) ----

func (s *API) object(ids, refs []string) view.Object {
	st := s.boardState()
	o := view.Object{IDs: ids, Refs: refs}
	if st != nil {
		if len(o.Refs) == 0 {
			o = view.ObjectOf(st, ids)
		} else {
			o.What = view.Named(st, ids)
			if len(ids) == 0 && len(refs) == 1 {
				o.What = strings.TrimPrefix(refs[0], "pkg:")
			}
		}
	}
	return o
}

func (s *API) after(r *view.Result, err error) (*view.Result, error) {
	s.board = nil
	if err != nil {
		return nil, errors.New(view.Humanize(s.boardState(), err.Error()))
	}
	s.listEdits++
	s.needsAsked = false
	if r != nil {
		r.List = s.shapeLocked("edit")
		r.Problems = s.editProblemsLocked()
	}
	s.warmLooksLocked()
	return r, nil
}

// Toggle is space: enable, disable, or put back (by the column the object is in).
func (s *API) Toggle(col int, ids, refs []string) (*view.Result, error) {
	release, err := s.lockEdit()
	if err != nil {
		return nil, err
	}
	defer release()
	return s.after(view.Toggle(s.a, view.Column(col), s.object(ids, refs)))
}

// EnableCopies is the row menu's "Enable Workshop copies" / "Enable local copies" on several
// rows of Disabled (view.EnableCopies); ids are the copies the window picked.
func (s *API) EnableCopies(kind string, ids []string) (*view.Result, error) {
	release, err := s.lockEdit()
	if err != nil {
		return nil, err
	}
	defer release()
	st := s.boardState()
	if st == nil {
		return nil, errors.New("no list")
	}
	return s.after(view.EnableCopies(s.a, st, kind, ids))
}

// Stage is t: stage, or put back from staging.
func (s *API) Stage(col int, ids []string) (*view.Result, error) {
	release, err := s.lockEdit()
	if err != nil {
		return nil, err
	}
	defer release()
	return s.after(view.Stage(s.a, view.Column(col), s.object(ids, nil)))
}

// Unstage takes mods out of staging (a drop on Disabled).
func (s *API) Unstage(ids []string) (*view.Result, error) {
	release, err := s.lockEdit()
	if err != nil {
		return nil, err
	}
	defer release()
	return s.after(view.Unstage(s.a, s.object(ids, nil)))
}

// MoveBy is J / K.
func (s *API) MoveBy(ids []string, d int) (*view.Result, error) {
	release, err := s.lockEdit()
	if err != nil {
		return nil, err
	}
	defer release()
	return s.after(view.MoveBy(s.a, s.object(ids, nil), d))
}

// Place puts the mods at a 1-based place of the list without them (m, or a drop).
func (s *API) Place(col int, ids []string, at int) (*view.Result, error) {
	release, err := s.lockEdit()
	if err != nil {
		return nil, err
	}
	defer release()
	return s.after(view.Place(s.a, view.Column(col), s.object(ids, nil), at))
}

// PlaceIn is Place into a group of the list (0: none): a drop, or J K among groups (16 §2.5).
func (s *API) PlaceIn(col int, ids []string, at, group int) (*view.Result, error) {
	return s.editing(func() (*view.Result, error) {
		return view.PlaceIn(s.a, view.Column(col), s.object(ids, nil), at, group)
	})
}

// editing runs one edit of the list under the edit lock.
func (s *API) editing(f func() (*view.Result, error)) (*view.Result, error) {
	release, err := s.lockEdit()
	if err != nil {
		return nil, err
	}
	defer release()
	return s.after(f())
}

// ---- the list's groups (07 §2.6, 16 §2.5) ----

// NewGroup makes a group of the enabled rows refs names, inside the group parent (0: none).
func (s *API) NewGroup(name string, ids, refs []string, parent int) (*view.Result, error) {
	return s.editing(func() (*view.Result, error) {
		o := view.Object{}
		if len(refs) > 0 {
			o = s.object(ids, refs)
		}
		return view.NewGroup(s.a, name, o, parent)
	})
}

// PutInGroup moves enabled rows into a group; 0 takes them out of theirs.
func (s *API) PutInGroup(ids, refs []string, id int) (*view.Result, error) {
	return s.editing(func() (*view.Result, error) { return view.PutInGroup(s.a, s.object(ids, refs), id) })
}

// RenameGroup names a group.
func (s *API) RenameGroup(id int, name string) (*view.Result, error) {
	return s.editing(func() (*view.Result, error) { return view.RenameGroup(s.a, id, name) })
}

// LockGroup locks a group's order for Sort, or unlocks it.
func (s *API) LockGroup(id int, on bool) (*view.Result, error) {
	return s.editing(func() (*view.Result, error) { return view.LockGroup(s.a, id, on) })
}

// SortGroup sorts one group only.
func (s *API) SortGroup(id int) (*view.Result, error) {
	return s.editing(func() (*view.Result, error) { return view.SortGroup(s.a, id) })
}

// MoveGroup moves a group whole to a place in the list without it, into parent (0: none).
func (s *API) MoveGroup(id, at, parent int) (*view.Result, error) {
	return s.editing(func() (*view.Result, error) { return view.MoveGroup(s.a, id, at, parent) })
}

// Ungroup removes a group and keeps its Mods.
func (s *API) Ungroup(id int) (*view.Result, error) {
	return s.editing(func() (*view.Result, error) { return view.Ungroup(s.a, id) })
}

// DisableGroup disables a group's Mods.
func (s *API) DisableGroup(id int) (*view.Result, error) {
	return s.editing(func() (*view.Result, error) { return view.DisableGroup(s.a, id) })
}

// TopicGroups previews Group by topic (07 §2.7). Read-only.
func (s *API) TopicGroups() (*view.TopicView, error) {
	r, err := s.detachedReader()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	v, err := view.TopicGroups(r)
	if err == nil {
		s.topics.Store(v.Plan)
	}
	return v, err
}

// ApplyTopicGroups carries out the preview key names, as one undo step.
func (s *API) ApplyTopicGroups(key string) (*view.Result, error) {
	return s.editing(func() (*view.Result, error) {
		p := s.topics.Load()
		if p == nil || p.Key != key { // another preview came after the one shown
			return nil, errors.New(view.T(app.ErrTopicChanged.Error()))
		}
		s.topics.Store(nil)
		return view.ApplyTopicGroups(s.a, p)
	})
}

// PosOptions are the position input's choices (16 §3.6).
func (s *API) PosOptions(ids []string, text string, before bool) ([]view.PosOpt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.boardState()
	if st == nil {
		return nil, errors.New("no list")
	}
	return view.PosOptions(s.a, st, ids, text, before), nil
}

func (s *API) text(t string, err error) (string, error) {
	s.board = nil
	if err != nil {
		return "", errors.New(view.Humanize(s.boardState(), err.Error()))
	}
	s.listEdits++
	s.needsAsked = false
	if s.needsCache != nil {
		p := s.editProblemsLocked()
		go s.send("list-problems", p)
	}
	return t, nil
}

// Undo and Redo step the workspace (u, ctrl+r). Like a history jump they answer without
// the edit's problem summary, which held the edit lock and the page lock for most of the
// step (18 §2 "Editor undo"); the read that follows brings the problems (stepDone).
func (s *API) Undo() (*view.Result, error) {
	release, err := s.lockEdit()
	if err != nil {
		return nil, err
	}
	defer release()
	t, err := view.UndoRedo(s.a, false)
	return s.stepDone("undo", t, err)
}

// Redo steps the workspace forward.
func (s *API) Redo() (*view.Result, error) {
	release, err := s.lockEdit()
	if err != nil {
		return nil, err
	}
	defer release()
	t, err := view.UndoRedo(s.a, true)
	return s.stepDone("redo", t, err)
}

// stepDone ends an undo or redo: its text and the list it left, without the problem summary. The next workspace
// read computes the list's problems on its own reader, as after a history jump, and then
// starts the background refresh (refreshAfterStep).
func (s *API) stepDone(by, t string, err error) (*view.Result, error) {
	s.board = nil
	if err != nil {
		return nil, errors.New(view.Humanize(s.boardState(), err.Error()))
	}
	s.listEdits++
	s.needsAsked = false
	s.stepped = true
	return &view.Result{Text: t, List: s.shapeLocked(by)}, nil
}

// StageAll is T: every enabled mod but Core and the DLCs goes to staging (one undo step).
func (s *API) StageAll() (*view.Result, error) {
	release, err := s.lockEdit()
	if err != nil {
		return nil, err
	}
	defer release()
	return s.after(view.StageAll(s.a))
}

// RestoreAll puts everything in staging back (the palette).
func (s *API) RestoreAll() (string, error) {
	release, err := s.lockEdit()
	if err != nil {
		return "", err
	}
	defer release()
	return s.text(view.RestoreAll(s.a))
}

// Swap is x.
func (s *API) Swap(id string) (string, error) {
	release, err := s.lockEdit()
	if err != nil {
		return "", err
	}
	defer release()
	st := s.boardState()
	if st == nil {
		return "", errors.New("no list")
	}
	return s.text(view.Swap(s.a, st, id))
}

// Rotate is ] and [ in the editor: the next or previous copy of each selected Mod (GitHub
// #71), one undo step.
func (s *API) Rotate(ids []string, back bool) (*view.Result, error) {
	release, err := s.lockEdit()
	if err != nil {
		return nil, err
	}
	defer release()
	st := s.boardState()
	if st == nil {
		return nil, errors.New("no list")
	}
	r, err := view.Rotate(s.a, st, ids, back)
	if err == nil && !r.Undo {
		return r, nil // nothing changed: no new step, the board stays
	}
	return s.after(r, err)
}

// Preview is the dry run of sort, save or launch (the palette's preview…; 16 §6).
func (s *API) Preview(what string) (*view.Preview, error) {
	r, done, err := s.actionSession(false)
	if err != nil {
		return nil, err
	}
	defer done()
	launchCurrent(r, what)
	return view.DryRun(r, what)
}

// The editor makes its list current explicitly before launching it (07 §1.3).
func launchCurrent(r *app.App, what string) {
	if what == view.ListLaunch {
		r.OpenPlan, r.PlanName = 0, ""
	}
}

// Run does sort, save or launch at once (S, w, L; 16 §6). A refusal comes back in
// Outcome.Refused with the commands that resolve it. A launch with required mods missing
// asks first (Outcome.Confirm, VM run B8); RunAnyway goes on.
func (s *API) Run(what string) (*view.Outcome, error) {
	return s.run(what, true)
}

// RunAnyway is Run after the player chose to launch with required mods missing.
func (s *API) RunAnyway(what string) (*view.Outcome, error) {
	return s.run(what, false)
}

func (s *API) run(what string, ask bool) (*view.Outcome, error) {
	switch what {
	case view.ListSort, view.ListSave, view.ListLaunch:
	default:
		return nil, fmt.Errorf("no action %s", what)
	}
	run := view.Run
	if ask {
		run = view.RunAsking
	}
	if what != view.ListSort {
		return s.runListAction(what, run)
	}
	// A sort that meets a check or a scan saving its results waits for it, saying so, and
	// runs again: the save holds the database for up to 14 s on a large library (18 §2
	// "Sort and list edits"), longer than one write waits (busy_timeout, 5 s). A refused sort changed
	// nothing.
	deadline := time.Now().Add(sortBusyWait)
	for {
		o, err := s.runListAction(what, run)
		if err != nil || o == nil || !o.Busy || time.Now().After(deadline) {
			return o, err
		}
		s.send("launch-wait", map[string]any{"text": view.T("Waiting for a check or scan to finish saving…")})
		time.Sleep(sortBusyRetry)
	}
}

// How long a sort waits for another writer to finish (sortBusyWait, besides each write's
// own 5 s), and how often it tries again.
const (
	sortBusyWait  = 30 * time.Second
	sortBusyRetry = 300 * time.Millisecond
)

func (s *API) runListAction(what string, run func(*app.App, string) *view.Outcome) (*view.Outcome, error) {
	r, done, err := s.actionSession(what == view.ListLaunch)
	if err != nil {
		return nil, err
	}
	defer done()
	launchCurrent(r, what)
	featured := r.Store.Meta(view.FeaturedKey)
	s.noteAnalysisAuto(r)
	o := run(r, what)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.needs, s.board = nil, nil
	if what == view.ListSort && o.Sorted != nil {
		s.sortSnap = o.Sorted // View changes (GitHub #82)
	}
	if what == view.ListSort && o.Undo {
		s.listEdits++
		s.needsAsked = false
		// As after any edit: the declarations follow the new order at once and the rest
		// is kept until the refresh behind it (16 §8.7). Without it the redraw read the
		// whole list's problems again, the game log attributed anew for the new order, and
		// the new order appeared only after it (4.5 s on a 5,375-copy home, 18 §2 "Sort and list edits").
		if s.needsCache != nil {
			p := s.editProblemsLocked()
			go s.send("list-problems", p)
		}
	}
	// analysis.auto "save": saving or launching the list is when its files are checked
	// (16 §8.9)
	if (what == view.ListSave || what == view.ListLaunch) && len(o.Refused)+len(o.Confirm)+len(o.Moves) == 0 && s.analysisAuto() == "save" {
		s.autoAnalyzeLocked(nil, false)
	}
	// A plan launch clears the applied pack it supersedes, even if the editor is open.
	if what == view.ListLaunch && len(o.Refused)+len(o.Confirm)+len(o.Moves) == 0 &&
		strings.HasPrefix(featured, r.EnvName+"\x1f") && s.a.Store.Meta(view.FeaturedKey) == featured {
		_ = s.a.Store.SetMeta(view.FeaturedKey, "")
	}
	return o, nil
}

// LaunchDirect makes the current Game Config start the game without Steam from now on: the
// answer to a Steam launch with no Steam client (view.Outcome.Direct, 16 §2.3). The page
// then launches again.
func (s *API) LaunchDirect() error {
	release, err := s.lockEdit()
	if err != nil {
		return err
	}
	defer release()
	e, err := s.a.Env()
	if err != nil {
		return err
	}
	if _, _, err := s.a.EnvSet(e.Name, app.EnvSpec{Launch: "direct"}); err != nil {
		return err
	}
	s.needs, s.board = nil, nil
	return nil
}

// RunMoving is Run after the player agreed to move the folders in the way into the lock
// library (Outcome.Moves, 09 §3).
func (s *API) RunMoving(what string) (*view.Outcome, error) {
	switch what {
	case view.ListSave, view.ListLaunch:
	default:
		return nil, fmt.Errorf("no action %s", what)
	}
	return s.runListAction(what, view.RunMoving)
}

// ---- tags (16 §3.8) ----

// TagCandidates for the mods.
func (s *API) TagCandidates(ids []string) ([]view.TagCand, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.boardState()
	if st == nil {
		return nil, errors.New("no list")
	}
	var sel [][]string
	for _, id := range ids {
		if m := st.Ix.ByID[id]; m != nil {
			sel = append(sel, m.Tags)
		}
	}
	return view.TagCandidates(s.a, st.Ix.Env.ID, sel), nil
}

// SetTag adds a tag to the mods, or removes it.
func (s *API) SetTag(ids []string, tag string, remove bool) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.boardState()
	if st == nil {
		return "", errors.New("no list")
	}
	o := view.ObjectOf(st, ids)
	_, err := s.a.SetTags(o.Refs, []string{tag}, remove)
	msg := view.Tf("Added %s", tag)
	if remove {
		msg = view.Tf("Removed %s", tag)
	}
	return s.text(view.Tf("Tags of %s: %s", o.What, view.Fragment(msg)), err)
}

// ---- whole tags: Mod library's Tag manager (16 §2.9) ----

// TagList is every tag: pinned first, then by how many mods carry it.
func (s *API) TagList() ([]cmds.TagInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cmds.TagList(s.a)
}

// TagPreview says what merging from into into (or deleting from, into "") would change.
func (s *API) TagPreview(from []string, into string) (cmds.TagEdit, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if into == "" {
		return cmds.DeleteTags(s.a, from, true)
	}
	return cmds.MergeTags(s.a, from, into, true)
}

// RenameTag renames a tag on every mod.
func (s *API) RenameTag(from, to string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, err := cmds.RenameTag(s.a, from, to, false)
	return s.tagDone(view.Tf("Renamed tag %s to %s on %d mods", from, strings.TrimSpace(to), e.Lineages), err)
}

// MergeTags makes the tags from into on every mod.
func (s *API) MergeTags(from []string, into string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, err := cmds.MergeTags(s.a, from, into, false)
	return s.tagDone(view.Tf("Merged %s into %s", strings.Join(e.From, ", "), e.Into), err)
}

// DeleteTags removes the tags from every mod.
func (s *API) DeleteTags(tags []string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, err := cmds.DeleteTags(s.a, tags, false)
	return s.tagDone(view.Tf("Removed %s from %d mods", strings.Join(e.From, ", "), e.Lineages), err)
}

// SetTagNote sets (or with "" clears) a tag's note.
func (s *API) SetTagNote(tag, note string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := cmds.SetTagNote(s.a, tag, note)
	if strings.TrimSpace(note) == "" {
		return s.tagDone(view.Tf("Note of %s cleared", t), err)
	}
	return s.tagDone(view.Tf("Note of %s saved", t), err)
}

// SetTagColor sets (or with "" clears) a tag's colour: a preset name or #rrggbb. It marks
// the Mods whose first tag it is (16 §2.9 Tag manager).
func (s *API) SetTagColor(tag, color string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, c, err := cmds.SetTagColor(s.a, tag, color)
	if c == "" {
		return s.tagDone(view.Tf("Colour of %s cleared", t), err)
	}
	return s.tagDone(view.Tf("Colour of %s: %s", t, view.T(c)), err)
}

// SetTagOrder puts a Mod's tags (all its copies') in this order; its first tag
// marks it in the lists.
func (s *API) SetTagOrder(id string, tags []string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.boardState()
	if st == nil || st.Ix.ByID[id] == nil {
		return "", errors.New("no mod " + id)
	}
	got, err := cmds.SetModTagOrder(s.a, st.Ix.Ref(id), tags)
	return s.tagDone(view.Tf("Tags of %s: %s", st.Ix.ByID[id].DisplayName(), strings.Join(got, ", ")), err)
}

// SetTagParent puts tags under parent, or with "" on their own (07 §6.1).
func (s *API) SetTagParent(tags []string, parent string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	got, p, err := cmds.SetTagParent(s.a, tags, parent)
	if p == "" {
		return s.tagDone(view.Tf("%s is on its own", strings.Join(got, ", ")), err)
	}
	return s.tagDone(p+" › "+strings.Join(got, ", "), err)
}

// PinTag pins a tag in the tag bar and the groups, or unpins it (config tags.pinned).
func (s *API) PinTag(tag string, on bool) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	err := cmds.SetTagPinned(s.a, tag, on)
	if on {
		return s.tagDone(view.Tf("%s is kept on top", tag), err)
	}
	return s.tagDone(view.Tf("%s is no longer on top", tag), err)
}

// MoveTag puts a tag group before (or with after, after) another in the tags' order: a
// header dragged in the Disabled tags view, or J/K on it (16 §2.5).
func (s *API) MoveTag(tag, target string, after bool) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tagDone(view.Tf("%s moved", tag), cmds.MoveTag(s.a, tag, target, after))
}

// AutoTagAnswer is the player's answer to a suggested tag (07 §6.1): adopt (ref's Mod gets
// it as a tag, named arg in the player's language unless it is shown as a tag of theirs; a
// sub-tag under its top-level one, adopt-alone: on its own), adopt-all (every such Mod),
// hide or unhide (for ref's Mod), off or on (everywhere), map (shown as the player's tag
// arg; "" its own name again).
func (s *API) AutoTagAnswer(ref, id, what, arg string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	name, top := view.AutoTagText(id), view.AutoTagTop(id)
	if strings.HasSuffix(what, "-alone") {
		top = ""
	}
	switch what {
	case "adopt", "adopt-alone":
		_, tag, err := s.a.AdoptAutoTag(ref, id, arg, top)
		return s.tagDone(view.Tf("Added %s", tag), err)
	case "adopt-all", "adopt-all-alone": // every Mod it is suggested for (Tag manager); arg: its name in the player's language
		tag, n, err := s.a.AdoptAutoTagMany(nil, id, arg, top)
		return s.tagDone(view.Tf("Added %s", tag)+" · "+view.Tf("%d mods", n), err)
	case "hide", "unhide":
		_, err := s.a.HideAutoTag(ref, id, what == "hide")
		if what == "hide" {
			return s.tagDone(view.Tf("%s: no longer suggested for this Mod", name), err)
		}
		return s.tagDone(view.Tf("%s: suggested again for this Mod", name), err)
	case "off", "on":
		_, err := s.a.SetAutoTagOff(id, what == "off")
		if what == "off" {
			return s.tagDone(view.Tf("%s: no longer suggested", name), err)
		}
		return s.tagDone(view.Tf("%s: suggested again", name), err)
	case "map":
		_, err := s.a.MapAutoTag(id, arg)
		if arg == "" {
			return s.tagDone(view.Tf("%s: shown under its own name", name), err)
		}
		return s.tagDone(view.Tf("%s: same as %s", name, arg), err)
	}
	return "", errors.New("unknown answer " + what)
}

// AutoTagList is the suggested tags with how many Mods show each (the Tag manager).
func (s *API) AutoTagList() ([]view.AutoTagInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ix, err := s.a.Index()
	if err != nil {
		return nil, err
	}
	return view.AutoTagInfos(ix), nil
}

// tagDone ends a whole-tag edit: tags are player data, outside the list's undo (16 §3.8).
func (s *API) tagDone(t string, err error) (string, error) {
	s.board = nil
	if err != nil {
		return "", err
	}
	return t, nil
}

// ---- Can it run (16 §5) ----

// Needs shows stored findings and refreshes missing log findings in the background.
func (s *API) Needs() *view.Needs {
	v, _ := join(&s.flight, "Needs", func() (*view.Needs, error) { return s.needsPage(), nil })
	return v
}

// NeedsRail is Can it run's Mod updates and security coverage (view.Rail): counts read on
// each visit, apart from the cached Needs.
func (s *API) NeedsRail() *view.Rail {
	s.mu.Lock() // an automatic check reads the same open list
	defer s.mu.Unlock()
	st, err := s.a.LoadoutSnapshot()
	if err != nil {
		return &view.Rail{}
	}
	return view.BuildRail(s.a, st)
}

func (s *API) needsPage() *view.Needs {
	s.needsRead.mu.Lock()
	defer s.needsRead.mu.Unlock()
	s.mu.Lock()
	s.needsAsked = true
	if c, key := s.cachedNeedsLocked(); c != nil {
		if c.key == key {
			s.refreshNeedsLocked(c)
			st, _ := s.a.LoadoutSnapshot()
			n := view.RefreshMemory(s.a, st, c.n)
			if c.eager {
				s.autoAnalyzeLocked(n, false)
			}
			out := *n
			out.Updating = s.needsWorkLocked()
			s.mu.Unlock()
			return &out
		}
		n := *c.n
		dirs, _ := s.a.ManagedDirectories()
		db, _ := json.Marshal(dirs)
		if string(db) != c.directories {
			n = *view.RefreshDirectories(s.a, &n)
		}
		s.refreshNeedsLocked(c)
		n.Updating = s.needsWorkLocked()
		st, _ := s.a.LoadoutSnapshot()
		n = *view.RefreshMemory(s.a, st, &n)
		s.mu.Unlock()
		return &n
	}
	expected, sequence := s.inventoryKey(), s.needsSequence
	r, err := s.inventorySession(&s.needsRead)
	s.mu.Unlock()
	defer s.needsRead.release()
	if err != nil {
		return &view.Needs{Status: map[string]int{}, Error: view.ErrorText(err.Error())}
	}
	return s.initialNeeds(r, expected, sequence)
}

func (s *API) initialNeeds(r *app.App, expected string, sequence uint64) *view.Needs {
	defer s.free.soon()
	r.LazyLog, r.LogCacheOnly = false, true
	release, err := r.Store.ReadSnapshot()
	if err != nil {
		return &view.Needs{Status: map[string]int{}, Error: view.ErrorText(err.Error())}
	}
	defer release()
	ps, err := r.Problems(false, nil)
	if err != nil {
		return &view.Needs{Status: map[string]int{}, Error: view.ErrorText(err.Error())}
	}
	if ps.State == nil {
		return &view.Needs{Status: map[string]int{}, Error: "could not read list problems"}
	}
	n := view.BuildNeeds(r, ps.State, ps)
	release()

	s.mu.Lock()
	defer s.mu.Unlock()
	current, _ := s.a.LoadoutSnapshot()
	if !sameNeedsList(ps.State, current) {
		return n
	}
	if sequence != s.needsSequence {
		if c := s.needsCache[s.needsScopeLocked()]; c != nil {
			s.refreshNeedsLocked(c)
			out := *c.n
			out.Updating = s.needsWorkLocked()
			return &out
		}
	}
	// If a task committed during the read, keep the first drawing and refresh it
	// as soon as the stored findings are available.
	eager := !n.LastRunPending && s.inventoryKey() == expected
	// The cached findings use the main loadout, whose lookups outlive this read.
	saved := *ps
	saved.State = current
	if s.needsSaving != nil {
		s.needsSaving()
	}
	c := s.saveFreshNeedsLocked(&saved, n, eager)
	if s.staleSinceLocked(c, expected) {
		s.refreshNeedsLocked(c)
	}
	if c == nil {
		return n // the window's list is another one now: its own read answers for it
	}
	s.autoAnalyzeLocked(n, false)
	n.Updating = s.needsWorkLocked()
	return n
}

// ReadNewLog reads Player.log once when it is newer than the last launch and the last log
// read (app.NewLog): the game exited, or ran without RimArcho. Then Can it run's badge counts
// that run without a visit (16 §2.1; the sidebar's "Analyse this run's log" line asked for one until
// 2026-10-30). Like opening Can it run it parses the log, records it as read and lets the
// memory go again soon; it starts no analysis. It reports whether it read one.
func (s *API) ReadNewLog() bool {
	defer perftrace.Span("ReadNewLog")()
	s.logRead.mu.Lock()
	defer s.logRead.mu.Unlock()
	defer s.free.soon()
	r, err := s.logSession()
	if err == nil {
		err = s.refreshPageIndex(r)
	}
	if err != nil {
		return false
	}
	r.OpenPlan, r.PlanName = 0, ""
	st, err := r.Loadout()
	if err != nil || st == nil {
		return false
	}
	r.LazyLog, r.LogCacheOnly = false, true
	if !newLastRun(r, st) {
		path := r.ProblemLog(st)
		if path == "" {
			return false
		}
		if _, err := r.CachedLog(path); !errors.Is(err, app.ErrLogNotCached) {
			return false
		}
	}
	_, _, err = readNeedsChecked(r, true)
	return err == nil
}

// readNeeds is shared by slow page readers. The board and sidebar keep their cheap,
// cache-only path and never inherit a page's eager log parsing options.
func readNeeds(a *app.App, withLog bool) (*view.Needs, *app.LoadoutState) {
	n, st, _ := readNeedsChecked(a, withLog)
	return n, st
}

func readNeedsChecked(a *app.App, withLog bool) (*view.Needs, *app.LoadoutState, error) {
	defer perftrace.Span("Needs-read")()
	if withLog {
		a.LazyLog, a.LogCacheOnly = false, false
	}
	ps, err := a.Problems(false, nil)
	if err != nil {
		return &view.Needs{Status: map[string]int{}}, nil, err
	}
	if ps.State == nil {
		return &view.Needs{Status: map[string]int{}}, nil, errors.New("could not read list problems")
	}
	st := ps.State
	if withLog {
		pending := slices.ContainsFunc(ps.Logs, func(r *app.LogRun) bool { return r.Pending })
		if cur, _ := a.LogPaths(st); cur != "" && a.ProblemLog(st) == cur && !pending {
			a.SelectLog(st, cur)
		}
	}
	return view.BuildNeeds(a, st, ps), st, nil
}

func (s *API) needsLocked() *view.Needs {
	if c := s.pinnedNeeds; c != nil {
		s.needs = c.n
		return c.n
	}
	defer s.a.UseStoredWorkspace()()
	if c, key := s.cachedNeedsLocked(); c != nil && c.key == key {
		s.needs = c.n
		return c.n
	}
	defer perftrace.Span("Needs-compute")()
	ps, err := s.a.Problems(false, nil)
	if err != nil {
		return &view.Needs{Status: map[string]int{}, Error: view.ErrorText(err.Error())}
	}
	if ps == nil || ps.State == nil {
		return &view.Needs{Status: map[string]int{}, Error: "could not read list problems"}
	}
	n := view.BuildNeeds(s.a, ps.State, ps)
	s.saveFreshNeedsLocked(ps, n, false)
	return n
}

// DoAction runs an item's data action (view.Do); option picks a choose-disable choice.
func (s *API) DoAction(act view.Action, option int) (string, error) {
	if act.Kind == view.TaskRecovery {
		return s.startRecovery(act.Refs)
	}
	if act.Kind == view.ActSubscribe {
		return s.Subscribe(SubscriptionRequest{Kind: "workshop", URL: strings.Join(act.Refs, " "), Batch: true})
	}
	if act.Kind == view.ActOpenURL {
		if err := s.open(act.URL); err != nil {
			return "", err
		}
		return act.Done, nil
	}
	switch act.Kind {
	case view.ActMove, view.ActSort, view.ActEnable, view.ActUseInstalled, view.ActDisable, view.ActChooseDisable,
		view.ActLoadExternal, view.ActDismissConflict, view.ActKeepOutside, view.ActSwap, view.ActReplace:
		release, err := s.lockEdit()
		if err != nil {
			return "", err
		}
		defer release()
	default:
		s.mu.Lock()
		defer s.mu.Unlock()
	}
	done, err := view.Do(s.a, act, option)
	if errors.Is(err, view.ErrNothing) {
		return done, nil
	}
	return s.text(done, err)
}

// WeakRules explains the weaker order preferences keys names, one by one, with what making
// each the player's rule would cost (GitHub #82): Can it run's weaker item and the sort's
// "show which". Read-only: a trial sort per preference, nothing stored.
func (s *API) WeakRules(keys []string) (*view.WeakPanel, error) {
	r, err := s.detachedReader()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return view.WeakRules(r, keys)
}

// SortChanges is the last sort's View changes (GitHub #82): the list before it beside the
// list after it, and whether Undo can still take it back. Read-only.
func (s *API) SortChanges() (*view.OrderCompare, error) {
	s.mu.Lock()
	snap := s.sortSnap
	s.mu.Unlock()
	r, err := s.detachedReader()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return view.SortChanges(r, snap)
}

// UndoSort is View changes' Undo: it takes the last sort back when nothing changed the list
// since; otherwise it changes nothing and says why.
func (s *API) UndoSort() (*view.Result, error) {
	release, err := s.lockEdit()
	if err != nil {
		return nil, err
	}
	defer release()
	t, err := view.UndoSort(s.a, s.sortSnap)
	if err == nil {
		s.sortSnap = nil
	}
	return s.stepDone("", t, err)
}

// CompareChoices lists what Compare… can set beside the open list (GitHub #82). Read-only.
func (s *API) CompareChoices() (*view.CompareMenu, error) {
	r, err := s.detachedReader()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return view.CompareChoices(r)
}

// ClearHistory clears the open list's steps and older saved versions (GitHub #123).
func (s *API) ClearHistory() (string, error) {
	release, err := s.lockEdit()
	if err != nil {
		return "", err
	}
	defer release()
	_, _, err = s.a.ClearHistory(false)
	s.board = nil
	if err != nil {
		return "", errors.New(view.Humanize(s.boardState(), err.Error()))
	}
	s.sortSnap = nil
	return view.T("History cleared"), nil
}

// CompareOrder sets the list kind and ref name beside the open list. Read-only.
func (s *API) CompareOrder(kind string, ref int64) (*view.OrderCompare, error) {
	r, err := s.detachedReader()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return view.CompareOrder(r, kind, ref)
}

// UseOrder takes the compared list's order into the open list: one undo step, not saved. An
// undo or redo step of the open list is gone to as u and ctrl+r go: ref is the step's own row,
// so a stack changed since (another window, the CLI) refuses, never lands one off (07 §3.3).
func (s *API) UseOrder(kind string, ref int64) (*view.Result, error) {
	release, err := s.lockEdit()
	if err != nil {
		return nil, err
	}
	defer release()
	r, err := view.UseOrder(s.a, kind, ref)
	if kind == app.CompareUndo || kind == app.CompareRedo {
		text := ""
		if r != nil {
			text = r.Text
		}
		return s.stepDone("", text, err)
	}
	return s.after(r, err)
}

// ProblemDetail opens the cached decision view before an optional provider search.
func (s *API) ProblemDetail(ref string) (*view.ProblemPanel, error) {
	// The log reader is independent of editing/navigation and reuses attributed logs.
	s.logRead.mu.Lock()
	defer s.logRead.mu.Unlock()
	defer s.free.soon()
	r, err := s.logSession()
	if err != nil {
		return nil, err
	}
	r.LazyLog, r.LogCacheOnly = false, false
	ps, err := r.Problems(false, nil)
	if err != nil {
		return nil, err
	}
	return view.BuildProblemPanel(r, ps, ref)
}

// inspectable are the read-only commands an item's "see what" may run.
var inspectable = map[string]bool{"problems": true, "patches": true, "mod": true, "def": true, "harmony": true, "security": true}

// SecurityPanel is a Mod's "See what it can do" (05 §5.7, 16 §5): read-only, from the
// stored scan report.
func (s *API) SecurityPanel(ref string) (*view.SecurityPanel, error) {
	r, err := s.detachedReader()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return view.BuildSecurityPanel(r, ref)
}

// IdentityWhy is a read-only comparison requested by the player.
func (s *API) IdentityWhy(qid int64) (*view.IdentityPanel, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return view.IdentityQuestionPanel(s.a, qid)
}

// Inspect runs a read-only command an action names (view, 16 §5) and returns its text
// with names for #refs.
func (s *API) Inspect(argv []string) ([]string, error) {
	r, err := s.detachedReader()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	if len(argv) == 3 && argv[0] == "identity" && argv[1] == "why" {
		qid, err := app.ParseQuestionRef(argv[2])
		if err != nil {
			return nil, err
		}
		return view.IdentityReasons(r, qid)
	}
	// an outside change's "see the difference" (loadout diff [<v>] [<v>]), in the window's words
	if len(argv) >= 2 && len(argv) <= 4 && argv[0] == "loadout" && argv[1] == "diff" {
		from, to := "", ""
		if len(argv) > 2 {
			from = argv[2]
		}
		if len(argv) > 3 {
			to = argv[3]
		}
		return view.VersionDiff(r, from, to)
	}
	directoryCheck := len(argv) == 2 && argv[0] == "folder" && argv[1] == "check"
	if len(argv) == 0 || (!directoryCheck && !inspectable[argv[0]]) {
		return nil, fmt.Errorf("not a read-only command: %v", argv)
	}
	text, _ := cmds.Execute(r, argv)
	st, _ := r.Loadout()
	var out []string
	for _, l := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		out = append(out, view.Humanize(st, l))
	}
	return out, nil
}

// ---- changes (16 §2.9) ----

// Changes is the Updates page: the current plan's mods since it was last played, or the whole
// library; of (an instance ID) narrows it to that mod's Lineage, every change by day.
func (s *API) Changes(library bool, of string) (*modchanges.Page, error) {
	r, err := s.detachedReader()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	defer s.free.soon()
	r.WorkspaceSnapshot() // a read never waits for a test run or a launch
	st, err := r.Loadout()
	if err != nil {
		return nil, err
	}
	o := modchanges.Opts{Library: library}
	if of != "" {
		o.Of = view.LineageIDs(st.Ix, of)
		if len(o.Of) == 0 {
			return nil, errors.New(view.T("Mod not found."))
		}
		o.OfName = st.Ix.ByID[of].DisplayName()
	}
	return view.BuildChanges(r, st, o)
}

// ChangeFiles is the raw file list behind a row: the files that differ between two
// snapshots.
func (s *API) ChangeFiles(before, after int64) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return view.ChangeFiles(s.a, before, after)
}

// OpenChangeNotes opens a Workshop item's change notes (ctrl+w on Updates).
func (s *API) OpenChangeNotes(ws string) (string, error) {
	if !view.IsNumber(ws) {
		return "", errors.New(view.T("No Workshop ID: not a Workshop mod"))
	}
	if err := s.open(view.ChangeNotesURL(ws)); err != nil {
		return "", err
	}
	return view.T("Opened the change notes"), nil
}

// ---- environments, logs, scans ----

// EnvRemoval is the dry run of removing an environment (16 §2.14): the confirmation's
// title and lines. Nothing changes.
type EnvRemoval struct {
	Title string   `json:"title"`
	Lines []string `json:"lines"`
}

func (s *API) EnvRemovePreview(name string) (*EnvRemoval, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.a.EnvRemovePreview(name)
	if err != nil {
		return nil, err
	}
	return &EnvRemoval{Title: view.EnvRemovalTitle(r), Lines: view.EnvRemovalLines(r)}, nil
}

// RemoveEnv removes an environment from RimArcho's records; another one becomes current
// when it was in use. Refused while its game runs.
func (s *API) RemoveEnv(name string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.a.EnvName = ""
	_, err := s.a.EnvRemove(name)
	s.board, s.needs, s.lib = nil, nil, nil
	return s.text(view.Tf("Removed game config %s", name), err)
}

// Logs are the logs the player may choose (Player.log, Player-prev.log).
func (s *API) Logs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.boardState()
	if st == nil {
		return nil
	}
	var out []string
	cur, prev := s.a.LogPaths(st)
	for _, p := range []string{cur, prev} {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// LogPage analyses a log for the Game log tab (the newest when path is empty).
func (s *API) LogPage(path string) (*view.LogPage, error) {
	return join(&s.flight, "LogPage|"+path, func() (*view.LogPage, error) {
		for {
			p, err := s.logPageRead(path)
			if !errors.Is(err, app.ErrRefIndexBuilding) {
				return p, err
			}
			// The log needs the index a check left to the background: the page waits for it
			// here, without the log reader, which Can it run's details use too.
			for first := true; first || s.a.Refs.Busy(); first = false {
				select {
				case <-s.branchCtx.Done():
					return nil, err
				case <-time.After(200 * time.Millisecond):
				}
			}
		}
	})
}

func (s *API) logPageRead(path string) (*view.LogPage, error) {
	// Serialise log reads with each other, not with the board, navigation or textures.
	// Keeping this reader also preserves pending cross-version analysis between polls.
	s.logRead.mu.Lock()
	defer s.logRead.mu.Unlock()
	defer s.free.soon()
	r, err := s.logSession()
	if err != nil {
		return nil, err
	}
	readState, err := r.Loadout()
	if err != nil {
		return nil, err
	}
	// the running game's companion log is the tracker's: LiveMonitor below fills it
	followed := func(p string) bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.live.Companion(p) != nil
	}
	p, err := view.BuildLogPageLive(r, readState, path, nil, followed)
	view.RelateLogRows(p, s.feedbackNeeds())
	if err == nil && p.Report != nil {
		s.logShown.Store(p.Report)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err == nil && p.Path != "" {
		if current := s.boardState(); current != nil && current.Ix.Env.ID == readState.Ix.Env.ID {
			s.logLinks, s.logPath = p.Links, p.Path
			if m := view.LiveMonitor(s.a, current, &s.live, p.Path, p.Links); m != nil {
				p.Monitor, p.NoMonitor, p.AddMonitor, p.InstallMonitor = m, "", false, false
				s.monRev++
				s.monSent, p.MonitorRev = m, s.monRev
			}
		}
	}
	if err == nil && p.Monitor == nil && p.Pending == "" {
		p.FillMonitor(r, readState)
	}
	return p, err
}

// LogMonitorSince is the companion section of path as the running game writes it, for the
// log page's refresh on the live tick: what changed since the section of revision rev the
// page has, or the whole section when that cannot be said as new counts and new entries
// (16 §2.10). Nil when the game does not write path.
func (s *API) LogMonitorSince(path string, rev int) (*view.MonitorDelta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.boardState()
	if st == nil {
		return nil, errors.New("no list")
	}
	var links map[string]view.LogLink
	if strings.EqualFold(s.logPath, path) {
		links = s.logLinks
	}
	m := view.LiveMonitor(s.a, st, &s.live, path, links)
	if m == nil {
		return nil, nil
	}
	if rev == s.monRev && s.monSent != nil {
		if d, ok := view.DiffMonitor(s.monSent, m); ok {
			if !d.Same {
				s.monRev++
				s.monSent = m
			}
			d.Rev = s.monRev
			return &d, nil
		}
	}
	s.monRev++
	s.monSent = m
	return &view.MonitorDelta{Rev: s.monRev, Full: m}, nil
}

// InstallMonitor installs Archo Monitor now (the game log's install button, 16 §2.9): the
// child process the window runs once at start (checkMonitor, 19 §6).
func (s *API) InstallMonitor() (string, error) {
	home, env, exe := s.a.Home, s.a.EnvName, s.Exe
	var err error
	if exe != "" {
		_, err = app.ChildMonitorExe(exe, home, env)
	} else {
		_, err = app.ChildMonitor(home, env)
	}
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	s.board, s.needs = nil, nil
	s.mu.Unlock()
	return view.T("Archo Monitor is ready"), nil
}

// AddMonitor puts Archo Monitor after Harmony in the current plan (the log page's action;
// one undoable step).
func (s *API) AddMonitor() (string, error) {
	release, err := s.lockEdit()
	if err != nil {
		return "", err
	}
	defer release()
	return s.text(view.MonitorAdd(s.a))
}

// LogCluster is one cluster's evidence (archo log --cluster), names for #refs.
func (s *API) LogCluster(path, id string) ([]string, error) {
	if path == "" || id == "" || strings.HasPrefix(path, "-") || strings.HasPrefix(id, "-") {
		return nil, errors.New("no cluster")
	}
	s.logRead.mu.Lock()
	defer s.logRead.mu.Unlock()
	defer s.free.soon()
	r, err := s.logSession()
	if err != nil {
		return nil, err
	}
	st, err := r.Loadout()
	if err != nil {
		return nil, err
	}
	// the cluster as the page shows it: a log the game still writes is not analysed again
	// for each click (16 §2.10)
	text, ok := "", false
	if rep := s.logShown.Load(); rep != nil && strings.EqualFold(rep.Path, path) {
		text, ok = cmds.ClusterText(r, st, rep, id)
	}
	if !ok {
		text, _ = cmds.Execute(r, []string{"log", "--file", path, "--cluster", id})
	}
	var out []string
	for _, l := range view.WithoutPatternBlock(strings.Split(strings.TrimRight(text, "\n"), "\n")) {
		out = append(out, view.Humanize(st, l))
	}
	return out, nil
}

// LogPattern is the pattern card of a cluster (16 §2.10): community background shown apart
// from the evidence; nil when the cluster matches no pattern.
func (s *API) LogPattern(path, id string) *view.PatternCard {
	s.logRead.mu.Lock()
	defer s.logRead.mu.Unlock()
	defer s.free.soon()
	r, err := s.logSession()
	if err != nil {
		return nil
	}
	st, err := r.Loadout()
	if err != nil {
		return nil
	}
	if rep := s.logShown.Load(); rep != nil && strings.EqualFold(rep.Path, path) {
		return view.PatternCardIn(st, rep, id)
	}
	return view.PatternCardOf(r, st, path, id)
}

// SelectLog picks the log whose errors join Can it run.
func (s *API) SelectLog(path string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.boardState()
	if st == nil {
		return "", errors.New("no list")
	}
	s.needs = nil
	return s.text(view.T("Log read"), s.a.SelectLog(st, path))
}

// Scan rescans in a child process; the "scan" event says when it is done.
func (s *API) Scan() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.startScanLocked("")
}

// RescanIfChanged rescans, as Scan does, when a mod folder changed outside RimArcho since the
// last scan (04 §1.6): Steam finished a new subscription, another tool added or removed a
// mod. The window calls it when it starts and when it gets the focus, and its watcher when a
// Mod folder's or Steam's download record's time moved (outsidewatch.go). False: nothing
// changed, or a scan runs.
//
// A rescan the player stopped does not start again with the focus: the next change in the
// folders, R or the next window does.
func (s *API) RescanIfChanged() bool {
	s.mu.Lock()
	stopped := s.scanStopped
	s.mu.Unlock()
	return !stopped && s.rescanIfChanged("window focus")
}

// rescanIfChanged is RescanIfChanged; why is the trigger its operation-log row names.
func (s *API) rescanIfChanged(why string) bool {
	if s.a == nil || s.a.Store == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy["scan"] {
		return false
	}
	if s.uninstalling() {
		return false
	}
	if changed, err := s.a.ModFoldersChanged(); err != nil || !changed {
		return false
	}
	return s.startScanLocked(why)
}

// watchTaskRecord looks at the task record every two seconds: a row another program (the
// TUI, a CLI command) added or ended there reaches an open Background tasks page and the
// sidebar's count without the page being opened again (16 §2.16).
func (s *API) watchTaskRecord() {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-s.branchCtx.Done():
			return
		case <-t.C:
		}
		s.mu.Lock()
		gone := s.uninstalling()
		s.mu.Unlock()
		if gone {
			continue // an uninstall that failed half way leaves the window in use
		}
		if ts := s.tasks; ts != nil && ts.Outside() {
			s.tasksChanged()
		}
	}
}

// startScanLocked starts a scan. auto is the trigger of one RescanIfChanged started ("" a
// scan the player asked for): it says so when done, and runs as background work that reads
// only the Mod folders that changed (`scan --background --why <auto>`, 04 §1.6, 16 §10).
func (s *API) startScanLocked(auto string) bool {
	if s.busy["scan"] || s.uninstalling() {
		return false
	}
	s.busy["scan"] = true
	home, env := s.a.Home, s.a.EnvName
	name := s.envNameLocked()
	ctx, stop := context.WithCancel(context.Background())
	s.scanStopped = false
	task := s.beginSelf(view.TaskScan, name, func() error { stop(); return nil })
	go func() {
		defer stop()
		s.filesMu.Lock()
		var out string
		var err error
		exe := s.Exe
		if exe == "" {
			exe, _ = os.Executable()
		}
		var meter scanMeter
		// the security read of new Mods is its own background task after this one (05 §5.7):
		// the library is up to date without waiting for it, and file jobs need not either
		flags := []string{"--no-security"}
		if auto != "" {
			flags = append(flags, "--background", "--why", auto) // the player did not start it (16 §10)
		}
		child := s.ScanChild
		if child == nil {
			child = app.ChildScanContext
		}
		out, err = child(ctx, exe, home, env, func(p app.ScanProgress) {
			if frac, text := meter.step(p, name); text != "" {
				s.tasks.Update(task, func(t *app.Task) { t.Phase, t.Frac = text, frac })
			}
		}, flags...)
		s.filesMu.Unlock()
		s.mu.Lock()
		stopped := err != nil && s.tasks.StopAsked(task)
		s.busy["scan"], s.board, s.needs, s.scanStopped = false, nil, nil, stopped
		own := auto != "" && s.a.ChangedModFolders()
		s.mu.Unlock()
		ev := map[string]any{"ok": err == nil}
		if stopped {
			ev["text"], ev["stopped"] = view.T("Rescan stopped · the library is as before"), true
			s.tasks.Finish(task, app.TaskStopped, ev["text"].(string))
		} else if err != nil {
			reason := view.Humanize(nil, firstLine(out)+" "+err.Error())
			ev["error"] = failedText(view.TaskScan, name, reason)
			s.endSelf(task, errors.New(reason), "")
		} else {
			ev["text"] = view.T("Scan complete")
			if auto != "" {
				ev["text"], ev["auto"] = view.T("Mod folders changed outside RimArcho · mod library updated"), true
				if own { // archo in a terminal, or Steam carrying out a subscription made here
					ev["text"] = view.T("Mod library updated")
				}
			}
			if warning := view.ScanWarning(out); warning != "" {
				ev["text"], ev["warning"] = warning, true
				s.tasks.Finish(task, app.TaskPartial, warning)
			} else {
				s.endSelf(task, nil, ev["text"].(string))
			}
			go s.prefetchNotes()
			s.readSecurity()
		}
		s.free.soon()
		s.send("scan", ev)
	}()
	return true
}

// Analyze checks the mods' files again in a child process; "analyze" events carry the
// progress lines and the end.
//
// Check again a few seconds after a check of the same inputs ended (a held key, a burst
// of clicks) starts nothing: that result is the current one (16 §8.9).
func (s *API) Analyze() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.analyzedKey != "" && time.Since(s.analyzedAt) < analyzeAgain && s.analyzedKey == s.analysisInputsLocked() {
		return false
	}
	return s.startAnalyze()
}

// analyzeAgain: how long after a check its inputs count as just checked (Analyze).
const analyzeAgain = 5 * time.Second

// analysisInputsLocked is what a check of the open list depends on: its scope and
// app.AnalysisKey ("" without a loadout). s.mu is held.
func (s *API) analysisInputsLocked() string {
	st, _ := s.a.Loadout()
	if st == nil {
		return ""
	}
	return s.needsScopeLocked() + "|" + s.a.AnalysisKey(st, "")
}

func (s *API) startAnalyze() bool { return s.startAnalyzeOf("", false) }

// startAnalyzeOf analyses a list by name ("" the open one); background marks an automatic
// check, which runs at low priority on a few threads (app.SetAnalyzeBackground, 16 §8.9).
// s.mu is held.
func (s *API) startAnalyzeOf(list string, background bool) bool {
	if s.needsClosed || s.busy["analyze"] {
		return false
	}
	s.busy["analyze"] = true
	s.needsAsked = false
	s.a.Refs.Stop() // the check reads the same files
	run := s.a.AnalyzeRunner
	home, env, exe, plan := s.a.Home, s.a.EnvName, s.Exe, s.a.OpenPlanName()
	mm := s.a.GameVersion
	scope, _, _, _ := s.needsKeyLocked()
	inputs := ""
	if list == "" {
		inputs = s.analysisInputsLocked()
	}
	obj := env
	if s.board != nil && s.board.St != nil && s.board.St.Plan != nil {
		obj = s.board.St.Plan.Name
	}
	if list != "" {
		plan, obj = list, list
	}
	var from *app.App
	if run != nil { // read here, under s.mu: the page goes on changing s.a meanwhile
		from = s.a.AnalyzeFrom(env)
		from.PlanName = plan
		from.AnalyzeBackground = background
	}
	refs := s.a.AnalyzeFrom(env) // what the log's reference index is built for after it
	refs.PlanName = plan
	task := s.tasks.BeginOnce(view.TaskAnalyze, obj, nil) // one row, updated in place (16 §8.9)
	clock := app.NewCheckClock()                          // the slow-check prompt's wall time and phases (16 §2.14)
	// the open list's findings will change: its problems button says so while this runs
	if c, _ := s.cachedNeedsLocked(); c != nil && c.scope == scope {
		ev := s.problemsNowLocked(c.n)
		go s.send("list-problems", ev)
	}
	s.needsJobs.Add(1)
	s.needsActive.Add(1)
	go func() {
		defer s.needsJobs.Done()
		defer s.needsActive.Add(-1)
		securityLeft := false // Mods for readSecurity, once the check has ended
		progress := func(l string) {
			if _, ok := app.SecurityLeft(l); ok {
				securityLeft = true
			}
			l = view.AnalyzeProgress(strings.TrimPrefix(l, "progress: "))
			s.tasks.Update(task, func(t *app.Task) { t.Phase = l })
			s.send("analyze", map[string]any{"line": l})
		}
		var err error
		switch {
		case run != nil:
			err = run(from, progress)
		default:
			err = app.ChildAnalyzeClocked(exe, home, env, plan, mm, background, clock, s.pace, progress)
		}
		s.mu.Lock()
		clock.Lap("lock") // waiting for the window's lock
		s.busy["analyze"], s.needs = false, nil
		if err == nil && inputs != "" {
			s.analyzedKey, s.analyzedAt = inputs, time.Now()
		}
		if err != nil {
			if c, _ := s.cachedNeedsLocked(); c != nil && c.scope == scope {
				n := *c.n
				s.needsSequence++
				n.Sequence = s.needsSequence
				n.Updating = false
				n.Error = view.ErrorText(err.Error())
				c.n = &n
				go s.send("list-problems", view.ProblemsOf(&n))
			}
		}
		if err == nil {
			// before the findings are read again: they leave out a log that needs it
			s.a.Refs.Start(refs, exe, s.refsBuilt)
			if c, _ := s.cachedNeedsLocked(); c != nil {
				s.refreshNeedsLocked(c)
			}
		} else {
			s.readPendingLogLocked()
		}
		if s.analyzeAfter {
			// the list changed while this ran: one more check for it as it is now
			s.analyzeAfter = false
			s.analyzeSoonLocked(0)
		}
		readSecurity := s.securityAfterCheck || securityLeft && err == nil
		s.securityAfterCheck = false
		s.mu.Unlock()
		if readSecurity {
			s.readSecurity()
		}
		s.endSelf(task, err, view.T("Analysis done"))
		ev := map[string]any{"done": true, "ok": err == nil}
		if err != nil {
			ev["error"] = failedText(view.TaskAnalyze, obj, view.Humanize(nil, err.Error()))
		}
		s.send("analyze", ev)
		if err == nil {
			clock.Lap("ui") // the task row, the findings' refresh starting and the events
			s.offerSlowCheck(clock)
		}
	}()
	return true
}

// ---- palette and the rest ----

// settingPlaces are the settings as places, read once per opening of the search.
type settingPlaces struct {
	lang string
	list []view.PalEntry
}

// PaletteOpen reads the settings for the search that opens (16 §3.5): once per opening, not
// per letter, since the page's data takes many times a query's time. Until it returns the
// search has the last opening's.
func (s *API) PaletteOpen() {
	lang := view.Lang()
	if groups := s.Settings(); groups != nil {
		s.settingPlaces.Store(&settingPlaces{lang, view.SettingPlaces(groups)})
	}
}

// Palette ranks commands, places, mods and the other environments for a query on page (named as
// for Keys), the page's own commands first; parts are the page's places (its numbered
// areas), returned as PalPart entries whose ID is the index in parts (16 §3.5).
func (s *API) Palette(query, page string, parts []string) []view.PalEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	var settings []view.PalEntry
	if p := s.settingPlaces.Load(); p != nil && p.lang == view.Lang() {
		settings = p.list
	}
	all := view.SearchEntries(settings)
	for i, name := range parts {
		// typed, a part that is also a section is found once, as the section
		again := strings.TrimSpace(query) != "" && slices.ContainsFunc(all, func(e view.PalEntry) bool {
			return e.Kind == view.PalPlace && e.Page == page && e.ID != page && strings.HasPrefix(name, e.Name)
		})
		if name = strings.TrimSpace(name); name != "" && !again {
			all = append(all, view.PalEntry{Kind: view.PalPart, ID: strconv.Itoa(i), Name: name})
		}
	}
	cur := ""
	if s.board != nil {
		cur = s.board.EnvName
	}
	if envs := view.EnvironmentRows(s.a, ""); len(envs) > 0 {
		for _, e := range envs {
			label := view.Tf("Switch to %s", e.Name) + "  " + e.Installation
			if e.Name == cur {
				label = e.Name + "  " + e.Installation + "  " + view.T("Current")
			}
			all = append(all, view.PalEntry{Kind: view.PalEnv, ID: e.Name, Name: label, Alias: e.Name})
		}
	}
	if rows, err := view.PlanRows(s.a); err == nil {
		all = append(all, view.PlanEntries(rows)...)
	}
	if s.board != nil {
		seen := map[string]bool{}
		for _, col := range s.board.Cols {
			for _, it := range col {
				if it.ID == "" || seen[it.ID] {
					continue
				}
				seen[it.ID] = true
				all = append(all, view.PalEntry{Kind: view.PalMod, ID: it.ID, Name: it.Name, Desc: it.Package + " " + it.Author})
			}
		}
	}
	out := view.CapMods(view.PalRankPage(query, page, all), 5)
	if len(out) > 50 {
		out = out[:50]
	}
	return out
}

// ChangelogText is one version's text from the built-in CHANGELOG.md, read when its fold in
// Settings › About opens (16 §2.14); never from the network.
func (s *API) ChangelogText(version string) string { return view.ChangelogText(version) }

// OpenURL opens an http(s) link in the system browser (links in descriptions, the
// Workshop page).
func (s *API) OpenURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("not a web link: %s", raw)
	}
	return s.open(u.String())
}

// SaveRefNums writes a page's reference numbers (ctrl+\, refnums.js) to
// refnums/<prefix>.txt in the data directory, one line per number with where it sits in
// the page and its text, so "change hom22" can be looked up without opening the window.
func (s *API) SaveRefNums(prefix, text string) error {
	for _, c := range prefix {
		if c < 'a' || c > 'z' {
			return fmt.Errorf("not a page prefix: %q", prefix)
		}
	}
	if prefix == "" || len(prefix) > 8 {
		return fmt.Errorf("not a page prefix: %q", prefix)
	}
	dir := filepath.Join(s.a.Home, "refnums")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	p := filepath.Join(dir, prefix+".txt")
	if err := os.WriteFile(p+".tmp", []byte(text), 0o644); err != nil {
		return err
	}
	return os.Rename(p+".tmp", p)
}

// SearchScopeKey is the list editor's search switch, Shared | 1 | 2 (Disabled, Enabled): the lists the
// search filters (16 §2.5, GitHub #81 item 2). Window state as the column widths are, so the
// settings `archo status` and MCP list stay within 40 lines (I5).
const SearchScopeKey = "ui.gui.search"

// searchScope is the stored search switch; both (Shared) when unset or not one of the three.
func (s *API) searchScope() string {
	switch v := s.a.Store.Meta(SearchScopeKey); v {
	case "enabled", "disabled":
		return v
	}
	return "both"
}

// Setting reads a GUI setting (column widths, 16 §7).
func (s *API) Setting(key string) string {
	defer perftrace.Span("Setting")()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !strings.HasPrefix(key, "ui.gui.") {
		return ""
	}
	return s.a.Store.Meta(key)
}

// SetSetting stores a GUI setting.
func (s *API) SetSetting(key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !strings.HasPrefix(key, "ui.gui.") {
		return fmt.Errorf("not a GUI setting: %s", key)
	}
	if key == view.DisabledSortKey {
		s.board = nil // Disabled's order is built into the board (16 §2.5)
	}
	return s.a.Store.SetMeta(key, value)
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// GameConfigLists returns every global list, with the source config's current list first.
func (s *API) GameConfigLists(from string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, err := s.a.Store.EnvByName(from)
	if err != nil {
		return nil, err
	}
	if e == nil {
		return nil, fmt.Errorf("Game Config %s not found", from)
	}
	current, err := s.a.Store.CurrentPlan(e.ID)
	if err != nil {
		return nil, err
	}
	plans, err := s.a.Store.Plans()
	if err != nil {
		return nil, err
	}
	var names []string
	if current != nil {
		names = append(names, current.Name)
	}
	for _, p := range plans {
		if current == nil || p.ID != current.ID {
			names = append(names, p.Name)
		}
	}
	return names, nil
}

func (s *API) EnvGameChangePreview(name, path string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	lines, err := s.a.EnvGameChangePreview(name, path)
	if err != nil {
		return nil, err
	}
	for i, line := range lines {
		lines[i] = view.Text(line)
	}
	return lines, nil
}

// modTextNew: suggested names are off, not dismissed, and would serve the interface's
// language.
func (s *API) modTextNew() bool {
	if cmds.Setting(s.a, app.ModTextSetting) == "on" || s.a.Store.Meta("ui.gui.new.modtext") != "" {
		return false
	}
	e, err := s.a.Env()
	if err != nil {
		return false
	}
	return s.a.ModTextServes(e)
}

// RowLookSeen is the Meta key set when the player has seen the list appearance switches:
// the first-run guide's "List appearance" card, or the cross on the launch page's hint.
const RowLookSeen = "ui.gui.new.rowlook"

// rowLookNew: the list appearance switches (tag colour, cover pictures, load order numbers,
// source and type icons) came with 1.2.0; a player who upgraded never met them in the
// first-run guide. Announced while not seen, none of them changed, and a Game Config exists
// (the guide is not under way).
func (s *API) rowLookNew() bool {
	if s.a.Store.Meta(RowLookSeen) != "" {
		return false
	}
	for _, k := range []string{"ui.tagrows", "ui.thumbs", "ui.rowpos", "ui.rowicons"} {
		if s.a.Store.Meta("cfg:"+k) != "" {
			return false
		}
	}
	es, err := s.a.Store.Envs()
	return err == nil && len(es) > 0
}

// AcknowledgeAliasNotice: the player dismissed the shared-game-folder notice on the Game
// Config page ("Got it"); drawing the notice does not call it.
func (s *API) AcknowledgeAliasNotice() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.a.AcknowledgeAliasNotice()
}
