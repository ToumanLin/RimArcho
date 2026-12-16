package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// LocalRootID is the directory id `folder move` takes for RimArcho's local folder as a whole
// (LocalDir, 17 §3): the lock and source libraries, packs, Archo Monitor, the download
// folders, SteamCMD, Looks and everything else RimArcho keeps there move in one step.
const LocalRootID = "local"

// LocalMoveFolders splits the managed directories for a move of the local folder: those
// inside it move with it (Moves), the folders the player moved elsewhere stay (Stay). Only
// RimArcho's own folders are listed; game and Mod folders are never inside it.
func (a *App) LocalMoveFolders() (moves, stay []ManagedDirectory, err error) {
	ds, err := a.ManagedDirectories()
	if err != nil {
		return nil, nil, err
	}
	root := a.LocalDir()
	for _, d := range ds {
		switch {
		case source.Within(d.Path, root):
			moves = append(moves, d)
		case d.Kind != "game" && !strings.HasPrefix(d.ID, "source:"):
			stay = append(stay, d)
		}
	}
	return moves, stay, nil
}

// localMoveTarget is DirectoryMoveTarget for the local folder: an empty folder becomes it,
// any other gets it inside, as RimArcho (its default name).
func (a *App) localMoveTarget(chosen string) (string, error) {
	chosen, err := directoryPath(chosen)
	if err != nil {
		return "", err
	}
	from := a.LocalDir()
	if env.PathKey(chosen) == env.PathKey(from) {
		return from, nil
	}
	same := a.SameVolume
	if same == nil {
		same = source.SameVolume
	}
	if filepath.Dir(chosen) != chosen && same(chosen, filepath.Dir(chosen)) {
		if empty, err := moveDestination(chosen); err == nil && empty && a.checkLocalTarget(from, chosen) == nil {
			return chosen, nil
		}
	}
	if t := filepath.Join(chosen, "RimArcho"); env.PathKey(t) != env.PathKey(from) {
		return t, nil
	}
	return from, nil
}

// checkLocalTarget refuses a new place for the local folder that overlaps what must stay
// apart from it (17 §3): the data directory, RimArcho's program folder, the Steam Workshop,
// a game folder, a Mod folder or one of RimArcho's folders the player moved elsewhere.
func (a *App) checkLocalTarget(from, path string) error {
	if directoriesOverlap(from, path) {
		return errors.New(ErrMoveOverlap)
	}
	if directoriesOverlap(path, a.Home) {
		return fmt.Errorf("the directory overlaps the data directory")
	}
	if program, err := a.SelfProgramDir(); err == nil && directoriesOverlap(path, program) {
		return fmt.Errorf("the directory overlaps RimArcho's program folder (%s)", program)
	}
	if _, ok := selfupdate.InWorkshopFolder(directoryReal(path)); ok {
		return fmt.Errorf("Choose a folder outside the Steam Workshop")
	}
	ds, err := a.ManagedDirectories()
	if err != nil {
		return err
	}
	for _, d := range ds {
		if !source.Within(d.Path, from) && directoriesOverlap(path, d.Path) {
			return fmt.Errorf("the directory overlaps %s (%s)", d.Label, d.Path)
		}
	}
	ss, err := a.Store.AllSources()
	if err != nil {
		return err
	}
	for _, s := range ss {
		if s.Status != source.StatusRetired && !source.Within(s.Root, from) && directoriesOverlap(path, s.Root) {
			return fmt.Errorf("the directory overlaps src:%s (%s)", s.Label, s.Root)
		}
	}
	return nil
}

