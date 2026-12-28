package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/ToumanLin/RimArcho/internal/deps"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// ManagedDirectory is a lightweight, live check of one configured directory.
// Status is ok, missing, changed, unavailable, unused or rebind-pending. Notes
// describe warnings only; checking directories never prevents the app opening.
type ManagedDirectory struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Label  string `json:"label"`
	Path   string `json:"path"`
	Status string `json:"status"`
	Note   string `json:"note"`
	// Configs: a game folder's Game Configs when it has several; locating it moves them all
	// (03 §6: "the confirmation names them").
	Configs []string `json:"configs,omitempty"`
}

// DirectoryNoProgram: a game folder with its data and no program, which no launch can start.
const DirectoryNoProgram = "no-program"

// ManagedDirectories reads directory metadata only. It never scans mods, creates
// directories, writes markers or changes the database. Call again after overrides
// such as LockBase have been installed; Open's check does not cache these paths.
func (a *App) ManagedDirectories() ([]ManagedDirectory, error) {
	f := a.folders()
	f.readAll()
	es, err := f.allEnvs()
	if err != nil {
		return nil, err
	}
	ss, err := f.allSources()
	if err != nil {
		return nil, err
	}
	out := a.gameDirectories(es, ss)
	shared, used := f.sharedSourceDirectories(ss, f.downloadDir(steamCMDDownloads))
	out = append(out, shared...)
	out = append(out, f.fixedDirectories(ss, used)...)
	out = append(out, f.steamCMDToolDirectory())
	for i := range out {
		if f.meta("directory.links:"+out[i].ID) != "" {
			out[i].Status, out[i].Note = "changed", "Some managed links still need updating. Set this directory again to finish the location change."
		}
	}
	return out, nil
}

// gameDirectories is each Game Config's game folder.
func (a *App) gameDirectories(es []*env.Environment, ss []*source.Source) []ManagedDirectory {
	var out []ManagedDirectory
	for _, e := range es {
		d := a.directoryState("game:"+e.ID, "game", e.Name, e.GameRoot, true)
		if d.Status == "ok" && !env.LooksLikeGameRoot(e.GameRoot) {
			d.Status, d.Note = "changed", "This directory no longer looks like a RimWorld installation. Choose its current location."
		} else if d.Status == "ok" && !env.HasProgram(e.GameRoot) {
			d.Status, d.Note = DirectoryNoProgram, "The game's program is not in this directory. Verify the game's files, or choose the game's current location."
		}
		var names []string
		for _, o := range es {
			if o.GameID == e.GameID {
				names = append(names, o.Name)
			}
		}
		if len(names) > 1 {
			d.Configs = names
		}
		for _, s := range ss {
			if s.EnvID == e.GameID && s.Status == source.StatusRebindPending {
				d.Status, d.Note = "rebind-pending", "A game folder change is waiting for confirmation. Set its current location to keep the same records."
			}
		}
		out = append(out, d)
	}
	return out
}

// sharedSourceDirectories is each shared mod folder; used records which of RimArcho's own
// folders (lock, monitor, subscriptions, SteamCMD downloads) have a source. A SteamCMD
// source inside SteamCMD's download folder (modsDir) is that folder's row, not its own.
func (f *folderFacts) sharedSourceDirectories(ss []*source.Source, modsDir string) (out []ManagedDirectory, used map[string]bool) {
	used = map[string]bool{}
	for _, s := range ss {
		if s.Status == source.StatusRetired || s.EnvID != store.Shared {
			continue
		}
		special := ""
		switch {
		case s.Label == LockLabel || f.isLockSource(s):
			special = "lock"
		case s.Label == MonitorLabel:
			special = "monitor"
		case s.Label == SubscribedLabel:
			special = SubscribedLabel
		case steamCMDDownloads.owns(s, modsDir):
			special = SteamCMDModsID
		}
		if special != "" {
			used[special] = true
			continue
		}
		if !SharedKind(s.Kind) {
			continue
		}
		d := f.a.directoryState("source:"+s.ID, string(s.Kind), s.Label, s.Root, true)
		if s.Status == source.StatusRebindPending {
			d.Status, d.Note = "rebind-pending", "A folder change is waiting for confirmation. Set its current location to keep the same records."
		}
		out = append(out, d)
	}
	return out, used
}

