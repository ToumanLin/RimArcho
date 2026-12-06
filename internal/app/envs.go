package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// An environment selects an installation and user data root (03 §6). Installation-owned
// Data/ and Mods/ inventory is shared by its siblings. The mod folders every game shares (Workshop, SteamCMD, extra, monitor, lock
// library) are managed apart, with FolderAdd / FolderRemove (folders.go).

// Saves values (03 §2 item 5).
const (
	SavesShared = "shared" // the game's default user data folder
	SavesOwn    = "own"    // <data>/userdata/<env>, started with -savedatafolder
	SavesCustom = "custom" // a folder the player chose (--user-data)
)

// EnvSpec is what the player passes to `env add` / `env set`. Empty fields mean "keep" (set)
// or "derive" (add).
type EnvSpec struct {
	Rename  string
	Like    string
	List    string
	NewList bool
	// GameList is a user data folder whose ModsConfig.xml becomes the new config's first
	// list (Add Game Config's "the game's current list", 16 §2.15): no list is taken from
	// Like, and a new user data folder without its own ModsConfig.xml gets a copy of it.
	GameList     string
	GameRoot     string
	UserDataRoot string
	Saves        string // shared | own ("" = keep, or shared when adding without --user-data)
	Launch       string
	// WorkshopRoot, SteamCMD and Extra are the older way to name shared mod folders: each is
	// FolderAdd (kept for scripts and tests).
	WorkshopRoot string
	SteamCMD     []string
	Extra        []string
	// RemoveSources lists shared folder labels to forget (env set only; = FolderRemove).
	RemoveSources []string
	// directoryOnly relocates this game without guessing a new shared Workshop.
	deferPlan     bool   // profile import supplies its own initial plan
	id            string // the new environment's ID when the caller recorded it first (profile import)
	directoryOnly bool
}

// SourceChange reports what happened to one source.
type SourceChange struct {
	Source  *source.Source
	Action  string // added | unchanged | rebound | rebind-pending | removed
	OldRoot string
	Rebind  *source.RebindResult
}

// testFaults holds a failure injector per App for tests (envs_export_test.go): a step
// that fails stands for an interruption the next run must recover from.
var testFaults sync.Map

func testFault(a *App, step string) error {
	if f, ok := testFaults.Load(a); ok {
		return f.(func(string) error)(step)
	}
	return nil
}

// Detected runs environment detection with the app's options.
func (a *App) Detected() env.Detected { return env.Detect(a.Detect) }

func absPath(p string) (string, error) {
	if p == "" {
		return "", nil
	}
	return filepath.Abs(p)
}

func (s *EnvSpec) normalise() error {
	var err error
	if s.GameRoot, err = absPath(s.GameRoot); err != nil {
		return err
	}
	if s.UserDataRoot, err = absPath(s.UserDataRoot); err != nil {
		return err
	}
	if s.WorkshopRoot, err = absPath(s.WorkshopRoot); err != nil {
		return err
	}
	for _, l := range []*[]string{&s.SteamCMD, &s.Extra} {
		for i, p := range *l {
			if (*l)[i], err = absPath(p); err != nil {
				return err
			}
		}
	}
	switch s.Launch {
	case "", "direct", "steam":
	default:
		return fmt.Errorf("--launch must be direct or steam, not %q", s.Launch)
	}
	switch s.Saves {
	case "", SavesShared, SavesOwn:
	default:
		return fmt.Errorf("--saves must be shared or own, not %q", s.Saves)
	}
	if s.Saves != "" && s.UserDataRoot != "" {
		return fmt.Errorf("--saves and --user-data name the same thing; give one")
	}
	return nil
}

// checkRoots enforces the read-only boundary: RimArcho's own data directory must never sit
// inside a game, workshop or mod directory, since everything under those is read-only.
func (a *App) checkRoots(roots ...string) error {
	for _, r := range roots {
		if r != "" && (source.Within(a.Home, r) || source.Within(r, a.Home)) {
			return fmt.Errorf("data directory %s overlaps %s; RimArcho never writes into game or mod folders", a.Home, r)
		}
	}
	return nil
}

// OwnSavesRoot is where environments with their own saves keep them (03 §2 item 5).
func (a *App) OwnSavesRoot() string { return filepath.Join(a.Home, "userdata") }

// ownSaves is an environment's own saves folder.
func (a *App) ownSaves(name string) string { return filepath.Join(a.OwnSavesRoot(), name) }

// DefaultUserData is the game's default user data folder.
func (a *App) DefaultUserData(gameRoot ...string) string {
	if len(gameRoot) > 0 {
		return env.DefaultUserDataForGame(a.Detect, gameRoot[0])
	}
	return env.DefaultUserDataFor(a.Detect)
}