// planLocalMove checks a move of the local folder to path before anything is written and
// returns the incoming-link plan; empty: path is an empty folder the move replaces.
func (a *App) planLocalMove(path string) (p *LinkLifecyclePlan, empty bool, err error) {
	from := a.LocalDir()
	if env.PathKey(path) == env.PathKey(from) {
		return nil, false, ErrMoveInPlace
	}
	if st, err := os.Stat(from); err == nil && !st.IsDir() {
		return nil, false, fmt.Errorf("old path is not a directory")
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, false, fmt.Errorf("old directory: %w", err)
	}
	if source.IsLink(from) {
		return nil, false, errors.New(ErrMoveOldIsLink)
	}
	if empty, err = moveDestination(path); err != nil {
		return nil, false, err
	}
	if !dirExists(filepath.Dir(path)) {
		return nil, false, fmt.Errorf("destination parent directory must exist")
	}
	if err := a.checkLocalTarget(from, path); err != nil {
		return nil, false, err
	}
	es, err := a.Store.Envs()
	if err != nil {
		return nil, false, err
	}
	for _, e := range es {
		if g := a.probe()(e.GameRoot); g != nil {
			return nil, false, fmt.Errorf("a game is running (pid %d); close it before moving directories", g.PID)
		}
	}
	if !dirExists(from) {
		return &LinkLifecyclePlan{From: from, To: path, Directory: LocalRootID}, empty, nil
	}
	if !a.sameVolume(from, path) {
		// a copy needs the room for everything first (the original goes only once it is in use)
		if need, err := treeBytes(from); err != nil {
			return nil, false, err
		} else if free := DiskFree(filepath.Dir(path)); free >= 0 && free < need {
			return nil, false, fmt.Errorf("not enough free space at %s: the folder needs %s, %s is free", filepath.Dir(path), sizeText(need), sizeText(free))
		}
	}
	if p, err = a.PlanIncomingLinks(from, path); err != nil {
		return nil, false, err
	}
	p.Directory = LocalRootID
	return p, empty, nil
}

func (a *App) sameVolume(x, y string) bool {
	same := a.SameVolume
	if same == nil {
		same = source.SameVolume
	}
	return same(x, y)
}

// moveLocalRoot moves the local folder to path with everything in it, like MoveDirectory
// moves one folder: links in the games' Mods/ that point into it are detached and made
// again at the new place, the folder is renamed (same drive) or copied, checked and its
// original put in the recycle bin (another drive), and every record that names a place
// inside it (local.dir, the folders' settings, the sources) changes in one transaction. A
// failure before the records changed leaves everything where it was; folders the player
// moved elsewhere stay where they are.
func (a *App) moveLocalRoot(path string) (copied bool, err error) {
	// the source library inside it: no task or search may read it meanwhile
	if source.Within(a.SourceDir(), a.LocalDir()) {
		release, err := a.sourceAccess(context.Background(), true, false)
		if err != nil {
			return false, err
		}
		defer release()
	}
	from := a.LocalDir()
	links, empty, err := a.planLocalMove(path)
	if err != nil {
		return false, err
	}
	if !dirExists(from) {
		// nothing there yet: the new folder is made and recorded, as folder set would
		if !empty {
			if err := os.Mkdir(path, 0o755); err != nil {
				return false, err
			}
		}
		if err := a.setLocalRecords(from, path); err != nil {
			if !empty {
				err = errors.Join(err, os.Remove(path))
			}
			return false, err
		}
		return false, nil
	}
	copied = !a.sameVolume(from, path)
	if err := a.beginLinkLifecycle(links); err != nil {
		return false, err
	}
	if empty {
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
		if err := copyChecked(from, path); err != nil {
			return false, a.abortLinkLifecycle(links, fmt.Errorf("could not copy the directory: %w; nothing was moved", err))
		}
	} else if err := os.Rename(from, path); err != nil {
		if !errors.Is(err, syscall.EXDEV) {
			return false, a.abortLinkLifecycle(links, fmt.Errorf("could not rename the directory (a program may have a file in it open: close SteamCMD, Archo Agent and texture optimisation, then try again): %w", err))
		}
		copied = true
		if err := copyChecked(from, path); err != nil {
			return false, a.abortLinkLifecycle(links, fmt.Errorf("could not copy the directory: %w; nothing was moved", err))
		}
	}
	if err := a.setLocalRecords(from, path); err != nil {
		var back error
		if copied {
			back = removeTree(path)
		} else {
			back = os.Rename(path, from)
		}
		if back != nil {
			return copied, a.abortLinkLifecycle(links, fmt.Errorf("the directory was moved to %s, but updating records failed (%v) and it could not go back (%v); move it back to %s yourself", path, err, back, from))
		}
		return false, a.abortLinkLifecycle(links, fmt.Errorf("updating records failed, so the directory stays at %s: %w", from, err))
	}
	var trashErr error
	if copied {
		trashErr = a.trash(from)
	}
	if err := a.finishLinkLifecycle(links); err != nil {
		return copied, err
	}
	if trashErr != nil {
		return copied, fmt.Errorf("the directory was copied to %s and RimArcho uses it there, but the original could not go to the recycle bin: %v (remove %s yourself)", path, trashErr, from)
	}
	return copied, nil
}