// fixedDirectories is RimArcho's own folders: lock and source libraries, packs, Archo
// Monitor, subscriptions, SteamCMD downloads and the save backups (12 §4.4). The two
// download folders are listed before anything is downloaded, at the folder the first
// download will use (11 §1 item 3); the save backups before the first backup.
func (f *folderFacts) fixedDirectories(ss []*source.Source, used map[string]bool) []ManagedDirectory {
	var out []ManagedDirectory
	for _, x := range []struct{ id, label, path string }{{"lock", "Lock library", f.ownDir(lockOwn)}, {"source", "Source library", f.sourceDir()}, {"packs", "Packs", f.ownDir(packsOwn)}, {"monitor", "Archo Monitor", f.ownDir(monitorOwn)}, {SubscribedLabel, "Subscriptions", f.downloadDir(subscribedDownloads)}, {SteamCMDModsID, "SteamCMD downloads", f.downloadDir(steamCMDDownloads)}, {SaveBackupsID, "Save backups", f.saveBackupDir()}} {
		// a folder set by its setting is in use: missing, it is unavailable, not "Not used yet"
		configured := x.id == "packs" && f.meta("cfg:pack.dir") != "" || x.id == SaveBackupsID && f.meta("cfg:"+saveBackupKey) != ""
		d := f.a.directoryState(x.id, x.id, x.label, x.path, used[x.id] || configured || f.meta(directoryKey(x.id)) != "")
		if x.id == "monitor" && d.Status == "missing" && f.a.monitorDirRestorable() {
			// RimArcho's own cache, deleted: made again at the next Monitor check, never a
			// folder to locate (19 §6, VM 2026-12-06 V3 bug 3)
			d.Status, d.Note = "unused", "RimArcho makes this folder again and puts Archo Monitor back in it."
		}
		for _, s := range ss {
			if s.Status == source.StatusRetired {
				continue
			}
			if labelledDirectorySource(x.id, s) && env.PathKey(s.Root) != env.PathKey(x.path) {
				d.Status, d.Note = "changed", "The configured location differs from the registered source. Set the current location to keep the same records."
			}
			if (labelledDirectorySource(x.id, s) || x.id == "lock" && f.isLockSource(s)) && s.Status == source.StatusRebindPending {
				d.Status, d.Note = "rebind-pending", "A folder change is waiting for confirmation. Set its current location to keep the same records."
			}
		}
		out = append(out, d)
	}
	return out
}

// labelledDirectorySource reports whether s is, by its label, the source of RimArcho's own
// folder id (lock, monitor, subscriptions).
func labelledDirectorySource(id string, s *source.Source) bool {
	return id == "lock" && s.Label == LockLabel || id == "monitor" && s.Label == MonitorLabel || id == SubscribedLabel && s.Label == SubscribedLabel
}

// steamCMDToolDirectory is the folder SteamCMD is installed in.
func (f *folderFacts) steamCMDToolDirectory() ManagedDirectory {
	// A copy removed from the folder RimArcho moved it to leaves that folder unused, like
	// the default one; a path set by hand stays in use.
	used := f.meta("cfg:steamcmd.path") != "" && !f.a.steamCMDMoved() || f.meta(directoryKey("steamcmd-tool")) != ""
	tool := f.a.directoryState("steamcmd-tool", "tool", "SteamCMD", f.steamCMDDir(), used)
	if tool.Status == "ok" && steamCMDIn(tool.Path) == "" {
		tool.Status, tool.Note = "unused", "SteamCMD has not been installed in this directory yet."
		if used {
			tool.Status, tool.Note = "changed", "The SteamCMD program is missing from this directory. Choose its current location."
		}
	}
	return tool
}

// steamCMDMovedKey records the folder RimArcho moved its own SteamCMD to on the directories
// page (17 §2.1). It is written only by a move RimArcho performed, and only when the folder
// was RimArcho's own before (the default one, or one moved earlier); never for a located
// folder or a path set by hand.
const steamCMDMovedKey = "directory.own:steamcmd-tool"

// steamCMDMoved: steamcmd.path points into the folder RimArcho moved its own SteamCMD to.
func (a *App) steamCMDMoved() bool {
	p, m := a.Store.Meta("cfg:steamcmd.path"), a.Store.Meta(steamCMDMovedKey)
	return p != "" && m != "" && env.PathKey(filepath.Dir(p)) == env.PathKey(m)
}

func steamCMDIn(path string) string {
	return deps.SteamCMDIn(path)
}

func directoryKey(id string) string { return "directory.used:" + id }

