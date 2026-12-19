package gametest

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32            = windows.NewLazySystemDLL("user32.dll")
	procCreateDesktop = user32.NewProc("CreateDesktopW")
	procCloseDesktop  = user32.NewProc("CloseDesktop")
)

// hiddenProcess is a game started on a desktop of its own: Windows shows a desktop's windows
// only while it is the input desktop, and RimArcho never switches to it, so the game's window
// never appears on the player's screen nor takes the focus (20 §2). The game still renders, so
// its own screenshots work.
type hiddenProcess struct {
	mu      sync.Mutex // serialize Kill with handle retirement, never with the blocking wait
	pid     int
	handle  windows.Handle
	desktop uintptr
	copied  chan struct{}
	out     *os.File
	once    sync.Once
	code    int
	exited  bool
}

func (p *hiddenProcess) Pid() int      { return p.pid }
func (p *hiddenProcess) Exited() bool  { return p.exited }
func (p *hiddenProcess) ExitCode() int { return p.code }

func (p *hiddenProcess) Kill() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.exited {
		return os.ErrProcessDone
	}
	err := windows.TerminateProcess(p.handle, 1)
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		var code uint32
		if windows.GetExitCodeProcess(p.handle, &code) == nil && code != 259 { // STILL_ACTIVE
			return os.ErrProcessDone // it had exited already
		}
	}
	return err
}

func (p *hiddenProcess) Wait() error {
	_, err := windows.WaitForSingleObject(p.handle, windows.INFINITE)
	var code uint32
	if err == nil {
		err = windows.GetExitCodeProcess(p.handle, &code)
	}
	// As exec.Cmd.WaitDelay: a child that inherited the output pipe must not hold the run.
	select {
	case <-p.copied:
	case <-time.After(time.Second):
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.once.Do(func() {
		p.out.Close()
		windows.CloseHandle(p.handle)
		procCloseDesktop.Call(p.desktop)
	})
	p.code, p.exited = int(code), true
	return err
}

// os.Process.Kill can race a voluntary exit between duplicating the handle
// and calling TerminateProcess. Only the latter call has this exit semantics.
func terminateAfterExit(err error) bool {
	var call *os.SyscallError
	return errors.As(err, &call) && call.Syscall == "TerminateProcess" && errors.Is(call.Err, windows.ERROR_ACCESS_DENIED)
}

// startHidden starts cmd on a new desktop, its output into cmd.Stdout, and returns the
// desktop's name.
func startHidden(cmd *exec.Cmd) (Process, string, error) {
	name := fmt.Sprintf("ArchoTestRun-%d-%d", os.Getpid(), time.Now().UnixNano()%1e9)
	name16, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, "", err
	}
	desk, _, callErr := procCreateDesktop.Call(uintptr(unsafe.Pointer(name16)), 0, 0, 0, windows.GENERIC_ALL, 0)
	if desk == 0 {
		return nil, "", fmt.Errorf("gametest: create hidden desktop: %w", callErr)
	}
	p, err := createOnDesktop(cmd, name16, desk)
	if err != nil {
		procCloseDesktop.Call(desk)
		return nil, "", err
	}
	return p, name, nil
}

func createOnDesktop(cmd *exec.Cmd, desktop *uint16, desk uintptr) (*hiddenProcess, error) {
	app, err := windows.UTF16PtrFromString(cmd.Path)
	if err != nil {
		return nil, err
	}
	line, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(cmd.Args))
	if err != nil {
		return nil, err
	}
	var dir *uint16
	if cmd.Dir != "" {
		if dir, err = windows.UTF16PtrFromString(cmd.Dir); err != nil {
			return nil, err
		}
	}
	env := cmd.Env
	if env == nil {
		env = os.Environ()
	}
	block, err := envBlock(env)
	if err != nil {
		return nil, err
	}
	// Only the output pipe and NUL are inherited (as os/exec does, under its fork lock).
	syscall.ForkLock.Lock()
	defer syscall.ForkLock.Unlock()
	sa := &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), InheritHandle: 1}
	var r, w windows.Handle
	if err := windows.CreatePipe(&r, &w, sa, 0); err != nil {
		return nil, err
	}
	defer windows.CloseHandle(w)
	windows.SetHandleInformation(r, windows.HANDLE_FLAG_INHERIT, 0)
	out := os.NewFile(uintptr(r), "game output")
	nul16, _ := windows.UTF16PtrFromString("NUL")
	nul, err := windows.CreateFile(nul16, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, sa, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		out.Close()
		return nil, err
	}
	defer windows.CloseHandle(nul)
	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		out.Close()
		return nil, err
	}
	defer attrs.Delete()
	handles := []windows.Handle{w, nul}
	if err := attrs.Update(windows.PROC_THREAD_ATTRIBUTE_HANDLE_LIST, unsafe.Pointer(&handles[0]), uintptr(len(handles))*unsafe.Sizeof(handles[0])); err != nil {
		out.Close()
		return nil, err
	}
	si := &windows.StartupInfoEx{
		StartupInfo: windows.StartupInfo{
			Desktop:    desktop,
			Flags:      windows.STARTF_USESTDHANDLES | windows.STARTF_USESHOWWINDOW,
			ShowWindow: 4, // SW_SHOWNOACTIVATE
			StdInput:   nul, StdOutput: w, StdErr: w,
		},
		ProcThreadAttributeList: attrs.List(),
	}
	si.Cb = uint32(unsafe.Sizeof(*si))
	const detachedProcess = 0x00000008 // no console, as a visible run (detach)
	flags := uint32(windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_UNICODE_ENVIRONMENT | detachedProcess)
	var pi windows.ProcessInformation
	if err := windows.CreateProcess(app, line, nil, nil, true, flags, &block[0], dir, &si.StartupInfo, &pi); err != nil {
		out.Close()
		return nil, err
	}
	windows.CloseHandle(pi.Thread)
	p := &hiddenProcess{pid: int(pi.ProcessId), handle: pi.Process, desktop: desk, copied: make(chan struct{}), out: out}
	dst := cmd.Stdout
	if dst == nil {
		dst = io.Discard
	}
	go func() {
		io.Copy(dst, out)
		close(p.copied)
	}()
	return p, nil
}

// envBlock is a Unicode environment block: "k=v\0" entries and a final "\0".
func envBlock(env []string) ([]uint16, error) {
	var b []uint16
	for _, kv := range env {
		if strings.IndexByte(kv, 0) >= 0 {
			return nil, fmt.Errorf("gametest: environment entry with NUL")
		}
		b = append(b, windows.StringToUTF16(kv)...) // ends in NUL
	}
	if len(b) == 0 {
		b = append(b, 0)
	}
	return append(b, 0), nil
}

// steamLibraryLoaded names a Steam library loaded in the process, or "": an offline run stops
// at once when one appears (20 §2).
func steamLibraryLoaded(pid int) string {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPMODULE|windows.TH32CS_SNAPMODULE32, uint32(pid))
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(snap)
	var me windows.ModuleEntry32
	me.Size = uint32(unsafe.Sizeof(me))
	for err = windows.Module32First(snap, &me); err == nil; err = windows.Module32Next(snap, &me) {
		switch name := strings.ToLower(windows.UTF16ToString(me.Module[:])); name {
		case "steam_api64.dll", "steam_api.dll", "steamclient64.dll", "steamclient.dll":
			return name
		}
	}
	return ""
}
