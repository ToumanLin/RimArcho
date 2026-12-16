package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/source"
)

// RimArcho's Mod folders beside the game (09 §3): the lock library, the packs, Archo
// Monitor and both download folders hold what the game loads through _Archo_ links in Mods/.
// Older versions kept them under the local folder (%LOCALAPPDATA%\RimArcho) whatever drive
// the game was on, so links crossed drives, and a wiped system drive left them pointing at
// nothing: RimWorld started from Steam stayed on a black screen (DCInside report 2026-12-16).
// New homes put them on the game's drive (ownDir, downloadDir); homes from before are offered
// the move once after the update (the window's notice), never moved without asking (02 §1).

// DriveMoveFolder is one of RimArcho's folders a move to the game's drive takes there.
type DriveMoveFolder struct {
	ID    string // the managed directory: lock, packs or monitor
	From  string
	To    string // RimArcho\<name> at the root of the game's drive
	Bytes int64  // -1 when it could not be measured
}

// DriveMovePlan is the move of RimArcho's linked folders to the game's drive.
type DriveMovePlan struct {
	Local   string // the root of the drive the folders are on, the one a wipe would empty
	Drive   string // the root of the game's drive
	Root    string // <Drive>/RimArcho
	Folders []DriveMoveFolder
	Bytes   int64 // all of them; -1 when one could not be measured
	Free    int64 // free where they go, -1 when unknown
	// OnGameDrive: Root is on the game's drive (a folder the player chose may not be)
	OnGameDrive bool
}

// IDs is the plan's folders' directory IDs, in order.
func (p *DriveMovePlan) IDs() []string {
	var ids []string
	for _, f := range p.Folders {
		ids = append(ids, f.ID)
	}
	return ids
}

// measureFolder is a folder's size in bytes, -1 when it cannot be read.
func measureFolder(dir string) int64 {
	n, err := treeBytes(dir)
	if err != nil {
		return -1
	}
	return n
}

// GameDriveMovePlan is the move to the game's drive, nil when there is nothing to move: no
// game, the game on the local folder's drive, or each of RimArcho's Mod folders already on
// the game's drive, outside the local folder (the player's choice), missing, a link, or with
// an occupied place on the game's drive. sizes: each folder is measured (Bytes -1 otherwise).
func (a *App) GameDriveMovePlan(sizes bool) (*DriveMovePlan, error) {
	return a.GameDriveMovePlanTo(sizes, "")
}

// GameDriveMovePlanTo is GameDriveMovePlan with the folders going into to (the player's
// choice) instead of RimArcho\ at the root of the game's drive; to "" is that default.
func (a *App) GameDriveMovePlanTo(sizes bool, to string) (*DriveMovePlan, error) {
	game := a.modsGameRoot()
	if game == "" {
		return nil, nil
	}
	local := a.LocalDir()
	if a.sameVolume(game, local) {
		return nil, nil
	}
	root := a.VolumeRoot
	if root == nil {
		root = volumeRoot
	}
	p := &DriveMovePlan{Local: root(local), Drive: root(game), Bytes: 0}
	p.Root = filepath.Join(p.Drive, "RimArcho")
	if to != "" {
		abs, err := filepath.Abs(to)
		if err != nil {
			return nil, err
		}
		p.Root = abs
	}
	p.OnGameDrive = a.sameVolume(p.Root, game)
	for _, f := range a.driveFolders() {
		dir := f.dir()
		if st, err := os.Stat(dir); err != nil || !st.IsDir() || source.IsLink(dir) {
			continue
		}
		// only RimArcho's own old place, inside the local folder: a folder the player put
		// elsewhere is where they want it
		if !source.Within(dir, local) || a.sameVolume(dir, game) || directoriesOverlap(dir, p.Root) {
			continue
		}
		to := filepath.Join(p.Root, f.name)
		if _, err := moveDestination(to); err != nil {
			continue // something of the player's is there: Settings › Folders can move it elsewhere
		}
		n := int64(-1)
		if sizes {
			n = measureFolder(dir)
		}
		p.Folders = append(p.Folders, DriveMoveFolder{ID: f.id, From: dir, To: to, Bytes: n})
	}
	if len(p.Folders) == 0 {
		return nil, nil
	}
	for _, f := range p.Folders {
		if f.Bytes < 0 || p.Bytes < 0 {
			p.Bytes = -1
			continue
		}
		p.Bytes += f.Bytes
	}
	p.Free = DiskFree(p.Root)
	return p, nil
}

// driveFolder is one of RimArcho's Mod folders the move takes: its directory ID, its name
// under RimArcho\ on the game's drive and where it is now.
type driveFolder struct {
	id, name string
	dir      func() string
}

func (a *App) driveFolders() []driveFolder {
	return []driveFolder{
		{lockOwn.id, lockOwn.name, a.LockDir}, {packsOwn.id, packsOwn.name, a.PacksDir}, {monitorOwn.id, monitorOwn.name, a.MonitorDir},
		{subscribedDownloads.id, subscribedDownloads.name, a.SubscribedDir}, {steamCMDDownloads.id, steamCMDDownloads.name, a.SteamCMDModsDir},
	}
}