// Proton cannot translate a redirected host data folder into the game's Wine path.
func (a *App) checkProtonUserData(gameRoot, userData string) error {
	linux := a.Detect.GOOS == "linux" || a.Detect.GOOS == "" && runtime.GOOS == "linux"
	if linux && env.IsProtonGame(gameRoot) && env.PathKey(realOrAbs(userData)) != env.PathKey(realOrAbs(a.DefaultUserData(gameRoot))) {
		return fmt.Errorf("Proton games do not support own or custom saves yet; use --saves shared")
	}
	return nil
}

// Saves tells how an environment keeps its saves: shared, own or custom.
func (a *App) Saves(e *env.Environment) string {
	switch {
	case e.UserDataRoot == "" || env.PathKey(e.UserDataRoot) == env.PathKey(a.DefaultUserData(e.GameRoot)):
		return SavesShared
	case source.Within(e.UserDataRoot, a.OwnSavesRoot()):
		return SavesOwn
	}
	return SavesCustom
}

// checkUserData is checkRoots for a user data folder: RimArcho's own saves folders are
// inside its data directory on purpose.
func (a *App) checkUserData(p string) error {
	if p == "" || source.Within(p, a.OwnSavesRoot()) {
		return nil
	}
	return a.checkRoots(p)
}

// userDataFor resolves the spec's saves into a user data folder ("" keeps the current one).
func (a *App) userDataFor(name string, spec EnvSpec, adding bool) string {
	switch {
	case spec.UserDataRoot != "":
		return spec.UserDataRoot
	case spec.Saves == SavesOwn:
		return a.ownSaves(name)
	case spec.Saves == SavesShared || adding:
		return a.DefaultUserData(spec.GameRoot)
	}
	return ""
}

func nextLabel(existing []*source.Source, kind source.Kind) string {
	used := map[string]bool{}
	for _, s := range existing {
		used[s.Label] = true
	}
	base := string(kind)
	if !used[base] {
		return base
	}
	for i := 2; ; i++ {
		if l := base + strconv.Itoa(i); !used[l] {
			return l
		}
	}
}

// ValidEnvName checks an environment name.
func ValidEnvName(name string) error {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, " \t:#/\\") {
		return fmt.Errorf("Game Config name %q must be non-empty without spaces, ':', '#' or slashes", name)
	}
	return nil
}

// EnvAdd reuses an installation or creates its Data/ and Mods/ sources. The
// Workshop folder of the Steam library holding the game becomes a shared folder when there
// is none yet. The first environment becomes current.
func (a *App) EnvAdd(name string, spec EnvSpec) (*env.Environment, []SourceChange, error) {
	unlock, err := a.lockLaunch()
	if err != nil {
		return nil, nil, err
	}
	defer unlock()
	if err := ValidEnvName(name); err != nil {
		return nil, nil, err
	}
	if e, err := a.Store.EnvByName(name); err != nil {
		return nil, nil, err
	} else if e != nil {
		return nil, nil, fmt.Errorf("Game Config %q already exists (archo env set %s ...)", name, name)
	}
	like, selectedPlan, err := a.envAddListAndLike(&spec)
	if err != nil {
		return nil, nil, err
	}
	if err := spec.normalise(); err != nil {
		return nil, nil, err
	}
	if spec.GameRoot == "" {
		return nil, nil, fmt.Errorf("--game is required (or --detected)")
	}
	if !env.LooksLikeGameRoot(spec.GameRoot) {
		return nil, nil, fmt.Errorf("%s does not look like a RimWorld install (no executable or Data/Core)", spec.GameRoot)
	}
	installation := like
	if installation == nil {
		installation, err = a.envOfGame(spec.GameRoot)
	}
	if err != nil {
		return nil, nil, err
	}
	user := a.userDataFor(name, spec, true)
	if err := a.checkEnvAddRoots(spec, user); err != nil {
		return nil, nil, err
	}
	e := a.newEnvRecord(name, spec, user, installation)
	if like != nil {
		if selectedPlan, err = a.envAddFromLike(like, user, selectedPlan, spec); err != nil {
			return nil, nil, err
		}
	}
	if spec.Saves == SavesOwn {
		if err := os.MkdirAll(user, 0o755); err != nil {
			return nil, nil, err
		}
	}
	if err := seedGameList(spec.GameList, user); err != nil {
		return nil, nil, err
	}
	plansBefore, err := a.Store.Plans()
	if err != nil {
		return nil, nil, err
	}
	if err := a.Store.InsertEnv(e); err != nil {
		return nil, nil, err
	}
	changes, err := a.registerEnv(e, installation, like, selectedPlan, spec)
	if err != nil {
		// Registration is all or nothing: a failed step forgets the new environment again
		// (and the installation records it created) and the list it created. Copied
		// settings files stay; a retry never overwrites them.
		if undo := a.Store.DeleteEnv(e.ID); undo != nil {
			return nil, nil, errors.Join(err, fmt.Errorf("Game Config %s stays registered; remove it with archo env remove %s --yes: %w", name, quoteArg(name), undo))
		}
		if undo := a.forgetNewPlans(plansBefore); undo != nil {
			return nil, nil, errors.Join(err, undo)
		}
		return nil, nil, err
	}
	return e, changes, nil
}