func (a *App) directoryState(id, kind, label, path string, used bool) ManagedDirectory {
	d := ManagedDirectory{ID: id, Kind: kind, Label: label, Path: path, Status: "ok"}
	st, err := os.Stat(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		d.Status, d.Note = "missing", "This directory is missing. Choose its current location if it was moved."
		if !used {
			d.Status, d.Note = "unused", "This directory has not been used yet. It will be created when needed."
		}
	case err != nil:
		d.Status, d.Note = "unavailable", "This directory cannot be accessed. Check the drive and access permissions."
	case !st.IsDir():
		d.Status, d.Note = "changed", "This path is no longer a directory. Choose its current location."
	}
	return d
}

func directoryPath(path string) (string, error) {
	path = strings.Trim(strings.TrimSpace(path), `"'`)
	if path == "" {
		return "", fmt.Errorf("no directory given")
	}
	return filepath.Abs(path)
}

// directoryReal resolves existing ancestors too, so a missing destination below
// a junction cannot bypass overlap checks.
func directoryReal(path string) string {
	if p, err := source.RealPath(path); err == nil {
		return p
	}
	parent := filepath.Dir(path)
	if parent == path {
		return path
	}
	return filepath.Join(directoryReal(parent), filepath.Base(path))
}

func directoriesOverlap(a, b string) bool {
	a, b = directoryReal(a), directoryReal(b)
	return source.Within(a, b) || source.Within(b, a)
}

func (a *App) managedDirectory(id string) (*ManagedDirectory, error) {
	ds, err := a.ManagedDirectories()
	if err != nil {
		return nil, err
	}
	for _, d := range ds {
		if d.ID == id {
			return &d, nil
		}
	}
	return nil, fmt.Errorf("unknown managed directory %q", id)
}

func (a *App) validateDirectory(d *ManagedDirectory, path string) error {
	if d.ID == "packs" || d.ID == "source" {
		// Homes from before 1.1 keep these as their own child of Home (store schema 42).
		if directoriesOverlap(path, a.Home) && env.PathKey(path) != env.PathKey(filepath.Join(a.Home, d.ID)) {
			return fmt.Errorf("the %s directory overlaps the data directory", d.ID)
		}
	} else if d.ID == SaveBackupsID {
		// In the data directory only at its default place, <data>/backups/saves.
		if directoriesOverlap(path, a.Home) && env.PathKey(path) != env.PathKey(a.defaultSaveBackupDir()) {
			return fmt.Errorf("the save backups directory overlaps the data directory")
		}
	} else if directoriesOverlap(path, a.Home) {
		return fmt.Errorf("the directory overlaps the data directory")
	}
	ds, err := a.ManagedDirectories()
	if err != nil {
		return err
	}
	for _, other := range ds {
		if other.ID == d.ID {
			continue
		}
		// A SteamCMD game's own workshop is allowed to travel with its game.
		if (d.Kind == "game" || d.ID == "steamcmd-tool") && source.Within(other.Path, d.Path) {
			continue
		}
		if directoriesOverlap(path, other.Path) {
			return fmt.Errorf("the directory overlaps %s (%s)", other.Label, other.Path)
		}
	}
	ss, err := a.Store.AllSources()
	if err != nil {
		return err
	}
	for _, s := range ss {
		if s.Status == source.StatusRetired || "source:"+s.ID == d.ID {
			continue
		}
		if (d.ID == "lock" && (s.Label == LockLabel || a.IsLockSource(s))) || (d.ID == "monitor" && s.Label == MonitorLabel) || (d.ID == SubscribedLabel && s.Label == SubscribedLabel) || (d.ID == SteamCMDModsID && steamCMDDownloads.owns(s, d.Path)) {
			continue
		}
		if d.Kind == "game" {
			if e, err := a.Store.EnvByID(strings.TrimPrefix(d.ID, "game:")); err != nil {
				return err
			} else if e != nil && s.EnvID == e.GameID {
				continue
			}
		}
		if (d.Kind == "game" || d.ID == "steamcmd-tool") && source.Within(s.Root, d.Path) {
			continue
		}
		if directoriesOverlap(path, s.Root) {
			return fmt.Errorf("the directory overlaps src:%s (%s)", s.Label, s.Root)
		}
	}
	return nil
}