// The window's notice about the move (DriveMoveDue): "later" asks again on a start after
// that day; "keep" never asks again for this pair of drives.
const (
	driveMoveLaterKey = "drivemove:later"
	driveMoveKeepKey  = "drivemove:keep"
)

func (p *DriveMovePlan) key() string { return strings.ToLower(p.Local + ">" + p.Drive) }

// DriveMoveUndecided: the player has not chosen to keep the folders where they are.
func (a *App) DriveMoveUndecided(p *DriveMovePlan) bool {
	return p != nil && a.Store.Meta(driveMoveKeepKey) != p.key()
}

// DriveMoveDue: the notice asks at this start: undecided and not put off today.
func (a *App) DriveMoveDue(p *DriveMovePlan) bool {
	return a.DriveMoveUndecided(p) && a.Store.Meta(driveMoveLaterKey) != a.Now().Format("2006-01-02")
}

// DriveMoveLater is the notice's "later".
func (a *App) DriveMoveLater() error {
	return a.Store.SetMeta(driveMoveLaterKey, a.Now().Format("2006-01-02"))
}

// KeepOffGameDrive is the notice's "keep them": not asked again while the folders and the
// game stay on these drives. Settings › Folders still moves them.
func (a *App) KeepOffGameDrive(p *DriveMovePlan) error {
	if p == nil {
		return nil
	}
	return a.Store.SetMeta(driveMoveKeepKey, p.key())
}

// DriveMoveProgress is how far MoveToGameDrive got.
type DriveMoveProgress struct {
	Folder      string // the directory ID being moved, "" while measuring
	Done, Total int64  // bytes; Total 0 while measuring
	I, N        int    // the folder's place among those moved
}

// MoveToGameDrive moves RimArcho's Mod folders (the lock library, packs, Archo Monitor and
// the download folders) to RimArcho\ on the game's drive, or into to when the player chose
// a folder, one folder at a time, each by MoveDirectory: its links in
// every game are detached, the folder is copied and checked, the records point at the copy,
// the links are made again and the original goes to the recycle bin. It measures first and
// refuses when the game's drive has not the room. A stop (ctx) takes effect between folders;
// what moved stays moved, and running it again moves the rest (the plan leaves out what is
// on the game's drive already). The plan returned lists the folders moved.
func (a *App) MoveToGameDrive(ctx context.Context, to string, progress func(DriveMoveProgress)) (*DriveMovePlan, error) {
	if progress == nil {
		progress = func(DriveMoveProgress) {}
	}
	progress(DriveMoveProgress{})
	p, err := a.GameDriveMovePlanTo(true, to)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, errors.New("RimArcho's folders are on the game's drive already; nothing to move")
	}
	if p.Bytes < 0 {
		return nil, errors.New("could not measure the folders to move; check that they can be read")
	}
	if p.Free >= 0 && p.Free < p.Bytes+SpaceMargin {
		return nil, fmt.Errorf("%w: the folders need %s, %s has %s free", ErrNoSpace, sizeText(p.Bytes), p.Root, sizeText(p.Free))
	}
	if err := os.MkdirAll(p.Root, 0o755); err != nil {
		return nil, err
	}
	moved := &DriveMovePlan{Local: p.Local, Drive: p.Drive, Root: p.Root, Free: p.Free}
	var done int64
	for i, f := range p.Folders {
		if err := ctx.Err(); err != nil {
			return moved, err
		}
		at := DriveMoveProgress{Folder: f.ID, Done: done, Total: p.Bytes, I: i + 1, N: len(p.Folders)}
		progress(at)
		base := done
		stop := watchCopy(f.To+".archo-tmp", func(n int64) {
			progress(DriveMoveProgress{Folder: f.ID, Done: base + min(n, f.Bytes), Total: p.Bytes, I: i + 1, N: len(p.Folders)})
		})
		_, err := a.MoveDirectory(f.ID, f.To)
		stop()
		if err != nil {
			return moved, fmt.Errorf("%s: %w", f.From, err)
		}
		done += f.Bytes
		moved.Folders = append(moved.Folders, f)
		moved.Bytes += f.Bytes
		progress(DriveMoveProgress{Folder: f.ID, Done: done, Total: p.Bytes, I: i + 1, N: len(p.Folders)})
	}
	return moved, nil
}

// watchCopy reports the size of a copy being made at dir every half second, until stop.
func watchCopy(dir string, report func(int64)) (stop func()) {
	quit := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		t := time.NewTicker(500 * time.Millisecond) // not scheduled: progress only while a folder is copied
		defer t.Stop()
		for {
			select {
			case <-quit:
				return
			case <-t.C:
				if n, err := treeBytes(dir); err == nil {
					report(n)
				}
			}
		}
	}()
	return func() { close(quit); wg.Wait() }
}
