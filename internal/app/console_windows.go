package app

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// os/exec supplies NUL for nil streams and sets STARTF_USESTDHANDLES. A new
// console instead needs Windows to create its own input and screen buffers. The sign-in
// window is tracked in a job like a Workshop run: SteamCMD that updates itself hands the
// console to a child and exits, and the sign-in is not over until that child is (11 §3).
func startConsole(exe string, args []string) (SteamCMDProc, error) {
	return createSteamProcess(exe, args, newConsole, true)
}

// newConsole is the flag that gives SteamCMD a console of its own. Tests replace it with
// CREATE_NO_WINDOW: still a console to read from and type into, but no window. With Windows
// Terminal as the default terminal, each visible console a test opened stayed on the screen
// as an error tab once its stub exited (17 §4).
var newConsole uint32 = windows.CREATE_NEW_CONSOLE

// callerConsole reports whether stdin and stdout are a console the player can type into.
// The GUI has none; `archo mcp` has pipes that carry the protocol (14 §1).
func callerConsole() bool {
	var mode uint32
	return windows.GetConsoleMode(windows.Handle(os.Stdin.Fd()), &mode) == nil &&
		windows.GetConsoleMode(windows.Handle(os.Stdout.Fd()), &mode) == nil
}

// A job owns just this invocation and descendants, including updater children.
// Assign before resuming so cancellation cannot race a spawned child.
func startWorkshopCMD(exe string, args []string, console bool) (SteamCMDProc, error) {
	flags := uint32(windows.CREATE_NO_WINDOW)
	if console {
		flags = newConsole
	}
	return createSteamProcess(exe, args, flags, true)
}

func createSteamProcess(exe string, args []string, flags uint32, tracked bool) (SteamCMDProc, error) {
	exe, err := steamCMDLaunchPath(exe)
	if err != nil {
		return nil, err
	}
	application, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return nil, err
	}
	command, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(append([]string{exe}, args...)))
	if err != nil {
		return nil, err
	}
	dir, err := windows.UTF16PtrFromString(filepath.Dir(exe))
	if err != nil {
		return nil, err
	}
	startup := windows.StartupInfo{Cb: uint32(unsafe.Sizeof(windows.StartupInfo{}))}
	if flags&newConsole != 0 {
		// The window's title carries the password hints (11 §3); SteamCMD keeps it.
		if t := consoleTitle.Load(); t != nil && *t != "" {
			if title, err := windows.UTF16PtrFromString(*t); err == nil {
				startup.Title = title
			}
		}
	}
	var job windows.Handle
	if tracked {
		job, err = windows.CreateJobObject(nil, nil)
		if err != nil {
			return nil, err
		}
		limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
		limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
		if _, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
			windows.CloseHandle(job)
			return nil, err
		}
		flags |= windows.CREATE_SUSPENDED
	}
	var info windows.ProcessInformation
	if err := windows.CreateProcess(application, command, nil, nil, false, flags, nil, dir, &startup, &info); err != nil {
		if job != 0 {
			windows.CloseHandle(job)
		}
		return nil, err
	}
	if tracked {
		err = windows.AssignProcessToJobObject(job, info.Process)
		if err == nil {
			_, err = windows.ResumeThread(info.Thread)
		}
		if err != nil {
			windows.TerminateProcess(info.Process, 1)
			windows.CloseHandle(info.Thread)
			windows.CloseHandle(info.Process)
			windows.CloseHandle(job)
			return nil, err
		}
	}
	windows.CloseHandle(info.Thread)
	return &consoleProcess{handle: info.Process, job: job}, nil
}

type consoleProcess struct {
	mu     sync.Mutex
	handle windows.Handle
	job    windows.Handle
	once   sync.Once
	err    error
}

func (p *consoleProcess) Wait() error {
	p.once.Do(func() {
		defer func() {
			p.mu.Lock()
			defer p.mu.Unlock()
			windows.CloseHandle(p.handle)
			p.handle = 0
			if p.job != 0 {
				windows.CloseHandle(p.job)
				p.job = 0
			}
		}()
		if _, err := windows.WaitForSingleObject(p.handle, windows.INFINITE); err != nil {
			p.err = err
			return
		}
		// SteamCMD can hand off to an updater child and exit. Keep the job and
		// log ownership until its descendants have finished too.
		if p.job != 0 {
			var accounting struct {
				TotalUserTime, TotalKernelTime, PeriodUserTime, PeriodKernelTime int64
				PageFaults, TotalProcesses, ActiveProcesses, TerminatedProcesses uint32
			}
			for {
				if err := windows.QueryInformationJobObject(p.job, windows.JobObjectBasicAccountingInformation, uintptr(unsafe.Pointer(&accounting)), uint32(unsafe.Sizeof(accounting)), nil); err != nil {
					p.err = err
					return
				}
				if accounting.ActiveProcesses == 0 {
					break
				}
				time.Sleep(50 * time.Millisecond)
			}
		}
		var code uint32
		p.err = windows.GetExitCodeProcess(p.handle, &code)
		if p.err == nil && code != 0 {
			p.err = processExit(code)
		}
	})
	return p.err
}

// processExit is a non-zero exit code; it keeps the code for callers that read it
// (steamCMDUpdatedItself), as exec.ExitError does.
type processExit uint32

func (e processExit) Error() string { return fmt.Sprintf("process exited with code %d", uint32(e)) }
func (e processExit) ExitCode() int { return int(e) }

func (p *consoleProcess) Kill() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.handle == 0 {
		return os.ErrProcessDone
	}
	return windows.TerminateProcess(p.handle, 1)
}

func (p *consoleProcess) KillTree() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.job == 0 {
		return os.ErrProcessDone
	}
	return windows.TerminateJobObject(p.job, 1)
}

// startWorkshopShared runs a signed-in Workshop download in this process's console (the CLI,
// App.SteamCMDShareConsole), tracked like a hidden one.
func startWorkshopShared(exe string, args []string, _ bool) (SteamCMDProc, error) {
	return createSteamProcess(exe, args, 0, true)
}

// Written is the bytes SteamCMD and its children have written so far (the job's I/O
// accounting, files and logs alike); ok is false once the job is closed. While SteamCMD
// downloads a Workshop item it writes the item's files as the chunks arrive, so the count
// moves with the download (seen 2026-12-12: 525 of 526 MB written when SteamCMD began to
// commit) though its files are preallocated and their sizes do not (GitHub #75).
func (p *consoleProcess) Written() (int64, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.job == 0 {
		return 0, false
	}
	var info struct {
		TotalUserTime, TotalKernelTime, PeriodUserTime, PeriodKernelTime int64
		PageFaults, TotalProcesses, ActiveProcesses, TerminatedProcesses uint32
		IO                                                               windows.IO_COUNTERS
	}
	if err := windows.QueryInformationJobObject(p.job, windows.JobObjectBasicAndIoAccountingInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), nil); err != nil {
		return 0, false
	}
	return int64(info.IO.WriteTransferCount), true
}