// SetDirectory accepts the player's explicit identification of a moved directory.
// It keeps source and instance IDs even when content has changed, and clears any
// pending sample-based rebind. The target must already exist; nothing is created.
func (a *App) SetDirectory(id, path string) error {
	if id == "source" {
		release, err := a.sourceAccess(context.Background(), true, false)
		if err != nil {
			return err
		}
		defer release()
	}
	d, err := a.managedDirectory(id)
	if err != nil {
		return err
	}
	path, err = directoryPath(path)
	if err != nil {
		return err
	}
	if st, err := os.Stat(path); err != nil {
		return fmt.Errorf("directory %s: %w", path, err)
	} else if !st.IsDir() {
		return fmt.Errorf("%s is not a directory", path)
	}
	if d.Kind == "game" {
		if name, err := a.AnotherGameFolder(id, path); err != nil {
			return err
		} else if name != "" {
			return fmt.Errorf("%s is another game, not this game folder moved; to start Game Config %s with it, change its game folder (archo env set %s --game %s)", path, name, quoteName(name), quoteName(path))
		}
	}
	if err := a.validateDirectory(d, path); err != nil {
		return err
	}
	es, err := a.Store.Envs()
	if err != nil {
		return err
	}
	for _, e := range es {
		if g := a.probe()(e.GameRoot); g != nil {
			return fmt.Errorf("a game is running (pid %d); close it before changing directories", g.PID)
		}
	}
	if d.Kind == "game" {
		if g := a.probe()(path); g != nil {
			return fmt.Errorf("the game at the new location is running (pid %d); close it before changing directories", g.PID)
		}
	}
	return a.setDirectory(d, path)
}

// AnotherGameFolder is the name of the Game Config whose game folder is directory id when
// path, chosen as that folder's current location, is another game rather than the same one
// moved (#62): the old folder still holds a game, or another installation's Game Config uses
// path. Locating keeps every record as the same game's (03 §4.2); another game is the Game
// Config's change of game folder (env set --game, 03 §6.2), which the window confirms with
// what it does. "" when path is the folder's current location or id is not a game folder.
func (a *App) AnotherGameFolder(id, path string) (string, error) {
	if !strings.HasPrefix(id, "game:") {
		return "", nil
	}
	path, err := directoryPath(path)
	if err != nil {
		return "", err
	}
	e, err := a.Store.EnvByID(strings.TrimPrefix(id, "game:"))
	if err != nil || e == nil {
		return "", err
	}
	if canonicalRoot(path) == canonicalRoot(e.GameRoot) || !env.LooksLikeGameRoot(path) {
		return "", nil
	}
	if env.LooksLikeGameRoot(e.GameRoot) {
		return e.Name, nil
	}
	if o, err := a.envOfGame(path); err != nil {
		return "", err
	} else if o != nil && o.GameID != e.GameID {
		return e.Name, nil
	}
	return "", nil
}

func (a *App) setDirectory(d *ManagedDirectory, path string) error {
	p, err := a.PlanIncomingLinks(d.Path, path)
	if err != nil {
		return err
	}
	p.Directory = d.ID
	if err := a.beginLinkLifecycle(p); err != nil {
		return err
	}
	if err := a.setDirectoryRecords(d, path, false); err != nil {
		return a.abortLinkLifecycle(p, err)
	}
	return a.finishLinkLifecycle(p)
}

// setDirectoryRecords points every record of directory d at path in one transaction (the
// environment row for a game, its sources, the folder settings), so an error leaves them
// all at the old path. movedHere: RimArcho itself moved the folder to path (MoveDirectory),
// not the player naming its current location.
func (a *App) setDirectoryRecords(d *ManagedDirectory, path string, movedHere bool) error {
	if d.ID == "steamcmd-tool" && steamCMDIn(path) == "" {
		return fmt.Errorf("%s contains no SteamCMD program", path)
	}
	ss, err := a.Store.AllSources()
	if err != nil {
		return err
	}
	var e *env.Environment
	var moves []store.SourceMove
	meta := map[string]string{}
	if d.Kind == "game" {
		if e, moves, err = a.gameDirectoryMoves(d, path, ss); err != nil {
			return err
		}
	} else {
		moves = a.directorySourceMoves(d, path, ss, meta, movedHere)
	}
	meta[directoryKey(d.ID)] = path
	// The marker of a move earlier versions left half done (shown as "changed") goes.
	meta["directory.links:"+d.ID] = ""
	if err := a.Store.MoveRecords(e, moves, meta); err != nil {
		return err
	}
	a.ixCache, a.stCache, a.prCache = nil, nil, nil
	a.linkInst.Store(nil)
	forgetLinks(a.Store)
	return nil
}