// envAddListAndLike resolves EnvAdd's --list and --like: the list it selects (0 none) and
// the Game Config it copies, whose game folder, launch and own saves fill in the spec.
func (a *App) envAddListAndLike(spec *EnvSpec) (*env.Environment, int64, error) {
	var like *env.Environment
	var selectedPlan int64
	if (spec.List != "" || spec.GameList != "") && spec.NewList || spec.List != "" && spec.GameList != "" {
		return nil, 0, fmt.Errorf("--list and --new-list cannot be combined")
	}
	if spec.List != "" {
		p, err := a.findPlan(spec.List)
		if err != nil {
			return nil, 0, err
		}
		selectedPlan = p.ID
	}
	if spec.Like != "" {
		var err error
		like, err = a.Store.EnvByName(strings.TrimPrefix(spec.Like, "env:"))
		if err != nil {
			return nil, 0, err
		}
		if like == nil {
			return nil, 0, fmt.Errorf("no Game Config named %q (archo env list)", spec.Like)
		}
		if spec.GameRoot != "" && !samePath(spec.GameRoot, like.GameRoot) {
			return nil, 0, fmt.Errorf("--like uses %s; use the same game folder or start empty without --like", like.GameRoot)
		}
		spec.GameRoot = like.GameRoot
		if spec.Launch == "" {
			spec.Launch = like.Launch
		}
		if spec.Saves == "" && spec.UserDataRoot == "" {
			spec.Saves = SavesOwn
		}
	}
	return like, selectedPlan, nil
}

// checkEnvAddRoots checks a new Game Config's game folder, user data folder and shared
// folders.
func (a *App) checkEnvAddRoots(spec EnvSpec, user string) error {
	if err := a.checkEnvironmentRoot("", spec.GameRoot, user); err != nil {
		return err
	}
	if err := a.checkProtonUserData(spec.GameRoot, user); err != nil {
		return err
	}
	if err := a.checkRoots(spec.GameRoot, filepath.Join(spec.GameRoot, "Data"), filepath.Join(spec.GameRoot, "Mods")); err != nil {
		return err
	}
	if err := a.checkUserData(user); err != nil {
		return err
	}
	return a.checkFolderRoots(spec)
}

// newEnvRecord is the new Game Config's row, on installation's game when it has one.
func (a *App) newEnvRecord(name string, spec EnvSpec, user string, installation *env.Environment) *env.Environment {
	id := spec.id
	if id == "" {
		id = a.NewID()
	}
	e := &env.Environment{ID: id, Name: name, GameRoot: spec.GameRoot, UserDataRoot: user,
		GameVersion: env.ReadGameVersion(spec.GameRoot), Launch: spec.Launch, CreatedAt: a.Now().UTC()}
	if e.Launch == "" {
		e.Launch = "direct"
		if env.WorkshopRootFor(spec.GameRoot) != "" {
			e.Launch = "steam"
		}
	}
	if installation != nil {
		e.GameID, e.GameRoot, e.GameVersion = installation.GameID, installation.GameRoot, installation.GameVersion
	}
	return e
}

// envAddFromLike takes the --like Game Config's current list (unless another is chosen)
// and copies its settings into user. It returns the list to select.
func (a *App) envAddFromLike(like *env.Environment, user string, selectedPlan int64, spec EnvSpec) (int64, error) {
	if selectedPlan == 0 && !spec.NewList && spec.GameList == "" {
		reader := &App{Home: a.Home, Store: a.Store, Config: a.Config, Now: a.Now, Rand: a.Rand, Loc: a.Loc, Detect: a.Detect, EnvName: like.Name}
		// EnvAdd already holds the launch lock. The reader shares it instead of taking
		// a second OS lock on the same home, which would wait on this call and fail.
		a.shareLaunch(reader)
		st, err := reader.Loadout()
		if err != nil {
			return 0, err
		}
		selectedPlan = st.Plan.ID
	}
	if _, err := seedSettings(like.UserDataRoot, user, true); err != nil {
		return 0, fmt.Errorf("copy settings from %s: %w", like.Name, err)
	}
	return selectedPlan, nil
}

