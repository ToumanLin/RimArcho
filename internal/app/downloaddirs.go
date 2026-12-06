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
// it never writes: chooseDownloadDir chooses, and the first install stores the choice.
func (a *App) downloadDir(f downloadFolder) string {
	if p := a.Store.Meta("cfg:" + f.key); p != "" {
		return p
	}
	a.downloadMu.Lock()
	p := a.downloadPending[f.key]
	a.downloadMu.Unlock()
	if p != "" {
		return p
	}
	if f == steamCMDDownloads {
		if lib := a.steamCMDLibrary(); lib != "" {
			return lib
		}
	}
	local := filepath.Join(a.LocalDir(), f.name)
	if a.downloadDirInUse(f, local) {
		return local
	}
	return a.gameDriveDir(f.name, local)
}

// steamCMDLibrary is the SteamCMD download folder (force_install_dir) of the SteamCMD
// library that already holds the player's SteamCMD Mods, "" when there is none (11 §1 item
// 3). A library is a SteamCMD source that is not retired, laid out as SteamCMD lays it out
// (<folder>/steamapps/workshop/content/294100) and whose folder overlaps no game, the data
// directory or another of RimArcho's folders. Of several, the one holding the most live
// Mods; a tie goes to the folder first by path, case ignored. New downloads went to a
// folder on the game's drive instead, beside the library, and that folder followed the
// current Game Config until the first download stored it (GitHub #56).
func (a *App) steamCMDLibrary() string {
	ss, err := a.Store.AllSources()
	if err != nil {
		return ""
	}
	counts, err := a.Store.LiveCounts()
	if err != nil {
		return ""
	}
	best, most := "", -1
	for _, s := range ss {
		if s.Kind != source.SteamCMD || s.Status == source.StatusRetired {
			continue
		}
		base := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(s.Root))))
		if !samePath(s.Root, filepath.Join(base, "steamapps", "workshop", "content", env.WorkshopAppID)) || a.libraryOverlaps(base) {
			continue
		}
		if n := counts[s.ID]; n > most || n == most && env.PathKey(base) < env.PathKey(best) {
			best, most = base, n
		}
	}
	return best
}

// libraryOverlaps reports whether a SteamCMD library's folder holds or is held by a game,
// the data directory or another of RimArcho's folders: a game's own SteamCMD content
// (03 §2 item 3) or a library inside the SteamCMD program folder is no download folder.
func (a *App) libraryOverlaps(dir string) bool {
	if directoriesOverlap(dir, a.Home) {
		return true
	}
	es, err := a.Store.Envs()
	if err != nil {
		return true
	}
	for _, e := range es {
		if directoriesOverlap(dir, e.GameRoot) {
			return true
		}
	}
	for _, p := range []string{a.LockDir(), a.SourceDir(), a.PacksDir(), a.MonitorDir(), a.SteamCMDDir(), a.LooksDir(), a.downloadDir(subscribedDownloads)} {
		if p != "" && directoriesOverlap(dir, p) {
			return true
		}
	}
	return false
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

// downloadChoice is f's folder chosen by a download that has not installed anything yet:
// the folder is used for this download (downloadDir returns it) and stored only once an
// item is installed in it (keep), so a first download that fails fixes nothing (drop).
type downloadChoice struct {
	a       *App
	f       downloadFolder
	dir     string
	note    string // which folder was chosen, for the task's notes
	created bool   // the folder did not exist when it was chosen
	kept    bool
	err     error // the folder cannot be used: the download fails
}

// chooseDownloadDir chooses f's folder for the first download into it, so it stays put
// when the player switches Game Config or the game moves once keep stores it. A default on
// the game's drive is created now; when it cannot be (not a fixed drive, no permission, it
// overlaps the data directory, a game or a Mod folder) the folder under the local root is
// used instead. nil when the folder was stored before.
func (a *App) chooseDownloadDir(f downloadFolder) *downloadChoice {
	if p := a.Store.Meta("cfg:" + f.key); p != "" {
		return nil
	}
	c := &downloadChoice{a: a, f: f, dir: a.downloadDir(f)}
	local := filepath.Join(a.LocalDir(), f.name)
	if f == steamCMDDownloads && env.PathKey(c.dir) == env.PathKey(a.steamCMDLibrary()) && c.dir != "" {
		// the library the player's SteamCMD Mods are in: used where it is, never replaced
		// by another folder; a library that is not there fails the download (11 §1 item 3)
		if _, err := os.Stat(c.dir); err != nil {
			c.err = fmt.Errorf("the SteamCMD library %s, which holds your SteamCMD Mods, is unavailable (%v); reconnect its drive, or choose the SteamCMD download folder in Settings › folders", c.dir, err)
		}
		c.note = fmt.Sprintf("Mods are downloaded to %s, the SteamCMD folder that already holds your SteamCMD Mods; Settings › Folders can move it.", c.dir)
	} else if env.PathKey(c.dir) != env.PathKey(local) {
		_, err := os.Lstat(c.dir)
		c.created = errors.Is(err, os.ErrNotExist)
		if why := a.downloadDirUsable(f, c.dir); why != nil {
			c.note = fmt.Sprintf("Could not use %s on the game's drive (%v); Mods are downloaded to %s instead.", c.dir, why, local)
			c.dir = local
		} else {
			c.note = fmt.Sprintf("Mods are downloaded to %s, on the game's drive; Settings › Folders can move the folder.", c.dir)
		}
	}
	if c.dir == local {
		_, err := os.Lstat(local)
		c.created = errors.Is(err, os.ErrNotExist)
	}
	a.downloadMu.Lock()
	if a.downloadPending == nil {
		a.downloadPending = map[string]string{}
	}
	a.downloadPending[f.key] = c.dir
	a.downloadMu.Unlock()
	return c
}

// keep stores the choice: an item is installed in the folder (11 §1 item 3). It returns
// the note for the task's notes, "" when there is none or it was stored already.
func (c *downloadChoice) keep() (string, error) {
	if c == nil || c.kept {
		return "", nil
	}
	if err := c.a.Store.SetMeta("cfg:"+c.f.key, c.dir); err != nil {
		return "", err
	}
	c.kept = true
	c.forget()
	return c.note, nil
}

// drop forgets a choice nothing was installed in, and removes the folder it created while
// it is still empty.
func (c *downloadChoice) drop() {
	if c == nil || c.kept {
		return
	}
	c.forget()
	if c.created {
		os.Remove(c.dir) // only an empty folder goes
	}
}

func (c *downloadChoice) forget() {
	c.a.downloadMu.Lock()
	delete(c.a.downloadPending, c.f.key)
	c.a.downloadMu.Unlock()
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