// gameDirectoryMoves checks a game folder's new path and lists the source moves: its Data/
// and Mods/ (added when missing) and the sources inside the old folder. It returns the
// Game Config with its new path.
func (a *App) gameDirectoryMoves(d *ManagedDirectory, path string, ss []*source.Source) (*env.Environment, []store.SourceMove, error) {
	e, err := a.Store.EnvByID(strings.TrimPrefix(d.ID, "game:"))
	if err != nil {
		return nil, nil, err
	} else if e == nil {
		return nil, nil, fmt.Errorf("no Game Config for %s", d.ID)
	}
	if !env.LooksLikeGameRoot(path) {
		return nil, nil, fmt.Errorf("%s does not look like a RimWorld installation", path)
	}
	if o, err := a.envOfGame(path); err != nil {
		return nil, nil, err
	} else if o != nil && o.ID != e.ID {
		return nil, nil, fmt.Errorf("Game Config %s already uses %s; one Game Config per game folder", o.Name, path)
	}
	if err := a.checkRoots(path, env.DataDir(path), env.ModsDir(path)); err != nil {
		return nil, nil, err
	}
	e.GameRoot, e.GameVersion = path, env.ReadGameVersion(path)
	var moves []store.SourceMove
	have := map[source.Kind]bool{}
	for _, s := range ss {
		if s.Status == source.StatusRetired {
			continue
		}
		root := ""
		if s.EnvID == e.GameID && (s.Kind == source.Official || s.Kind == source.Local) {
			root = map[source.Kind]string{source.Official: env.DataDir(path), source.Local: env.ModsDir(path)}[s.Kind]
			have[s.Kind] = true
		}
		if root == "" && source.Within(s.Root, d.Path) {
			rel, _ := filepath.Rel(d.Path, s.Root)
			root = filepath.Join(path, rel)
		}
		if root != "" {
			moves = append(moves, store.SourceMove{Src: s, Rebind: root})
		}
	}
	for kind, dir := range map[source.Kind]string{source.Official: env.DataDir(path), source.Local: env.ModsDir(path)} {
		if !have[kind] {
			s := &source.Source{ID: a.NewID(), EnvID: e.GameID, Kind: kind, Label: nextLabel(ss, kind), Root: dir, Status: source.StatusOK}
			moves = append(moves, store.SourceMove{Src: s, Insert: true})
			ss = append(ss, s)
		}
	}
	return e, moves, nil
}

// directorySourceMoves lists the source moves of a folder other than a game's, and puts the
// folder settings that change into meta.
func (a *App) directorySourceMoves(d *ManagedDirectory, path string, ss []*source.Source, meta map[string]string, movedHere bool) []store.SourceMove {
	var moves []store.SourceMove
	for _, s := range ss {
		if s.Status == source.StatusRetired {
			continue
		}
		match := "source:"+s.ID == d.ID || d.ID == "lock" && (s.Label == LockLabel || a.IsLockSource(s)) || d.ID == "monitor" && s.Label == MonitorLabel || d.ID == SubscribedLabel && s.Label == SubscribedLabel || d.ID == "steamcmd-tool" && source.Within(s.Root, d.Path) || d.ID == SteamCMDModsID && steamCMDDownloads.owns(s, d.Path)
		if !match {
			continue
		}
		root := path
		if (d.ID == "lock" && s.Label != LockLabel || d.ID == "steamcmd-tool" || d.ID == SteamCMDModsID) && source.Within(s.Root, d.Path) {
			rel, _ := filepath.Rel(d.Path, s.Root)
			root = filepath.Join(path, rel)
		}
		moves = append(moves, store.SourceMove{Src: s, Rebind: root})
	}
	if d.ID == "steamcmd-tool" {
		// The folder stays RimArcho's own only when RimArcho moved it here itself and it was
		// its own before (the default folder or one moved earlier). A folder the player names
		// as the current location may be any SteamCMD (a tools folder, another manager's):
		// it is external, like a SteamCMD chosen by hand, wherever that goes later.
		meta[steamCMDMovedKey] = ""
		own := a.Store.Meta("cfg:steamcmd.path") == "" || a.steamCMDMoved()
		if movedHere && own {
			meta[steamCMDMovedKey] = path
		}
		meta["cfg:steamcmd.path"] = steamCMDIn(path)
		// RimArcho's own copy back in its default folder is as before anything was moved: no
		// path, no record (17 §2.1). A SteamCMD the player chose by hand stays external there.
		if own && env.PathKey(path) == env.PathKey(a.defaultSteamCMDDir()) {
			meta[steamCMDMovedKey], meta["cfg:steamcmd.path"] = "", ""
		}
	}
	key := map[string]string{"lock": "lock.dir", "source": "source.dir", "packs": "pack.dir", "monitor": "monitor.dir", SubscribedLabel: subscribedDownloads.key, SteamCMDModsID: steamCMDDownloads.key, SaveBackupsID: saveBackupKey}[d.ID]
	if key != "" {
		meta["cfg:"+key] = path
	}
	if d.ID == SaveBackupsID && env.PathKey(path) == env.PathKey(a.defaultSaveBackupDir()) {
		meta["cfg:"+key] = "" // back at its default place: as before anything was moved
	}
	return moves
}

