package app

import (
	"io"
	"os"
	"path/filepath"

	"github.com/ToumanLin/RimArcho/internal/env"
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
func (a *App) keepDefaultLogs(e *env.Environment) {
	if e == nil || !isWaylith(e) {
		return
	}
	a.restoreDefaultLogs(e)
	dir := a.waylithLogDir(e)
	keep := a.keptLogsDir()
	_ = os.RemoveAll(keep)
	kept := false
	for _, name := range []string{"Player.log", "Player-prev.log"} {
		src := filepath.Join(dir, name)
		if fi, err := os.Stat(src); err != nil || fi.IsDir() || noFileLogStub(src) {
			continue
		}
		if err := os.MkdirAll(keep, 0o755); err != nil {
			return
		}
		if copyKeptLog(src, filepath.Join(keep, name)) == nil {
			kept = true
		}
	}
	if kept {
		_ = os.WriteFile(filepath.Join(keep, "from"), []byte(dir), 0o644)
	}
}

// restoreDefaultLogs puts the kept logs back once the -NoFileLog run has ended, which its
// stub (written at exit) shows:
//   - Player.log is the stub: the kept Player.log and Player-prev.log go back;
//   - a real run came after it (Player.log newer than the kept copy, Player-prev.log the
//     stub): the kept Player.log becomes Player-prev.log, the run before that one;
//   - a real run came after it and no stub is left: nothing to put back.
//
// Otherwise (Player.log still the player's own, as kept, or gone) the run may still be going
// and the copy waits for the next start or read. A put-back copy is dropped.
func (a *App) restoreDefaultLogs(e *env.Environment) {
	keep := a.keptLogsDir()
	from, err := os.ReadFile(filepath.Join(keep, "from"))
	if err != nil {
		return
	}
	dir := string(from)
	if e != nil && isWaylith(e) && !samePath(dir, a.waylithLogDir(e)) {
		return // another game's default folder: its own start or read restores it
	}
	cur, prev := filepath.Join(dir, "Player.log"), filepath.Join(dir, "Player-prev.log")
	keptCur, keptPrev := filepath.Join(keep, "Player.log"), filepath.Join(keep, "Player-prev.log")
	switch {
	case exists(cur) && noFileLogStub(cur):
		if exists(keptCur) {
			_ = copyKeptLog(keptCur, cur)
		}
		if exists(keptPrev) {
			_ = copyKeptLog(keptPrev, prev)
		} else if exists(prev) && (noFileLogStub(prev) || sameModTime(prev, keptCur)) {
			_ = os.Remove(prev) // the stub, or the player's log it moved there, now back in place
		}
	case exists(cur) && newerFile(cur, keptCur) && exists(prev) && noFileLogStub(prev):
		if exists(keptCur) {
			_ = copyKeptLog(keptCur, prev)
		}
	case exists(cur) && newerFile(cur, keptCur):
		// a real run since, and the stub already gone: nothing to put back
	default:
		return // the run has not ended yet
	}
	_ = os.RemoveAll(keep)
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
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if fi, err := os.Stat(src); err == nil {
		_ = os.Chtimes(tmp, fi.ModTime(), fi.ModTime())
	}
	return os.Rename(tmp, dst)
}
