package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/fileop"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// RimArcho's own folders whose Mods the games load through _Archo_ links in Mods/ (09 §3):
// the lock library, the packs and Archo Monitor. Like the download folders (downloaddirs.go,
// 11 §1 item 3) they default to the game's drive when the game is not on the drive of the
// local folder, so a wiped system drive (or %LOCALAPPDATA%) leaves no link in the game's
// Mods/ pointing at nothing: RimWorld started from Steam, with no RimArcho to clear such a
// link first, stays on a black screen (clearBrokenLinks; DCInside report 2026-12-16). The
// Looks folder follows the same rule (LooksDirDefault); the source library is never linked.
type ownFolder struct {
	id   string // the managed directory (directories.go)
	key  string // its setting, cfg:<key>
	name string // its name under the local folder, or under RimArcho\ on the game's drive
}

var (
	lockOwn    = ownFolder{"lock", "lock.dir", "locked"}
	packsOwn   = ownFolder{"packs", "pack.dir", "packs"}
	monitorOwn = ownFolder{"monitor", "monitor.dir", "monitor"}
)

// ownDefaultKey records where RimArcho made f's folder on the game's drive, the first time
// it needed it (chooseOwnDir). It is RimArcho's own default, not a place the player chose:
// the folder stays put when the player switches Game Config, and a move of the local folder
// keeps it where it is (setLocalRecords).
func ownDefaultKey(f ownFolder) string { return "directory.default:" + f.id }

// ownDir is f's folder: the setting; else the default chosen earlier on the game's drive;
// else the folder under the local folder when it is in use (it exists, it was used, or its
// source is registered: a library from before this rule stays where it is, 02 §1); else the
// default on the current game's drive (gameDriveDir). Reading it never writes.
func (a *App) ownDir(f ownFolder) string { return a.folders().ownDir(f) }

func (r *folderFacts) ownDir(f ownFolder) string {
	p, ok := r.own[f]
	if !ok {
		p = r.findOwnDir(f)
		r.own[f] = p
	}
	return p
}

func (r *folderFacts) findOwnDir(f ownFolder) string {
	if p := r.meta("cfg:" + f.key); p != "" {
		return p
	}
	if p := r.meta(ownDefaultKey(f)); p != "" {
		return p
	}
	local := filepath.Join(r.localDir(), f.name)
	if r.ownDirInUse(f, local) {
		return local
	}
	return r.gameDriveDir(f.name, local)
}

func (r *folderFacts) ownDirInUse(f ownFolder, local string) bool {
	if _, err := os.Lstat(local); !errors.Is(err, os.ErrNotExist) {
		return true
	}
	if r.meta(directoryKey(f.id)) != "" {
		return true
	}
	if f == packsOwn {
		return false
	}
	ss, err := r.allSources()
	if err != nil {
		return true
	}
	for _, s := range ss {
		if s.Status == source.StatusRetired || s.Kind != source.Extra {
			continue
		}
		if f == lockOwn && (s.Label == LockLabel || strings.HasPrefix(s.Label, LockLabel+"-")) || f == monitorOwn && s.Label == MonitorLabel {
			return true
		}
	}
	return false
}

// chooseOwnDir fixes f's folder before RimArcho first writes into it: a default on the
// game's drive is checked, created and recorded (ownDefaultKey), so it stays put; when it
// cannot be used (not a fixed drive, no permission, it overlaps the data directory, a game,
// a Mod folder or another of RimArcho's folders) the folder under the local folder is used,
// as before, and recorded as the choice. A folder already set, chosen or in use is returned
// as it is.
func (a *App) chooseOwnDir(f ownFolder) string {
	dir := a.ownDir(f)
	if a.Store.Meta("cfg:"+f.key) != "" || a.Store.Meta(ownDefaultKey(f)) != "" {
		return dir
	}
	local := filepath.Join(a.LocalDir(), f.name)
	if env.PathKey(dir) == env.PathKey(local) {
		return local
	}
	if a.gameDriveUsable(f.id, dir) != nil {
		dir = local // recorded too, so the next read does not offer the game's drive again
	}
	if a.Store.SetMeta(ownDefaultKey(f), dir) != nil {
		return a.ownDir(f)
	}
	return dir
}

// gameDriveUsable checks a default on the game's drive for RimArcho's folder id and creates
// it (02 §1): a fixed drive, overlapping neither the data directory, a game, a Mod folder nor
// another of RimArcho's folders, and writable.
func (a *App) gameDriveUsable(id, dir string) error {
	fixed := a.FixedVolume
	if fixed == nil {
		fixed = source.FixedVolume
	}
	if !fixed(dir) {
		return errors.New("not a fixed drive")
	}
	if directoriesOverlap(dir, a.Home) {
		return errors.New("it overlaps the data directory")
	}
	es, err := a.Store.Envs()
	if err != nil {
		return err
	}
	for _, e := range es {
		if directoriesOverlap(dir, e.GameRoot) {
			return fmt.Errorf("it overlaps the game folder %s", e.GameRoot)
		}
	}
	others := map[string]func() string{
		"lock": a.LockDir, "source": a.SourceDir, "packs": a.PacksDir, "monitor": a.MonitorDir, "steamcmd-tool": a.SteamCMDDir, "looks": a.LooksDir,
		SubscribedLabel: func() string { return a.downloadDir(subscribedDownloads) }, SteamCMDModsID: func() string { return a.downloadDir(steamCMDDownloads) },
	}
	for other, path := range others {
		if other == id {
			continue
		}
		if p := path(); p != "" && directoriesOverlap(dir, p) {
			return fmt.Errorf("it overlaps %s", p)
		}
	}
	if s, err := a.overlapping(dir, nil); err != nil {
		return err
	} else if s != nil {
		return fmt.Errorf("it overlaps src:%s (%s)", s.Label, s.Root)
	}
	if err := fileop.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	probe, err := os.MkdirTemp(dir, ".archo-tmp-")
	if err != nil {
		return err
	}
	return os.Remove(probe)
}

// removeOwnFolder removes one of RimArcho's folders at uninstall when it is empty, and the
// RimArcho folder holding it on the game's drive when that is empty then too.
func (a *App) removeOwnFolder(dir string) {
	if dir == "" {
		return
	}
	removeIfEmpty(dir)
	if up := filepath.Dir(dir); filepath.Base(up) == "RimArcho" && env.PathKey(up) != env.PathKey(a.LocalDir()) {
		removeIfEmpty(up)
	}
}
