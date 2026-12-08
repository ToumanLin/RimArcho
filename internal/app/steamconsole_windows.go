package app

import (
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// SteamCMD's console, read and typed into (11 §3 "Password prompt"). A process without a
// console of its own (the window) attaches to SteamCMD's console for each look; a process
// that shares its console with SteamCMD (the CLI) uses its own. A process that owns a
// console it does not share (the TUI) never detaches from it: AttachConsole fails with
// ERROR_ACCESS_DENIED and RimArcho leaves the prompt to the player.

var (
	kernel32Console           = windows.NewLazySystemDLL("kernel32.dll")
	procAttachConsole         = kernel32Console.NewProc("AttachConsole")
	procFreeConsole           = kernel32Console.NewProc("FreeConsole")
	procReadConsoleOutput     = kernel32Console.NewProc("ReadConsoleOutputCharacterW")
	procWriteConsoleInputW    = kernel32Console.NewProc("WriteConsoleInputW")
	procGetConsoleOutputCP    = kernel32Console.NewProc("GetConsoleOutputCP")
	procSetConsoleCtrlHandler = kernel32Console.NewProc("SetConsoleCtrlHandler")
)

// terminalStart: a console run gets a console window of its own (startConsole).
func (a *App) terminalStart(start steamStart) steamStart { return start }

// consoleMu: attaching is process-wide, one console at a time.
var consoleMu sync.Mutex

// errOwnConsole: this process has a console of its own; it is not given up.
var errOwnConsole = errors.New("this process has its own console")

// hasConsole: this process is attached to a console (GetConsoleOutputCP fails without one).
func hasConsole() bool {
	r, _, _ := procGetConsoleOutputCP.Call()
	return r != 0
}

// inConsole runs f with SteamCMD's console (pid) as this process's console.
func inConsole(pid uint32, shared bool, f func() error) error {
	consoleMu.Lock()
	defer consoleMu.Unlock()
	if shared {
		return f()
	}
	if r, _, err := procAttachConsole.Call(uintptr(pid)); r == 0 {
		// Denied also while pid is exiting, as when an updated SteamCMD hands its console to
		// a child: only a console of this process's own ends the watch.
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) && hasConsole() {
			return errOwnConsole
		}
		return err
	}
	// A handler set before the attach is not called for the console's events: set it each time.
	steamCtrlOnce.Do(func() { steamCtrlCallback = windows.NewCallback(steamCtrlHandler) })
	procSetConsoleCtrlHandler.Call(steamCtrlCallback, 1)
	steamAttached.Store(true)
	defer func() {
		// detach first: an event that comes before the handler goes still finds it
		procFreeConsole.Call()
		procSetConsoleCtrlHandler.Call(steamCtrlCallback, 0)
		steamAttached.Store(false)
	}()
	return f()
}