// PlanDirectoryMove previews the common incoming-link plan without writing files.
func (a *App) PlanDirectoryMove(id, path string) (*LinkLifecyclePlan, error) {
	if id == LocalRootID {
		path, err := directoryPath(path)
		if err != nil {
			return nil, err
		}
		p, _, err := a.planLocalMove(path)
		return p, err
	}
	d, err := a.managedDirectory(id)
	if err != nil {
		return nil, err
	}
	path, err = directoryPath(path)
	if err != nil {
		return nil, err
	}
	if env.PathKey(path) == env.PathKey(d.Path) {
		return nil, ErrMoveInPlace
	}
	if source.IsLink(d.Path) {
		return nil, errors.New(ErrMoveOldIsLink)
	}
	if directoriesOverlap(d.Path, path) {
		return nil, errors.New(ErrMoveOverlap)
	}
	if _, err := moveDestination(path); err != nil {
		return nil, err
	}
	if err := a.validateDirectory(d, path); err != nil {
		return nil, err
	}
	p, err := a.PlanIncomingLinks(d.Path, path)
	if err == nil {
		p.Directory = d.ID
	}
	return p, err
}

// MoveDirectory detaches incoming links before a rename or checked copy/recycle,
// updates the records, then recreates entries at their new locations.
func (a *App) MoveDirectory(id, path string) (copied bool, err error) {
	if id == LocalRootID {
		path, err := directoryPath(path)
		if err != nil {
			return false, err
		}
		return a.moveLocalRoot(path)
	}
	if id == "source" {
		release, err := a.sourceAccess(context.Background(), true, false)
		if err != nil {
			return false, err
		}
		defer release()
	}
	d, err := a.managedDirectory(id)
	if err != nil {
		return false, err
	}
	path, err = directoryPath(path)
	if err != nil {
		return false, err
	}
	if env.PathKey(path) == env.PathKey(d.Path) {
		return false, ErrMoveInPlace
	}
	if d.ID == SaveBackupsID && env.PathKey(path) == env.PathKey(a.defaultSaveBackupDir()) {
		// back to <data>/backups/saves: <data>/backups is RimArcho's, made when missing
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return false, err
		}
	}
	if unmade(d) {
		return false, a.moveUnusedDirectory(d, path)
	}
	empty, err := a.checkMove(d, path)
	if err != nil {
		return false, err
	}
	same := a.SameVolume
	if same == nil {
		same = source.SameVolume
	}
	copied = !same(d.Path, path)
	links, err := a.PlanIncomingLinks(d.Path, path)
	if err != nil {
		return false, err
	}
	links.Directory = d.ID
	if err := a.beginLinkLifecycle(links); err != nil {
		return false, err
	}
	if empty {
		// The empty folder the player chose is replaced by the moved one; a move that
		// fails puts it back.
		perm := os.FileMode(0o755)
		if st, err := os.Stat(path); err == nil {
			perm = st.Mode().Perm()
		}
		if err := os.Remove(path); err != nil {
			return false, a.abortLinkLifecycle(links, err)
		}
		defer func() {
			if _, e := os.Lstat(path); err != nil && errors.Is(e, os.ErrNotExist) {
				if e := os.Mkdir(path, perm); e != nil {
					err = errors.Join(err, fmt.Errorf("the empty folder %s could not be put back: %w", path, e))
				}
			}
		}()
	}
	if copied {
		err = copyChecked(d.Path, path)
		if err != nil {
			return false, a.abortLinkLifecycle(links, fmt.Errorf("could not copy the directory: %w; move it manually, then set its new location (archo folder set)", err))
		}
	} else if err := os.Rename(d.Path, path); err != nil {
		// Bind mounts can share st_dev and still reject rename.
		if !errors.Is(err, syscall.EXDEV) {
			return false, a.abortLinkLifecycle(links, fmt.Errorf("could not safely rename the directory: %w; move it manually, then set its new location (archo folder set)", err))
		}
		copied = true
		if err := copyChecked(d.Path, path); err != nil {
			return false, a.abortLinkLifecycle(links, err)
		}
	}
	if err := a.setDirectoryRecords(d, path, true); err != nil {
		// The records stayed at the old path: the directory goes back there, so the
		// links are reattached to it. A copy's original was never touched.
		var back error
		if copied {
			back = removeTree(path)
		} else {
			back = os.Rename(path, d.Path)
		}
		if back != nil {
			return copied, a.abortLinkLifecycle(links, fmt.Errorf("the directory was moved to %s, but updating records failed (%v) and it could not go back (%v); set this location to finish (archo folder set)", path, err, back))
		}
		return false, a.abortLinkLifecycle(links, fmt.Errorf("updating records failed, so the directory stays at %s: %w", d.Path, err))
	}
	// The original of a copy goes only now that RimArcho uses the copy.
	var trashErr error
	if copied {
		trashErr = a.trash(d.Path)
	}
	if err := a.finishLinkLifecycle(links); err != nil {
		return copied, err
	}
	if trashErr != nil {
		return copied, fmt.Errorf("the directory was copied to %s and RimArcho uses it there, but the original could not go to the recycle bin: %v (remove %s yourself)", path, trashErr, d.Path)
	}
	return copied, nil
}