// forgetNewPlans deletes the lists created since before (a failed EnvAdd's first list).
func (a *App) forgetNewPlans(before []*store.Plan) error {
	had := map[int64]bool{}
	for _, p := range before {
		had[p.ID] = true
	}
	now, err := a.Store.Plans()
	if err != nil {
		return err
	}
	for _, p := range now {
		if !had[p.ID] {
			if err := a.Store.DeletePlan(p.ID); err != nil {
				return fmt.Errorf("forget list %s: %w", p.Name, err)
			}
		}
	}
	return nil
}

// registerEnv is EnvAdd's steps after the environment row exists: the installation's
// sources and shared folders, the current environment, the first plan and copied launch
// arguments.
func (a *App) registerEnv(e, installation, like *env.Environment, selectedPlan int64, spec EnvSpec) ([]SourceChange, error) {
	if err := testFault(a, "env-registered"); err != nil {
		return nil, err
	}
	if installation != nil {
		if !spec.deferPlan {
			if err := a.initializeSibling(e, like, selectedPlan, spec.NewList); err != nil {
				return nil, err
			}
			if err := testFault(a, "env-plan"); err != nil {
				return nil, err
			}
		}
		return a.foldersFromSpec(e, spec, false, false)
	}
	srcs, err := a.Store.Sources(e.GameID)
	if err != nil {
		return nil, err
	}
	var changes []SourceChange
	for _, sp := range []source.Spec{{Kind: source.Official, Root: filepath.Join(e.GameRoot, "Data")}, {Kind: source.Local, Root: filepath.Join(e.GameRoot, "Mods")}} {
		s := &source.Source{ID: a.NewID(), EnvID: e.GameID, Kind: sp.Kind, Label: nextLabel(srcs, sp.Kind), Root: sp.Root, Status: source.StatusOK}
		if !dirExists(sp.Root) {
			s.Status = source.StatusMissing
		}
		if err := a.Store.InsertSource(s); err != nil {
			return nil, err
		}
		srcs = append(srcs, s)
		changes = append(changes, SourceChange{Source: s, Action: "added"})
	}
	more, err := a.foldersFromSpec(e, spec, true, true)
	changes = append(changes, more...)
	if err != nil {
		return nil, err
	}
	if cur, _ := a.Store.CurrentEnv(); cur == nil {
		if err := a.Store.SetCurrentEnv(e.ID); err != nil {
			return nil, err
		}
	}
	if !spec.deferPlan {
		if err := a.initializeSibling(e, like, selectedPlan, spec.NewList); err != nil {
			return nil, err
		}
	}
	return changes, nil
}

// envOfGame returns the environment that uses a game folder, or nil.
func (a *App) envOfGame(game string) (*env.Environment, error) {
	es, err := a.Store.Envs()
	if err != nil {
		return nil, err
	}
	var found *env.Environment
	for _, e := range es {
		if canonicalRoot(e.GameRoot) != canonicalRoot(game) {
			continue
		}
		if found != nil && found.GameID != e.GameID {
			return nil, fmt.Errorf("multiple legacy installations use %s; add with --like <Game Config> to choose one; inventories are not merged automatically", game)
		}
		found = e
	}
	return found, nil
}

func (a *App) checkFolderRoots(spec EnvSpec) error {
	roots := append(append([]string{spec.WorkshopRoot}, spec.SteamCMD...), spec.Extra...)
	return a.checkRoots(roots...)
}

// foldersFromSpec applies the spec's shared folders (the older --workshop / --steamcmd /
// --extra flags) and, when adding a game from a Steam library while no Workshop folder is
// known, that library's Workshop folder. A game folder that is new (adding) or moved
// brings its own Workshop folder as a SteamCMD folder (adoptGameWorkshop).
func (a *App) foldersFromSpec(e *env.Environment, spec EnvSpec, adding, moved bool) ([]SourceChange, error) {
	if spec.directoryOnly {
		return nil, nil
	}
	var out []SourceChange
	add := func(kind source.Kind, root string) error {
		ch, err := a.FolderAdd(kind, root)
		if err != nil {
			return err
		}
		out = append(out, ch)
		return nil
	}
	ws := spec.WorkshopRoot
	if ws == "" && adding {
		if w := env.WorkshopRootFor(e.GameRoot); w != "" && dirExists(w) {
			if cur, err := a.workshopFolder(); err != nil {
				return out, err
			} else if cur == nil {
				ws = w
			}
		}
	}
	// A game's own Workshop folder (a SteamCMD download) is a SteamCMD folder, never the
	// Workshop folder: naming it must not move the Steam client's one.
	if ws != "" && env.PathKey(ws) == env.PathKey(env.GameWorkshopFor(e.GameRoot)) {
		spec.SteamCMD, ws = append([]string{ws}, spec.SteamCMD...), ""
	}
	if ws != "" {
		if err := add(source.Workshop, ws); err != nil {
			return out, err
		}
	}
	for _, r := range spec.SteamCMD {
		if err := add(source.SteamCMD, r); err != nil {
			return out, err
		}
	}
	for _, r := range spec.Extra {
		if err := add(source.Extra, r); err != nil {
			return out, err
		}
	}
	if adding || moved {
		ch, err := a.adoptGameWorkshop(e, true)
		if err != nil {
			return out, err
		}
		if ch != nil {
			out = append(out, *ch)
		}
	}
	return out, nil
}

