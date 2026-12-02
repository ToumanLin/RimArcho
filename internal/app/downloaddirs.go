package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// The two folders Mods are downloaded into (11 §1 item 3): subscriptions and SteamCMD
// downloads. Unset, they default to the game's drive and are chosen once, at the first
// download, and stored; see downloadDir.

// SteamCMDModsID is the managed-directory ID of the SteamCMD download folder.
const SteamCMDModsID = "steamcmd-mods"

type downloadFolder struct {
	id   string // the managed directory (directories.go)
	key  string // the setting, cfg:<key>
	name string // the folder's name under the local root or RimArcho\ on the game's volume
}

var (
	steamCMDDownloads   = downloadFolder{SteamCMDModsID, "steamcmd-mods.dir", "steamcmd-mods"}
	subscribedDownloads = downloadFolder{SubscribedLabel, "subscribed.dir", "subscribed"}
)

// SteamCMDModsDir is SteamCMD's download folder (force_install_dir); the items land in
// its steamapps/workshop/content/294100.
func (a *App) SteamCMDModsDir() string { return a.downloadDir(steamCMDDownloads) }

// SubscribedDir is the subscription folder (src:subscribed).
func (a *App) SubscribedDir() string { return a.downloadDir(subscribedDownloads) }

// downloadDir is f's folder: the setting; else the folder under the local root when it is
// in use (it exists, or a source is registered in it: downloads from before the setting
// was stored stay where they are); else the default on the current game's volume. Reading
// it never writes: ensureDownloadDir stores the choice.
func (a *App) downloadDir(f downloadFolder) string {
	if p := a.Store.Meta("cfg:" + f.key); p != "" {
		return p
	}
	local := filepath.Join(a.LocalDir(), f.name)
	if a.downloadDirInUse(f, local) {
		return local
	}
	return a.gameDriveDir(f.name, local)
}

func (a *App) downloadDirInUse(f downloadFolder, local string) bool {
	if _, err := os.Lstat(local); !errors.Is(err, os.ErrNotExist) {
		return true
	}
	ss, err := a.Store.AllSources()
	if err != nil {
		return true
	}
	for _, s := range ss {
		if s.Status != source.StatusRetired && f.owns(s, local) {
			return true
		}
	}
	return false
}

// owns reports whether s is a source of download folder f at dir: the subscriptions'
// src:subscribed, or a SteamCMD source inside SteamCMD's download folder.
func (f downloadFolder) owns(s *source.Source, dir string) bool {
	if f.id == SubscribedLabel {
		return s.Kind == source.Extra && s.Label == SubscribedLabel
	}
	return s.Kind == source.SteamCMD && dir != "" && source.Within(s.Root, dir)
}

// gameDriveDir is the default of a download folder: <volume root>/RimArcho/<name> on the
// volume of the current Game Config's game, or local when that is the same volume (or
// there is no game yet).
func (a *App) gameDriveDir(name, local string) string {
	game := a.currentGameRoot()
	if game == "" {
		return local
	}
	same := a.SameVolume
	if same == nil {
		same = source.SameVolume
	}
	if same(game, local) {
		return local
	}
	root := a.VolumeRoot
	if root == nil {
		root = volumeRoot
	}
	return filepath.Join(root(game), "RimArcho", name)
}

// currentGameRoot is the game folder of the Game Config in use, "" without one. Unlike
// Env it loads no corpus.
func (a *App) currentGameRoot() string {
	var e *env.Environment
	var err error
	if a.EnvName != "" {
		e, err = a.envNamed(a.EnvName)
	} else {
		e, err = a.Store.CurrentEnv()
	}
	if err != nil || e == nil {
		return ""
	}
	return e.GameRoot
}

// ensureDownloadDir stores f's folder the first time something is downloaded into it, so
// it stays put when the player switches Game Config or the game moves. A default on the
// game's drive is created now; when it cannot be (not a fixed drive, no permission, it
// overlaps the data directory, a game or a Mod folder) the folder under the local root is
// used instead. note says which folder was chosen, for the task's log; "" when the
// folder was chosen before.
func (a *App) ensureDownloadDir(f downloadFolder) (dir, note string, err error) {
	if p := a.Store.Meta("cfg:" + f.key); p != "" {
		return p, "", nil
	}
	dir = a.downloadDir(f)
	local := filepath.Join(a.LocalDir(), f.name)
	if env.PathKey(dir) != env.PathKey(local) {
		if why := a.downloadDirUsable(f, dir); why != nil {
			note = fmt.Sprintf("Could not use %s on the game's drive (%v); Mods are downloaded to %s instead.", dir, why, local)
			dir = local
		} else {
			note = fmt.Sprintf("Mods are downloaded to %s, on the game's drive; Settings › Folders can move the folder.", dir)
		}
	}
	return dir, note, a.Store.SetMeta("cfg:"+f.key, dir)
}

// downloadDirUsable checks a default on the game's drive and creates it (02 §1).
func (a *App) downloadDirUsable(f downloadFolder, dir string) error {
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
	other := subscribedDownloads
	if f == other {
		other = steamCMDDownloads
	}
	for _, p := range []string{a.LockDir(), a.SourceDir(), a.PacksDir(), a.MonitorDir(), a.SteamCMDDir(), a.LooksDir(), a.downloadDir(other)} {
		if p != "" && directoriesOverlap(dir, p) {
			return fmt.Errorf("it overlaps %s", p)
		}
	}
	if s, err := a.overlapping(dir, nil); err != nil {
		return err
	} else if s != nil {
		return fmt.Errorf("it overlaps src:%s (%s)", s.Label, s.Root)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	probe, err := os.MkdirTemp(dir, ".archo-tmp-")
	if err != nil {
		return err
	}
	return os.Remove(probe)
}