// checkMove checks a move of d, which exists, to path before anything is written; empty:
// path is an empty folder the move replaces (moveDestination).
func (a *App) checkMove(d *ManagedDirectory, path string) (empty bool, err error) {
	if st, err := os.Stat(d.Path); err != nil {
		return false, fmt.Errorf("old directory: %w; move it manually, then set its new location (archo folder set)", err)
	} else if !st.IsDir() {
		return false, fmt.Errorf("old path is not a directory")
	}
	if source.IsLink(d.Path) {
		return false, errors.New(ErrMoveOldIsLink)
	}
	if directoriesOverlap(d.Path, path) {
		return false, errors.New(ErrMoveOverlap)
	}
	if empty, err = moveDestination(path); err != nil {
		return false, err
	}
	if !dirExists(filepath.Dir(path)) {
		return false, fmt.Errorf("destination parent directory must exist")
	}
	if err := a.validateDirectory(d, path); err != nil {
		return false, err
	}
	es, err := a.Store.Envs()
	if err != nil {
		return false, err
	}
	for _, e := range es {
		if g := a.probe()(e.GameRoot); g != nil {
			return false, fmt.Errorf("a game is running (pid %d); close it before moving directories", g.PID)
		}
	}
	if d.Kind == "game" && !env.LooksLikeGameRoot(d.Path) {
		return false, fmt.Errorf("the old directory does not look like a RimWorld installation")
	}
	if d.ID == "steamcmd-tool" && steamCMDIn(d.Path) == "" {
		return false, fmt.Errorf("the old directory contains no SteamCMD program")
	}
	return empty, nil
}

// moveUnusedDirectory moves a folder RimArcho has not used yet (such as the SteamCMD
// download folder before the first download): there is nothing to carry, so the new folder
// is created and recorded, as folder set would.
// unmade: a folder RimArcho has not made yet (nothing used it): a move only sets its place
// and makes it there.
func unmade(d *ManagedDirectory) bool {
	_, err := os.Lstat(d.Path)
	return errors.Is(err, os.ErrNotExist) && d.Status == "unused" && d.Kind != "game" && d.ID != "steamcmd-tool"
}

// DirectoryUnmade says whether MoveDirectory(id, …) would only set the place of a folder
// that was never made (archo folder move says so instead of "renamed").
func (a *App) DirectoryUnmade(id string) bool {
	if id == LocalRootID {
		return false
	}
	d, err := a.managedDirectory(id)
	return err == nil && unmade(d)
}

func (a *App) moveUnusedDirectory(d *ManagedDirectory, path string) error {
	if directoriesOverlap(d.Path, path) {
		return errors.New(ErrMoveOverlap)
	}
	empty, err := moveDestination(path)
	if err != nil {
		return err
	}
	if !dirExists(filepath.Dir(path)) {
		return fmt.Errorf("destination parent directory must exist")
	}
	if err := a.validateDirectory(d, path); err != nil {
		return err
	}
	if empty {
		return a.setDirectoryRecords(d, path, true)
	}
	if err := os.Mkdir(path, 0o755); err != nil {
		return err
	}
	if err := a.setDirectoryRecords(d, path, true); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}

// moveDestination checks the folder a directory is moved to: free (empty false), or an
// empty folder that is not a link, which the move replaces (empty true). Anything else
// there is refused. os.Remove later removes only an empty folder, so a folder that could
// not be listed (emptyDir) is never lost.
func moveDestination(path string) (empty bool, err error) {
	st, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, fmt.Errorf("destination %s is inaccessible: %w", path, err)
	}
	if !st.IsDir() || source.IsLink(path) || !emptyDir(path) {
		return false, fmt.Errorf("destination %s is occupied", path)
	}
	return true, nil
}