// EnvSet changes an environment's game folder, saves and launch. Data/ and Mods/ are
// re-bound when a sample of the new folder matches their known instances (03 §4.2);
// otherwise the change waits for `env rebind`. The older --workshop / --steamcmd / --extra /
// --remove-source flags change the shared folders.
func (a *App) EnvSet(name string, spec EnvSpec) (*env.Environment, []SourceChange, error) {
	unlock, err := a.lockLaunch()
	if err != nil {
		return nil, nil, err
	}
	defer unlock()
	e, err := a.Store.EnvByName(name)
	if err != nil {
		return nil, nil, err
	}
	if e == nil {
		return nil, nil, fmt.Errorf("no Game Config named %q (archo env list)", name)
	}
	if spec.Rename != "" && spec.Rename != e.Name {
		if err := a.renameEnv(e, spec.Rename); err != nil {
			return nil, nil, err
		}
	}
	if err := spec.normalise(); err != nil {
		return nil, nil, err
	}
	gameChanged := spec.GameRoot != "" && canonicalRoot(spec.GameRoot) != canonicalRoot(e.GameRoot)
	reattach := false
	if gameChanged {
		if reattach, err = a.setEnvGame(e, spec.GameRoot); err != nil {
			return nil, nil, err
		}
	}
	newGame := gameChanged && !reattach && e.GameID == "" // split: an installation of its own
	if newGame {
		e.GameID = a.NewID()
	}
	if err := a.setEnvUserData(e, spec, gameChanged); err != nil {
		return nil, nil, err
	}
	if spec.Launch != "" {
		e.Launch = spec.Launch
	}
	srcs, err := a.Store.Sources(e.GameID)
	if err != nil {
		return nil, nil, err
	}
	want := map[source.Kind]string{}
	if gameChanged && !reattach {
		if want, err = a.envGameMoveRoots(e, &spec); err != nil {
			return nil, nil, err
		}
	}
	if err := a.checkFolderRoots(spec); err != nil {
		return nil, nil, err
	}
	changes, moves, err := a.envGameSourceMoves(e, srcs, want)
	if err != nil {
		return nil, nil, err
	}
	// The environment row and its game folders change together: an error leaves the
	// environment on its old game with its sources there (03 §4.2). Shared folders below
	// are separate changes.
	// A new GameID (newGame) is inserted with them.
	if err := a.Store.MoveRecords(e, moves, nil); err != nil {
		return nil, nil, err
	}
	more, err := a.foldersFromSpec(e, spec, false, gameChanged)
	changes = append(changes, more...)
	if err != nil {
		return nil, nil, err
	}
	for _, label := range spec.RemoveSources {
		ch, err := a.FolderRemove(label)
		if err != nil {
			return nil, nil, err
		}
		changes = append(changes, ch)
	}
	if a.EnvName == name {
		a.EnvName = e.Name
	}
	return e, changes, nil
}

// renameEnv gives e a new name that is valid and not taken.
func (a *App) renameEnv(e *env.Environment, rename string) error {
	if err := ValidEnvName(rename); err != nil {
		return err
	}
	other, err := a.Store.EnvByName(rename)
	if err != nil {
		return err
	}
	if other != nil {
		return fmt.Errorf("Game Config %q already exists", rename)
	}
	e.Name = rename
	return nil
}

// setEnvGame points e at another game folder; it reports whether that folder is another
// installation's, which e joins (reattach). When e leaves its siblings for a game folder
// no installation has (03 §6.2), its GameID is cleared for a new installation.
func (a *App) setEnvGame(e *env.Environment, gameRoot string) (reattach bool, err error) {
	if !env.LooksLikeGameRoot(gameRoot) {
		return false, fmt.Errorf("%s does not look like a RimWorld install (no executable or Data/Core)", gameRoot)
	}
	c, err := a.gameChange(e, gameRoot)
	if err != nil {
		return false, err
	}
	switch {
	case c.reattach != nil:
		e.GameID = c.reattach.GameID
		reattach = true
	case c.split:
		e.GameID = ""
	}
	e.GameRoot = gameRoot
	e.GameVersion = env.ReadGameVersion(gameRoot)
	return reattach, nil
}