func openConsole(name string) (windows.Handle, error) {
	return windows.CreateFile(windows.StringToUTF16Ptr(name), windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
}

// steamConsoleRead returns the last lines of SteamCMD's screen, the cursor's line last.
func steamConsoleRead(pid uint32, shared bool) (lines []string, cursorY int, err error) {
	err = inConsole(pid, shared, func() error {
		h, err := openConsole("CONOUT$")
		if err != nil {
			return err
		}
		defer windows.CloseHandle(h)
		var info windows.ConsoleScreenBufferInfo
		if err := windows.GetConsoleScreenBufferInfo(h, &info); err != nil {
			return err
		}
		w, y := int(info.Size.X), int(info.CursorPosition.Y)
		first := max(0, y-40)
		n := w*(y-first) + int(info.CursorPosition.X)
		if w <= 0 || n <= 0 {
			cursorY = y
			return nil
		}
		buf := make([]uint16, n)
		var got uint32
		coord := uintptr(uint32(first) << 16) // COORD{X: 0, Y: first}
		if r, _, err := procReadConsoleOutput.Call(uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(n), coord, uintptr(unsafe.Pointer(&got))); r == 0 {
			return err
		}
		buf = buf[:got]
		for len(buf) > 0 {
			row := buf[:min(w, len(buf))]
			lines = append(lines, strings.TrimRight(string(utf16.Decode(row)), " \x00"))
			buf = buf[len(row):]
		}
		cursorY = y
		return nil
	})
	return lines, cursorY, err
}

// keyRecord is INPUT_RECORD holding a KEY_EVENT_RECORD.
type keyRecord struct {
	EventType       uint16
	_               uint16
	KeyDown         int32
	RepeatCount     uint16
	VirtualKeyCode  uint16
	VirtualScanCode uint16
	UnicodeChar     uint16
	ControlKeyState uint32
}

// steamConsoleType types s and Enter into SteamCMD's console input, then wipes the copies.
func steamConsoleType(pid uint32, shared bool, s *SteamSecret) error {
	if s.Empty() {
		return nil
	}
	return inConsole(pid, shared, func() error {
		h, err := openConsole("CONIN$")
		if err != nil {
			return err
		}
		defer windows.CloseHandle(h)
		evs := make([]keyRecord, 0, 2*len(s.b)+2)
		defer clear(evs)
		key := func(c, vk uint16) {
			evs = append(evs, keyRecord{EventType: 1, KeyDown: 1, RepeatCount: 1, VirtualKeyCode: vk, UnicodeChar: c},
				keyRecord{EventType: 1, KeyDown: 0, RepeatCount: 1, VirtualKeyCode: vk, UnicodeChar: c})
		}
		for _, c := range s.b {
			key(c, 0)
		}
		key('\r', windows.VK_RETURN)
		var n uint32
		if r, _, err := procWriteConsoleInputW.Call(uintptr(h), uintptr(unsafe.Pointer(&evs[0])), uintptr(len(evs)), uintptr(unsafe.Pointer(&n))); r == 0 {
			return err
		}
		return nil
	})
}

// Pid is a live process in the console (steamPrompts attaches to its console): the one
// started while it runs, else another of its job, such as the updated SteamCMD it handed
// the console to; 0 once none is left.
func (p *consoleProcess) Pid() uint32 {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.handle == 0 {
		return 0
	}
	if ev, err := windows.WaitForSingleObject(p.handle, 0); err == nil && ev == uint32(windows.WAIT_TIMEOUT) || p.job == 0 {
		id, _ := windows.GetProcessId(p.handle)
		return id
	}
	// JOBOBJECT_BASIC_PROCESS_ID_LIST: two counts, then the IDs.
	var list struct {
		Assigned, Listed uint32
		IDs              [16]uintptr
	}
	if err := windows.QueryInformationJobObject(p.job, windows.JobObjectBasicProcessIdList, uintptr(unsafe.Pointer(&list)), uint32(unsafe.Sizeof(list)), nil); err != nil && !errors.Is(err, windows.ERROR_MORE_DATA) {
		return 0
	}
	// The console's host (conhost.exe, or OpenConsole.exe under Windows Terminal) is in the
	// job too, with no console to attach to.
	for _, id := range list.IDs[:min(int(list.Listed), len(list.IDs))] {
		if !consoleHost(uint32(id)) {
			return uint32(id)
		}
	}
	return 0
}

// consoleHost: process id is a console host, or cannot be looked at.
func consoleHost(id uint32) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, id)
	if err != nil {
		return true
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) != nil {
		return true
	}
	name := strings.ToLower(filepath.Base(windows.UTF16ToString(buf[:n])))
	return name == "conhost.exe" || name == "openconsole.exe"
}

// While RimArcho is attached to SteamCMD's console, a Ctrl+C or Ctrl+Break the player presses
// there, or the window being closed, is sent to every process attached to it. The window has
// no handler of its own (Go's passes the event on when nothing waits for the signal), so the
// default one would end RimArcho (state-steamcmd-account). steamCtrlHandler keeps such events
// from it while attached; at other times it passes them on. A close event cannot be refused:
// it waits there, and RimArcho, detached by then, is not ended with the console.
var (
	steamCtrlOnce     sync.Once
	steamCtrlCallback uintptr
	steamAttached     atomic.Bool
	steamCtrlSeen     atomic.Int32 // the events kept from RimArcho
)

func steamCtrlHandler(event uint32) uintptr {
	if !steamAttached.Load() {
		return 0
	}
	steamCtrlSeen.Add(1)
	switch event {
	case windows.CTRL_C_EVENT, windows.CTRL_BREAK_EVENT:
		return 1
	}
	// Returning from a close, log-off or shut-down event ends the process, so the handler
	// does not return. The console waits for its attached processes and, after its timeout
	// (about 5 s), ends those still attached; RimArcho detaches within milliseconds (inConsole
	// runs one screen read or one typing). Should Windows end it anyway, that is what the
	// default handler did at once before; this thread then only waits.
	for steamAttached.Load() {
		time.Sleep(10 * time.Millisecond) // not scheduled: waits for inConsole to detach
	}
	select {}
}