// DirectoryMoveTarget is where "move to…" puts directory id when the player chose the
// folder chosen (16 §2.14): where it is already when chosen is the directory itself or the
// folder that holds it (nothing to move, ErrMoveInPlace), that folder itself when it is empty, since the player made it
// for this, else a folder of the directory's name inside it (RimArcho's own folders: their
// default name, ownDirectoryNames). A drive's root or a mount point, or an
// empty folder the directory may not be (RimArcho's local folder holding its other
// folders' places, the data directory), is never the directory itself.
func (a *App) DirectoryMoveTarget(id, chosen string) (string, error) {
	if id == LocalRootID {
		return a.localMoveTarget(chosen)
	}
	d, err := a.managedDirectory(id)
	if err != nil {
		return "", err
	}
	chosen, err = directoryPath(chosen)
	if err != nil {
		return "", err
	}
	if env.PathKey(chosen) == env.PathKey(d.Path) {
		return d.Path, nil // the directory itself: it stays (VM 2026-12-03 V3 bug 9)
	}
	same := a.SameVolume
	if same == nil {
		same = source.SameVolume
	}
	// A mount point (a drive mounted on a folder, a bind mount) cannot be replaced: like a
	// drive's root, it gets the folder inside it.
	if filepath.Dir(chosen) != chosen && env.PathKey(chosen) != env.PathKey(d.Path) && same(chosen, filepath.Dir(chosen)) {
		if empty, err := moveDestination(chosen); err == nil && empty && a.validateDirectory(d, chosen) == nil {
			return chosen, nil
		}
	}
	// The save backups' only place in the data directory is their default one: a folder
	// there (backups, the data directory itself) takes them back to it.
	if d.ID == SaveBackupsID && directoriesOverlap(chosen, a.Home) {
		if t := a.defaultSaveBackupDir(); env.PathKey(t) != env.PathKey(d.Path) {
			return t, nil
		}
		return d.Path, nil
	}
	name := filepath.Base(d.Path)
	// RimArcho's own folders keep their own name, also after a move into a folder named
	// otherwise, so moving one back into the local folder lands where it began.
	if own := ownDirectoryNames[d.ID]; own != "" {
		name = own
	}
	if t := filepath.Join(chosen, name); env.PathKey(t) != env.PathKey(d.Path) {
		return t, nil
	}
	return d.Path, nil
}

// The refusals of a move whose old folder is a link, or whose new place is inside the old
// folder or holds it; the window shows them in its language (view.Text).
const (
	ErrMoveOldIsLink = "The old directory is a link. Move it manually, then set its new location (archo folder set)."
	ErrMoveOverlap   = "The new location is inside the folder or contains it. Choose a folder outside it."
)

// ErrMoveInPlace: "move to…" was given the directory's own place; nothing is moved.
var ErrMoveInPlace = errors.New("The folder is already there. Nothing is moved.")

// ownDirectoryNames are the names RimArcho's own folders have under its local folder.
var ownDirectoryNames = map[string]string{"lock": "locked", "source": "source", "packs": "packs", "monitor": "monitor",
	SubscribedLabel: subscribedDownloads.name, SteamCMDModsID: steamCMDDownloads.name, "steamcmd-tool": "steamcmd", SaveBackupsID: "RimArcho save backups"}

// managedRootReady prevents a previously used managed root from silently being
// recreated at its old location. It is used only before writes, never launch checks.
func (a *App) managedRootReady(id, path string) error {
	ss, err := a.Store.AllSources()
	if err != nil {
		return err
	}
	used := a.Store.Meta(directoryKey(id)) != ""
	for _, s := range ss {
		if s.Status == source.StatusRetired {
			continue
		}
		if id == "lock" && (s.Label == LockLabel || a.IsLockSource(s)) || id == "monitor" && s.Label == MonitorLabel || id == SubscribedLabel && s.Label == SubscribedLabel {
			used = true
			if s.Status == source.StatusRebindPending || ((s.Label == LockLabel || s.Label == MonitorLabel || s.Label == SubscribedLabel) && env.PathKey(s.Root) != env.PathKey(path)) {
				return fmt.Errorf("the %s directory has an unresolved location change; locate it in settings before writing to it", id)
			}
		}
	}
	if id == "monitor" && env.PathKey(path) == env.PathKey(a.MonitorDir()) {
		a.restoreMonitorDir()
	}
	if used && !dirExists(path) {
		return fmt.Errorf("the %s directory %s is unavailable; enter its new location in settings, or reconnect the drive before writing to it", id, path)
	}
	return nil
}