// setEnvUserData checks and sets e's user data folder from the spec, and checks the folders
// again when the game changed.
func (a *App) setEnvUserData(e *env.Environment, spec EnvSpec, gameChanged bool) error {
	dataSpec := spec
	dataSpec.GameRoot = e.GameRoot
	if u := a.userDataFor(e.Name, dataSpec, false); u != "" {
		if err := a.checkProtonUserData(e.GameRoot, u); err != nil {
			return err
		}
		if err := a.checkUserData(u); err != nil {
			return err
		}
		if err := a.checkEnvironmentRoot(e.ID, e.GameRoot, u); err != nil {
			return err
		}
		if spec.Saves == SavesOwn {
			if err := os.MkdirAll(u, 0o755); err != nil {
				return err
			}
		}
		e.UserDataRoot = u
	}
	if gameChanged {
		if err := a.checkEnvironmentRoot(e.ID, e.GameRoot, e.UserDataRoot); err != nil {
			return err
		}
		if err := a.checkProtonUserData(e.GameRoot, e.UserDataRoot); err != nil {
			return err
		}
	}
	return nil
}

// envGameMoveRoots checks that an installation that moves does not overlap a sibling's user
// data folder and returns where its Data/ and Mods/ go. A game moved to another Steam
// library brings that library's Workshop folder into the spec.
func (a *App) envGameMoveRoots(e *env.Environment, spec *EnvSpec) (map[source.Kind]string, error) {
	es, err := a.Store.Envs()
	if err != nil {
		return nil, err
	}
	for _, o := range es {
		if o.ID != e.ID && o.GameID == e.GameID {
			g, r := canonicalRoot(e.GameRoot), canonicalRoot(o.UserDataRoot)
			if r != "" && (underDir(r, g) || underDir(g, r)) {
				return nil, fmt.Errorf("installation move overlaps Game Config %s's user data folder %s; choose a separate --game directory", o.Name, o.UserDataRoot)
			}
		}
	}
	want := map[source.Kind]string{}
	want[source.Official] = filepath.Join(e.GameRoot, "Data")
	want[source.Local] = filepath.Join(e.GameRoot, "Mods")
	if err := a.checkRoots(e.GameRoot, want[source.Official], want[source.Local]); err != nil {
		return nil, err
	}
	// The game moved to another Steam library: its Workshop folder moved with it.
	if ws := env.WorkshopRootFor(e.GameRoot); !spec.directoryOnly && ws != "" && spec.WorkshopRoot == "" && dirExists(ws) {
		spec.WorkshopRoot = ws
	}
	return want, nil
}

// envGameSourceMoves lists the moves of e's Data/ and Mods/ sources to the roots in want:
// added when missing, re-bound when a sample matches (03 §4.2).
func (a *App) envGameSourceMoves(e *env.Environment, srcs []*source.Source, want map[source.Kind]string) ([]SourceChange, []store.SourceMove, error) {
	byKind := map[source.Kind]*source.Source{}
	for _, s := range srcs {
		if s.EnvID == e.GameID && s.Status != source.StatusRetired && (s.Kind == source.Official || s.Kind == source.Local) {
			byKind[s.Kind] = s
		}
	}
	var changes []SourceChange
	var moves []store.SourceMove
	for _, kind := range []source.Kind{source.Official, source.Local} {
		root, ok := want[kind]
		if !ok {
			continue
		}
		s := byKind[kind]
		if s == nil {
			s = &source.Source{ID: a.NewID(), EnvID: e.GameID, Kind: kind, Label: nextLabel(srcs, kind), Root: root, Status: source.StatusOK}
			if !dirExists(root) {
				s.Status = source.StatusMissing
			}
			moves = append(moves, store.SourceMove{Src: s, Insert: true})
			srcs = append(srcs, s)
			changes = append(changes, SourceChange{Source: s, Action: "added"})
			continue
		}
		if env.PathKey(s.Root) == env.PathKey(root) {
			changes = append(changes, SourceChange{Source: s, Action: "unchanged"})
			continue
		}
		ch, mv, err := a.evalRebind(s, root)
		if err != nil {
			return nil, nil, err
		}
		moves = append(moves, mv)
		changes = append(changes, ch)
	}
	return changes, moves, nil
}

// EnvRemoval is what removing an environment forgets (16 §2.14), for the dry run and the
// result. Only RimArcho's records go: game files, mods and saves stay, and so do the shared
// mod folders with their mods, what the player noted on them, and the lists (shared by every game).
type EnvRemoval struct {
	Env         *env.Environment
	LastSibling bool   // removing it also forgets installation records
	Launches    int    // its launch records
	Mods        int    // instances RimArcho read from its Data/ and Mods/
	Current     bool   // it is the current environment
	Next        string // the environment that becomes current ("" none left: the guide)
}