// setLocalRecords points every record that names a place inside the local folder from at
// the same place inside path, in one transaction: local.dir, each folder setting and folder
// record (cfg:*, directory.*) inside it, and the sources inside it with their Mods' paths.
// Settings and sources outside it are left as they are.
func (a *App) setLocalRecords(from, path string) error {
	meta, err := a.Store.MetaWithPrefix("cfg:", "directory.")
	if err != nil {
		return err
	}
	set := map[string]string{"cfg:local.dir": path}
	// A download folder not chosen yet follows the local folder and the game's drive
	// (downloadDir): it is kept where the move said it would be, inside the moved folder or
	// where it was, instead of becoming another default afterwards (V3 Bug 3).
	for _, f := range []downloadFolder{subscribedDownloads, steamCMDDownloads} {
		if meta["cfg:"+f.key] != "" {
			continue
		}
		if p := a.downloadDir(f); source.Within(p, from) {
			set["cfg:"+f.key] = rebaseLinkPath(p, from, path)
		} else if p != "" {
			set["cfg:"+f.key] = p
		}
	}
	// So does a lock library, pack or Monitor folder not made yet (ownDir): its default is
	// kept as RimArcho's own choice, not made a setting.
	for _, f := range []ownFolder{lockOwn, packsOwn, monitorOwn} {
		if meta["cfg:"+f.key] != "" || meta[ownDefaultKey(f)] != "" {
			continue
		}
		if p := a.ownDir(f); source.Within(p, from) {
			if _, err := os.Lstat(p); errors.Is(err, os.ErrNotExist) {
				set[ownDefaultKey(f)] = rebaseLinkPath(p, from, path)
			}
		} else if p != "" {
			set[ownDefaultKey(f)] = p
		}
	}
	for k, v := range meta {
		if k == "cfg:local.dir" || v == "" || !filepath.IsAbs(v) || !source.Within(v, from) {
			continue
		}
		set[k] = rebaseLinkPath(v, from, path)
	}
	ss, err := a.Store.AllSources()
	if err != nil {
		return err
	}
	var moves []store.SourceMove
	for _, s := range ss {
		if s.Status != source.StatusRetired && source.Within(s.Root, from) {
			moves = append(moves, store.SourceMove{Src: s, Rebind: rebaseLinkPath(s.Root, from, path)})
		}
	}
	if err := a.Store.MoveRecords(nil, moves, set); err != nil {
		return err
	}
	a.downloadMu.Lock()
	for k, v := range a.downloadPending {
		if source.Within(v, from) {
			a.downloadPending[k] = rebaseLinkPath(v, from, path)
		}
	}
	a.downloadMu.Unlock()
	a.ixCache, a.stCache, a.prCache = nil, nil, nil
	a.linkInst.Store(nil)
	forgetLinks(a.Store)
	return nil
}

// treeBytes is the size of every file below root.
func treeBytes(root string) (int64, error) {
	var n int64
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		n += fi.Size()
		return nil
	})
	return n, err
}
