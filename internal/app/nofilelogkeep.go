package app

import (
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/fileop"
)

// The player's own 1.7 logs around a -NoFileLog start (03 §6.3). A 1.7 game started with
// -NoFileLog (a pack, a Game Config with its own data folder started directly, a test run)
// still writes a short stub to the default folder's Logs/Player.log when it exits, and moves
// the player's Player.log to Player-prev.log: the player's last real log is pushed out by a
// run that was not theirs. Before such a start RimArcho keeps a copy of both files; once the
// game has exited (or at the next read of the logs, when RimArcho did not see the exit) it
// puts them back where a stub took their place. A real run since then is left alone.

// keptLogsDir holds the copies, in RimArcho's data directory (02 §1).
func (a *App) keptLogsDir() string { return filepath.Join(a.Home, "kept-game-logs") }

// keepDefaultLogs copies the default Logs/ folder's Player.log and Player-prev.log before a
// -NoFileLog start of e's game. A copy kept from an earlier start is put back first, so the
// copy is always of the player's own logs.
func (a *App) keepDefaultLogs(e *env.Environment) error {
	if e == nil || !isWaylith(e) {
		return nil
	}
	keptLogsMu.Lock()
	defer keptLogsMu.Unlock()
	if err := a.restoreKeptLogs(e); err != nil {
		return err
	}
	dir := a.waylithLogDir(e)
	keep := a.keptLogsDir()
	// A run that may still be going, or another installation's recovery.
	if exists(filepath.Join(keep, "from")) {
		return nil
	}
	if err := fileop.RemoveAll(keep); err != nil {
		return err
	}
	marked := false
	for _, name := range []string{"Player.log", "Player-prev.log"} {
		src := filepath.Join(dir, name)
		if fi, err := os.Stat(src); err != nil || fi.IsDir() || noFileLogStub(src) {
			continue
		}
		if !marked {
			if err := fileop.MkdirAll(keep, 0o755); err != nil {
				return err
			}
			marked = true
		}
		if err := copyKeptLog(src, filepath.Join(keep, name)); err != nil {
			return err
		}
	}
	if !marked {
		return nil
	}
	// Last: copies without it are not complete and are made again.
	return fileop.WriteFile(filepath.Join(keep, "from"), []byte(dir), 0644)
}

var keptLogsMu sync.Mutex

// restoreDefaultLogs puts the kept logs back once the -NoFileLog run has ended, which its
// stub (written at exit) shows:
//   - Player.log is the stub: the kept Player.log and Player-prev.log go back;
//   - a real run came after it (Player.log newer than the kept copy, Player-prev.log the
//     stub): the kept Player.log becomes Player-prev.log, the run before that one;
//   - a real run came after it and no stub is left: nothing to put back.
//
// Otherwise (Player.log still the player's own, as kept, or gone) the run may still be going
// and the copy waits for the next start or read. A put-back copy is dropped.
func (a *App) restoreDefaultLogs(e *env.Environment) error {
	keptLogsMu.Lock()
	defer keptLogsMu.Unlock()
	return a.restoreKeptLogs(e)
}

func (a *App) restoreKeptLogs(e *env.Environment) (err error) {
	keep := a.keptLogsDir()
	defer func() {
		if err != nil {
			log.Printf("game log recovery pending in %s: %v", keep, err)
		}
	}()
	from, err := os.ReadFile(filepath.Join(keep, "from"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	dir := string(from)
	if e != nil && isWaylith(e) && !samePath(dir, a.waylithLogDir(e)) {
		return nil
	}
	cur, prev := filepath.Join(dir, "Player.log"), filepath.Join(dir, "Player-prev.log")
	keptCur, keptPrev := filepath.Join(keep, "Player.log"), filepath.Join(keep, "Player-prev.log")
	restoring := filepath.Join(keep, "restoring")
	header, err := readLogHeader(cur)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	prevHeader, err := readLogHeader(prev)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	_, curErr := os.Stat(keptCur)
	if curErr != nil && !errors.Is(curErr, os.ErrNotExist) {
		return curErr
	}
	_, prevErr := os.Stat(keptPrev)
	if prevErr != nil && !errors.Is(prevErr, os.ErrNotExist) {
		return prevErr
	}
	stub := stubHeader(cur, header)
	switch {
	case stub || exists(restoring) && sameModTime(cur, keptCur):
		if curErr == nil && stub {
			// If the second replacement fails, the stub will no longer signal a retry.
			if err := fileop.WriteFile(restoring, nil, 0644); err != nil {
				return err
			}
			if err := copyKeptLog(keptCur, cur); err != nil {
				return err
			}
		}
		if prevErr == nil {
			if err := copyKeptLog(keptPrev, prev); err != nil {
				return err
			}
		} else if stubHeader(prev, prevHeader) || sameModTime(prev, keptCur) {
			if err := fileop.Remove(prev); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	case newerFile(cur, keptCur):
		if curErr == nil && stubHeader(prev, prevHeader) {
			if err := copyKeptLog(keptCur, prev); err != nil {
				return err
			}
		}
	default:
		return nil // the run may still be going
	}
	return fileop.RemoveAll(keep)
}

func sameModTime(a, b string) bool {
	fa, err := os.Stat(a)
	if err != nil {
		return false
	}
	fb, err := os.Stat(b)
	return err == nil && fa.ModTime().Equal(fb.ModTime())
}

func exists(p string) bool { fi, err := os.Stat(p); return err == nil && !fi.IsDir() }

func copyKeptLog(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".rimarcho-tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	fileop.Done("create", tmp)
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		fileop.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		fileop.Remove(tmp)
		return err
	}
	fileop.Done("write", tmp)
	fi, err := in.Stat()
	if err != nil {
		return err
	}
	if err := os.Chtimes(tmp, fi.ModTime(), fi.ModTime()); err != nil {
		return err
	}
	return fileop.Rename(tmp, dst)
}