// EnvRemovePreview is the dry run of EnvRemove: nothing changes.
func (a *App) EnvRemovePreview(name string) (*EnvRemoval, error) {
	e, err := a.Store.EnvByName(name)
	if err != nil {
		return nil, err
	}
	if e == nil {
		return nil, fmt.Errorf("no Game Config named %q (archo env list)", name)
	}
	r := &EnvRemoval{Env: e, LastSibling: true}
	db := a.Store.DB
	if err := db.QueryRow(`SELECT (SELECT count(*) FROM launch WHERE environment_id=?),
		(SELECT count(*) FROM instance WHERE game_id=? AND status='live')`, e.ID, e.GameID).Scan(&r.Launches, &r.Mods); err != nil {
		return nil, err
	}
	es, err := a.Store.Envs()
	if err != nil {
		return nil, err
	}
	for _, o := range es {
		if o.ID != e.ID && o.GameID == e.GameID {
			r.Mods = 0
			r.LastSibling = false
			r.Next = o.Name
			break
		}
	}
	if cur, _ := a.Store.CurrentEnv(); cur != nil && cur.ID == e.ID {
		r.Current = true
		envs, err := a.Store.Envs()
		if err != nil {
			return nil, err
		}
		for _, o := range envs {
			if o.ID != e.ID && r.Next == "" {
				r.Next = o.Name
				break
			}
		}
	}
	if !r.Current {
		r.Next = ""
	}
	return r, nil
}

// EnvRemove deletes one environment and the installation inventory only for its last sibling. The shared mod folders and the player's data on mods stay.
// Game and mod files are not touched. It is refused while that game runs. Removing the
// current environment makes another one current (EnvRemoval.Next), or none.
func (a *App) EnvRemove(name string) (*EnvRemoval, error) {
	r, err := a.EnvRemovePreview(name)
	if err != nil {
		return nil, err
	}
	if g := a.probe()(r.Env.GameRoot); g != nil {
		return nil, fmt.Errorf("env:%s's game is running (pid %d); close it before removing the Game Config", r.Env.Name, g.PID)
	}
	// DeleteEnv selects the next current environment (EnvRemoval.Next) in its transaction.
	if err := a.Store.DeleteEnv(r.Env.ID); err != nil {
		return nil, err
	}
	_ = a.ForgetSaveChoice(r.Env.ID) // the config is gone; a leftover choice only takes space
	return r, nil
}

// rebind evaluates moving source s to newRoot and applies it when the sample matches.
func (a *App) rebind(s *source.Source, newRoot string) (SourceChange, error) {
	ch, mv, err := a.evalRebind(s, newRoot)
	if err != nil {
		return ch, err
	}
	return ch, a.Store.MoveRecords(nil, []store.SourceMove{mv}, nil)
}

// evalRebind is rebind without the write: the source change for MoveRecords.
func (a *App) evalRebind(s *source.Source, newRoot string) (SourceChange, store.SourceMove, error) {
	old, err := a.Store.SourceSemantics(s.ID)
	if err != nil {
		return SourceChange{}, store.SourceMove{}, err
	}
	r := source.EvaluateRebind(newRoot, old, scan.SemanticOnly, scan.Similarity)
	ch := SourceChange{Source: s, OldRoot: s.Root, Rebind: &r}
	if r.Accept {
		ch.Action = "rebound"
		return ch, store.SourceMove{Src: s, Rebind: newRoot}, nil
	}
	s.Status, s.PendingRoot = source.StatusRebindPending, newRoot
	ch.Action = "rebind-pending"
	return ch, store.SourceMove{Src: s}, nil
}

// EnvRebindAmbiguous refuses `env rebind src:<label>` without --env when the label is a
// game's own source and its re-binding is not only the current Game Config's to answer:
// several installations have one waiting, or only another installation does (03 §4.2).
// Each installation is named by its Game Configs, the --env that picks it.
func (a *App) EnvRebindAmbiguous(cur *env.Environment, label string) error {
	label = strings.TrimPrefix(label, "src:")
	all, err := a.Store.AllSources()
	if err != nil {
		return err
	}
	es, err := a.Store.Envs()
	if err != nil {
		return err
	}
	var waiting []string
	mine := false
	for _, s := range all {
		if s.Label != label || s.EnvID == store.Shared || s.Status != source.StatusRebindPending {
			continue
		}
		mine = mine || s.EnvID == cur.GameID
		var names []string
		for _, e := range es {
			if e.GameID == s.EnvID {
				names = append(names, "env:"+e.Name)
			}
		}
		waiting = append(waiting, fmt.Sprintf("%s (%s → %s)", strings.Join(names, ", "), s.Root, s.PendingRoot))
	}
	fix := fmt.Sprintf("name the Game Config: archo env rebind src:%s yes|no --env <name>", label)
	switch {
	case len(waiting) > 1:
		return fmt.Errorf("src:%s waits for a re-binding in %d games: %s; %s", label, len(waiting), strings.Join(waiting, "; "), fix)
	case len(waiting) == 1 && !mine:
		return fmt.Errorf("src:%s waits for a re-binding in another game than env:%s's: %s; %s", label, cur.Name, waiting[0], fix)
	}
	return nil
}

