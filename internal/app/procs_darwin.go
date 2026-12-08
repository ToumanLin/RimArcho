package app

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"

	"github.com/ToumanLin/RimArcho/internal/source"
)

// macOS has no /proc: the process table comes from sysctl (kern.proc.*), and a process's
// program from kern.procargs2, which starts with the path it was started from. That path
// stays readable after the file is deleted, as Linux's "(deleted)" link does.

const darwinZombie = 5 // SZOMB in <sys/proc.h>

// darwinProc is one process: its pid, owner, short name, start time and state.
type darwinProc struct {
	pid     int
	uid     uint32
	comm    string
	started time.Time
	zombie  bool
}

func darwinProcs() ([]darwinProc, error) {
	list, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil, err
	}
	out := make([]darwinProc, 0, len(list))
	for i := range list {
		p := &list[i]
		if p.Proc.P_pid <= 0 {
			continue
		}
		// the name ends at the first NUL: the kernel leaves older bytes after it
		comm := p.Proc.P_comm[:]
		if i := bytes.IndexByte(comm, 0); i >= 0 {
			comm = comm[:i]
		}
		out = append(out, darwinProc{
			pid:     int(p.Proc.P_pid),
			uid:     p.Eproc.Ucred.Uid,
			comm:    string(comm),
			started: time.Unix(p.Proc.P_starttime.Sec, int64(p.Proc.P_starttime.Usec)*1000),
			zombie:  p.Proc.P_stat == darwinZombie,
		})
	}
	return out, nil
}

// darwinExe is the program process pid was started from. Other users' processes are
// unreadable (EINVAL or EPERM).
func darwinExe(pid int) (string, error) {
	b, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return "", err
	}
	if len(b) < 5 {
		return "", errors.New("short process arguments")
	}
	b = b[4:] // argc
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	if len(b) == 0 {
		return "", errors.New("no program path")
	}
	return string(b), nil
}

func toolIdle(_ string, dir string) error {
	procs, err := darwinProcs()
	if err != nil {
		return fmt.Errorf("cannot check whether the tool in %s is in use: %w", dir, err)
	}
	root := realOrAbs(dir)
	self := uint32(os.Geteuid())
	for _, p := range procs {
		if p.zombie || p.pid == os.Getpid() {
			continue
		}
		exe, err := darwinExe(p.pid)
		if err == nil && filepath.IsAbs(exe) {
			if source.Within(resolvedPath(exe), root) {
				return errors.New("tool is in use; close it before updating or removing it")
			}
			continue
		}
		if p.uid != self {
			continue // another user's process: unreadable, as on Windows and Linux
		}
		// A same-user process whose program cannot be read (or was started by a relative
		// path) blocks replacement when its name is one of the tool's files.
		match, nameErr := darwinToolName(dir, p.comm)
		if nameErr != nil {
			return fmt.Errorf("cannot check whether the tool in %s is in use: %w", dir, nameErr)
		}
		if match {
			return errors.New("tool is in use; close it before updating or removing it")
		}
	}
	return nil
}

// resolvedPath resolves the links in p's nearest existing ancestor: a deleted program's
// path still compares with the resolved tool folder (/var is /private/var).
func resolvedPath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	d := filepath.Dir(p)
	if d == p {
		return p
	}
	return filepath.Join(resolvedPath(d), filepath.Base(p))
}

// darwinToolName: comm holds at most 16 bytes (MAXCOMLEN) of the program's name.
func darwinToolName(dir, comm string) (bool, error) {
	if comm == "" {
		return false, nil
	}
	match := false
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		name := entry.Name()
		if len(name) > 16 {
			name = name[:16]
		}
		if !entry.IsDir() && name == comm {
			match = true
			return fs.SkipAll
		}
		return nil
	})
	return match, err
}

// processStart is when process pid started, in microseconds since 1970 (0: unknown), and
// whether it still runs. A task owner compares the value exactly (16 §2.16).
func processStart(pid uint32) (int64, bool) {
	if pid == 0 {
		return 0, false
	}
	p, err := unix.SysctlKinfoProc("kern.proc.pid", int(pid))
	if err != nil || p.Proc.P_pid != int32(pid) {
		err := unix.Kill(int(pid), 0)
		return 0, err == nil || errors.Is(err, unix.EPERM)
	}
	t := p.Proc.P_starttime
	return t.Sec*1_000_000 + int64(t.Usec), p.Proc.P_stat != darwinZombie
}

// archoProcesses lists the running archo and rimarcho processes of this user; other
// users' programs are unreadable and not listed, as on Windows.
func archoProcesses() []*GameRun {
	procs, err := darwinProcs()
	if err != nil {
		return nil
	}
	var out []*GameRun
	for _, p := range procs {
		if p.zombie {
			continue
		}
		exe, err := darwinExe(p.pid)
		if err != nil {
			continue
		}
		if name := filepath.Base(exe); name != "archo" && name != "rimarcho" && name != "RimArcho" {
			continue
		}
		out = append(out, &GameRun{PID: p.pid, Exe: exe, Started: p.started})
	}
	return out
}
