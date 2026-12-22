package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/ToumanLin/RimArcho/internal/accounts"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// The Steam switch queue's file steps, all while Steam is closed: prepared copies go into the
// Workshop folder and their records into Steam's list (place), or back out (withdraw). Both
// first mark the copies "placing". What Steam's list on disk says then decides after an
// interruption: with the record the copy is placed, without it the files go back to the
// staging folder (settlePlacing).

// switchStamp identifies a tree by its files' relative paths, sizes and times. A rename
// keeps it, so it still tells RimArcho's own copy after a move.
func switchStamp(dir string) (string, error) {
	h := sha256.New()
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if source.IsLink(p) {
			return fmt.Errorf("linked file: %s", p)
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		fmt.Fprintf(h, "%q %d %d\n", filepath.ToSlash(rel), info.Size(), info.ModTime().UnixNano())
		return err
	})
	return fmt.Sprintf("%x", h.Sum(nil)), err
}

func pathGone(p string) bool {
	_, err := os.Lstat(p)
	return os.IsNotExist(err)
}

func acfHash(raw []byte) string { return fmt.Sprintf("%x", sha256.Sum256(raw)) }

// setItem changes one queued copy; a copy that is no longer in state from is left alone.
func (r *SwitchRunner) setItem(id, from string, f func(*SwitchItem)) error {
	return r.a.updateSwitchQueue(func(q *switchQueue) error {
		if it := q.item(id); it != nil && it.State == from {
			f(it)
		}
		return nil
	})
}

// leave takes a copy out of the queue with a plain reason; its SteamCMD copy is kept.
func (r *SwitchRunner) leave(it SwitchItem, reason string) error {
	return r.setItem(it.WorkshopID, it.State, func(x *SwitchItem) { x.State, x.Reason = SwitchLeft, reason })
}

// requeue returns a copy to the queue quietly: a missed window is no error.
func (r *SwitchRunner) requeue(it SwitchItem, staged bool) error {
	return r.setItem(it.WorkshopID, it.State, func(x *SwitchItem) {
		x.State, x.Cached = SwitchQueued, false
		if staged {
			x.State = SwitchStaged
		}
	})
}

// errSwitchBlocked: the files cannot go in during this exit of Steam; the next one is tried.
var errSwitchBlocked = errors.New("Workshop files cannot be placed now")