// EnvRebind answers a pending re-binding. yes: the new root is the same source. no: the old
// source is retired (its instances become tombstones on the next scan) and a new source is
// created at the new root. The source may be the environment's or a shared folder.
func (a *App) EnvRebind(e *env.Environment, label string, yes bool) (*source.Source, *source.Source, error) {
	srcs, err := a.Store.Sources(e.GameID)
	if err != nil {
		return nil, nil, err
	}
	label = strings.TrimPrefix(label, "src:")
	var s *source.Source
	for _, x := range srcs {
		if x.Label == label {
			s = x
		}
	}
	if s == nil {
		return nil, nil, fmt.Errorf("no source src:%s in env:%s", label, e.Name)
	}
	if s.Status != source.StatusRebindPending {
		return nil, nil, fmt.Errorf("src:%s has no pending re-binding (status %s)", label, s.Status)
	}
	if yes {
		return s, nil, a.Store.RebindSource(s, s.PendingRoot)
	}
	if s.EnvID == store.Shared {
		if srcs, err = a.Store.AllSources(); err != nil {
			return nil, nil, err
		}
	}
	newRoot := s.PendingRoot
	s.Status, s.PendingRoot = source.StatusRetired, ""
	oldLabel := s.Label
	s.Label = nextLabel(srcs, source.Kind(oldLabel+"-old"))
	if err := a.Store.UpdateSource(s); err != nil {
		return nil, nil, err
	}
	n := &source.Source{ID: a.NewID(), EnvID: s.EnvID, Kind: s.Kind, Label: oldLabel, Root: newRoot, Status: source.StatusOK}
	return s, n, a.Store.InsertSource(n)
}

// EnvUse prepares missing Mods/ links before selecting the current environment.
func (a *App) EnvUse(name string) (*env.Environment, error) {
	e, err := a.PrepareEnv(name)
	if err != nil {
		return nil, err
	}
	return e, a.Store.SetCurrentEnv(e.ID)
}

// PrepareEnv prepares links and scans without selecting the game (16 §3.1).
// GUI workers select it only after checking that their request is still current.
func (a *App) PrepareEnv(name string) (*env.Environment, error) {
	e, err := a.Store.EnvByName(name)
	if err != nil {
		return nil, err
	}
	if e == nil {
		return nil, fmt.Errorf("no Game Config named %q (archo env list)", name)
	}
	cur, err := a.Store.CurrentEnv()
	if err != nil {
		return nil, err
	}
	if cur != nil && cur.GameID == e.GameID {
		return e, nil
	}
	if err := a.prepareEnvLinks(e, true); err != nil {
		return nil, err
	}
	return e, nil
}

// PrepareEnvForScan is PrepareEnv for a caller that scans the game in a child process
// right after (the guide, 16 §2.15): it makes the links but leaves the scan to that
// child, which reads the same folders and shows its progress.
func (a *App) PrepareEnvForScan(name string) (*env.Environment, error) {
	e, err := a.Store.EnvByName(name)
	if err != nil {
		return nil, err
	}
	if e == nil {
		return nil, fmt.Errorf("no Game Config named %q (archo env list)", name)
	}
	return e, a.prepareEnvLinks(e, false)
}

// seedGameList copies the game's ModsConfig.xml from the folder from into a new config's
// user data folder that has none, so its first use makes that order the first list (07
// §1.4). The same folder, or one with its own ModsConfig.xml, is left as it is.
func seedGameList(from, user string) error {
	if from == "" || user == "" || store.UserDataKey(from) == store.UserDataKey(user) {
		return nil
	}
	src, dst := env.ModsConfigPath(from), env.ModsConfigPath(user)
	if _, err := os.Stat(dst); err == nil {
		return nil
	}
	fi, err := os.Stat(src)
	if err != nil {
		return nil // nothing to copy: the first use starts from Core and the DLC
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := copyFile(src, dst, fi); err != nil && !errors.Is(err, os.ErrExist) {
		return fmt.Errorf("copy the game's ModsConfig.xml: %w", err)
	}
	return nil
}