// place puts the staged copies into the Workshop folder and writes their records.
func (r *SwitchRunner) place(ctx context.Context, root string) error {
	a := r.a
	unlock, err := a.lockHandoff(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	path := scan.ACFPathFor(root)
	release := accounts.Lock(path)
	defer release()
	raw, err := os.ReadFile(path)
	if err != nil {
		return errors.Join(errSwitchBlocked, err)
	}
	guard, err := verificationGuard(ctx, root, func() error {
		if !r.offline() {
			return errors.New("Steam started")
		}
		if err := a.checkNoGame(); err != nil {
			return err
		}
		return recoveryGuard(path, raw)
	})
	if err != nil {
		return errors.Join(errSwitchBlocked, err)
	}
	if err := guard(); err != nil {
		return errors.Join(errSwitchBlocked, err)
	}
	ready, entries, err := r.placeable(root, raw)
	if err != nil || len(ready) == 0 {
		return err
	}
	updated, err := scan.SeedInstalled(raw, entries)
	if err != nil {
		return errors.Join(errSwitchBlocked, err)
	}
	archive := a.workshopArchive(root)
	if err := os.MkdirAll(archive, 0o700); err != nil {
		return err
	}
	backup := filepath.Join(archive, "original-"+acfHash(raw)+".acf")
	if err := writeFileAtomic(backup, raw); err != nil {
		return err
	}
	r.step("backup")
	err = a.updateSwitchQueue(func(q *switchQueue) error {
		// more copies in the same exit of Steam: the list before the first of them stays
		if q.Written != acfHash(raw) || len(q.in(SwitchPlaced)) == 0 {
			q.Backup, q.Written = backup, ""
		}
		q.Next = acfHash(updated)
		for _, it := range ready {
			if x := q.item(it.WorkshopID); x != nil && x.State == SwitchStaged {
				x.State = SwitchPlacing
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	r.step("marked")
	if err := r.fill(ctx, root, ready, guard); err != nil {
		return errors.Join(errSwitchBlocked, err, r.settlePlacing(root))
	}
	if err := errors.Join(guard(), ctx.Err()); err != nil {
		return errors.Join(errSwitchBlocked, err, r.settlePlacing(root))
	}
	if err := writeFileAtomic(path, updated); err != nil {
		return errors.Join(errSwitchBlocked, err, r.settlePlacing(root))
	}
	r.step("listed")
	return r.settlePlacing(root)
}

// placeable picks the staged copies that can go in now; the others change state here.
func (r *SwitchRunner) placeable(root string, raw []byte) ([]SwitchItem, workshopSnapshot, error) {
	a := r.a
	q, err := a.switchQueue()
	if err != nil {
		return nil, nil, err
	}
	acf, err := scan.ParseACF(scan.ACFPathFor(root), raw)
	if err != nil {
		return nil, nil, errors.Join(errSwitchBlocked, err)
	}
	var ready []SwitchItem
	entries := workshopSnapshot{}
	for _, it := range q.in(SwitchStaged) {
		if moved, err := r.knownToSteam(it, acf); err != nil {
			return nil, nil, err
		} else if moved {
			continue
		}
		dir, err := a.switchSource(it)
		if err != nil {
			return nil, nil, err
		}
		stage := filepath.Join(a.switchStage(root), it.WorkshopID)
		stamp, stampErr := switchStamp(stage)
		switch {
		case dir == "":
			err = r.gone(it)
		case stampErr != nil || stamp != it.Stamp:
			err = r.requeue(it, false) // the prepared copy changed: prepare it again
		case !pathGone(filepath.Join(root, it.WorkshopID)):
			err = r.leave(it, SwitchFolderTaken)
		default:
			ready = append(ready, it)
			entries[it.WorkshopID] = scan.ACFItem{Installed: true, Manifest: it.Manifest, TimeUpdated: it.Updated, Size: it.Size}
		}
		if err != nil {
			return nil, nil, err
		}
	}
	return ready, entries, nil
}

// fill moves each copy into the Workshop folder: by a rename, else by a copy that is
// compared with the verified one.
func (r *SwitchRunner) fill(ctx context.Context, root string, items []SwitchItem, guard func() error) error {
	stage := r.a.switchStage(root)
	for _, it := range items {
		if err := guard(); err != nil {
			return err
		}
		from, to := filepath.Join(stage, it.WorkshopID), filepath.Join(root, it.WorkshopID)
		if !pathGone(to) {
			return fmt.Errorf("Workshop destination not available for %s", it.WorkshopID)
		}
		if r.rename(from, to) == nil {
			r.step("renamed " + it.WorkshopID)
			continue
		}
		if err := os.Mkdir(to, 0o755); err != nil {
			return err
		}
		r.step("copying " + it.WorkshopID)
		if _, _, err := seedTree(ctx, from, to, func(string) { r.step("copied a file") }); err != nil {
			return err
		}
		_, want, err := copyDigest(from)
		if err != nil {
			return err
		}
		if _, got, err := copyDigest(to); err != nil || got != want {
			return errors.Join(fmt.Errorf("copied files differ for %s", it.WorkshopID), err)
		}
	}
	return nil
}

// settlePlacing finishes or undoes copies in "placing" by what Steam's list on disk says.
func (r *SwitchRunner) settlePlacing(root string) error {
	q, err := r.a.switchQueue()
	if err != nil {
		return err
	}
	items := q.in(SwitchPlacing)
	if len(items) == 0 {
		return nil
	}
	raw, err := os.ReadFile(scan.ACFPathFor(root))
	if err != nil {
		return err
	}
	acf, err := scan.ParseACF(scan.ACFPathFor(root), raw)
	if err != nil {
		return err
	}
	for _, it := range items {
		rec := acf.Items[it.WorkshopID]
		if rec != nil && rec.Installed && !pathGone(filepath.Join(root, it.WorkshopID)) {
			if err := r.setItem(it.WorkshopID, SwitchPlacing, func(x *SwitchItem) { x.State = SwitchPlaced }); err != nil {
				return err
			}
			continue
		}
		staged, err := r.takeBack(root, it)
		if err != nil {
			return err
		}
		if err := r.requeue(it, staged); err != nil {
			return err
		}
		r.step("back " + it.WorkshopID)
	}
	return r.a.updateSwitchQueue(func(q *switchQueue) error {
		if q.Next != "" && q.Next == acfHash(raw) {
			q.Written = q.Next
		}
		q.Next = ""
		return nil
	})
}

// takeBack returns a copy Steam's list does not name to the staging folder. Files another
// program changed or added stay where they are. staged: the prepared copy is whole again.
func (r *SwitchRunner) takeBack(root string, it SwitchItem) (staged bool, err error) {
	from, to := filepath.Join(root, it.WorkshopID), filepath.Join(r.a.switchStage(root), it.WorkshopID)
	if source.IsLink(from) || source.IsLink(root) {
		return false, nil
	}
	whole := func(dir string) bool {
		stamp, err := switchStamp(dir)
		return err == nil && stamp == it.Stamp
	}
	if pathGone(to) {
		if pathGone(from) || !whole(from) {
			return false, nil
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return false, err
		}
		if err := r.rename(from, to); err != nil {
			return false, os.RemoveAll(from) // RimArcho's own unchanged copy: it is made again
		}
		return true, nil
	}
	// The copy path: the prepared files are still in the staging folder, so only their
	// counterparts were made here.
	if !pathGone(from) {
		if err := removeCounterparts(from, to); err != nil {
			return false, err
		}
	}
	return whole(to), nil
}

// removeCounterparts deletes from dir what like also has, then the folders left empty.
func removeCounterparts(dir, like string) error {
	var made []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		if source.IsLink(p) || pathGone(filepath.Join(like, rel)) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		made = append(made, p)
		return nil
	})
	if err != nil {
		return err
	}
	for _, p := range slices.Backward(made) {
		// Remove, not RemoveAll: a folder with somebody else's file stays
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			if st, e := os.Lstat(p); e == nil && st.IsDir() {
				continue
			}
			return err
		}
	}
	return nil
}

// withdraw takes placed copies out again while Steam is still closed: when the player
// cancels, and when RimArcho closes. With RimArcho closed nobody would subscribe at Steam's
// start and Steam would delete the copies; staged, they are ready for the next exit and
// Steam's list is as Steam wrote it. A list somebody changed since is left alone.
func (r *SwitchRunner) withdraw(ctx context.Context) error {
	a := r.a
	q, err := a.switchQueue()
	if err != nil {
		return err
	}
	ours := slices.DeleteFunc(q.in(SwitchPlaced), func(it SwitchItem) bool { return it.Cached })
	if len(ours) == 0 && len(q.in(SwitchPlacing)) == 0 || !r.offline() {
		return nil
	}
	unlock, err := a.lockHandoff(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	path := scan.ACFPathFor(q.Root)
	release := accounts.Lock(path)
	defer release()
	if err := r.settlePlacing(q.Root); err != nil {
		return err
	}
	if q, err = a.switchQueue(); err != nil {
		return err
	}
	raw, err := os.ReadFile(path)
	if err != nil || q.Written == "" || acfHash(raw) != q.Written {
		return err
	}
	before, err := os.ReadFile(q.Backup)
	if err != nil {
		return err
	}
	err = a.updateSwitchQueue(func(q *switchQueue) error {
		for i := range q.Items {
			if q.Items[i].State == SwitchPlaced && !q.Items[i].Cached {
				q.Items[i].State = SwitchPlacing
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	r.step("withdrawing")
	now, err := os.ReadFile(path)
	if err == nil && r.offline() && bytes.Equal(now, raw) {
		if err := writeFileAtomic(path, before); err != nil {
			return errors.Join(err, r.settlePlacing(q.Root))
		}
		r.step("unlisted")
	}
	return r.settlePlacing(q.Root)
}

// dropStage deletes the staging copies of the queue's copies that match, and the staging
// folder once it is empty.
func (r *SwitchRunner) dropStage(q *switchQueue, match func(SwitchItem) bool) {
	if q.Root == "" {
		return
	}
	stage := r.a.switchStage(q.Root)
	if source.IsLink(stage) {
		return
	}
	for _, it := range q.Items {
		if _, err := revisionNumber(it.WorkshopID); err == nil && match(it) {
			_ = os.RemoveAll(filepath.Join(stage, it.WorkshopID))
		}
	}
	_ = os.Remove(stage)
	if up := filepath.Dir(stage); up != r.a.LocalDir() {
		_ = os.Remove(up) // RimArcho\ on the Workshop's drive, unless it holds more
	}
}

// prepare copies one queued Mod to the staging folder and verifies the copy against the
// current Workshop revision. A lost connection waits and tries again; a copy that is not the
// current revision leaves the queue.
func (r *SwitchRunner) prepare(ctx context.Context, root string, it SwitchItem, now scan.ACFItem) error {
	a := r.a
	src, err := a.switchSource(it)
	if err != nil {
		return err
	}
	if src == "" {
		return r.gone(it)
	}
	stage := a.switchStage(root)
	dir := filepath.Join(stage, it.WorkshopID)
	if source.IsLink(stage) || source.IsLink(dir) || source.Within(stage, root) {
		return fmt.Errorf("unexpected staging folder %s", stage)
	}
	size, files, err := seedTree(ctx, src, "", nil)
	if err != nil {
		return r.later(ctx, it, err)
	}
	if now.Size > 0 && now.Size != size {
		return r.leave(it, SwitchNotCurrent)
	}
	free := a.FreeSpace
	if free == nil {
		free = DiskFree
	}
	if n := free(stage); n >= 0 && n < size+switchSpare {
		return r.leave(it, SwitchNoSpace)
	}
	if err := errors.Join(os.RemoveAll(dir), os.MkdirAll(dir, 0o755)); err != nil {
		return r.later(ctx, it, err)
	}
	r.step("staging " + it.WorkshopID)
	if _, _, err := seedTree(ctx, src, dir, func(string) {}); err != nil {
		return r.later(ctx, it, err)
	}
	stamp, err := switchStamp(dir)
	if err != nil {
		return r.later(ctx, it, err)
	}
	pin, err := revisionNumber(now.Manifest)
	if err != nil {
		return r.leave(it, SwitchUnlisted)
	}
	rec, err := r.Verify(ctx, dir, it.WorkshopID, pin)
	if err != nil {
		return r.later(ctx, it, err)
	}
	if rec.Manifest != pin || rec.Damaged != 0 || rec.Files != files || rec.Bytes != size || size <= 0 {
		_ = os.RemoveAll(dir)
		return r.leave(it, SwitchNotCurrent)
	}
	r.step("verified " + it.WorkshopID)
	return r.setItem(it.WorkshopID, SwitchQueued, func(x *SwitchItem) {
		x.State, x.Manifest, x.Updated, x.Size, x.Stamp = SwitchStaged, now.Manifest, now.TimeUpdated, size, stamp
		x.Attempts, x.NextAttempt = 0, 0
	})
}

// switchSpare is the free space a prepared copy must leave on the drive.
const switchSpare = 1 << 30

// later keeps a copy queued after a step that may work another time (no connection, a file
// in use), with growing pauses. A stopped pass is no attempt.
func (r *SwitchRunner) later(ctx context.Context, it SwitchItem, why error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	r.lastErr = why
	return r.setItem(it.WorkshopID, it.State, func(x *SwitchItem) {
		x.Attempts++
		x.NextAttempt = r.a.Now().Add(min(30*time.Minute, time.Minute<<min(x.Attempts-1, 5))).Unix()
	})
}
