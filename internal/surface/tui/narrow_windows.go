package tui

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32                      = windows.NewLazySystemDLL("kernel32.dll")
	procCreateConsoleScreenBuffer = kernel32.NewProc("CreateConsoleScreenBuffer")
	procSetConsoleCursorPosition  = kernel32.NewProc("SetConsoleCursorPosition")
)

// wideRunes writes each rune to a screen buffer that is never shown and reports those that
// moved the cursor by two cells: the answer depends on the console's font, so only the
// console knows it. nil without a console.
func wideRunes(rs []rune) map[rune]bool {
	h, _, _ := procCreateConsoleScreenBuffer.Call(windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, 0, 1 /* CONSOLE_TEXTMODE_BUFFER */, 0)
	buf := windows.Handle(h)
	if buf == windows.InvalidHandle {
		return nil
	}
	defer windows.CloseHandle(buf)
	wide := map[rune]bool{}
	for _, r := range rs {
		s := windows.StringToUTF16(string(r))
		var n uint32
		var info windows.ConsoleScreenBufferInfo
		procSetConsoleCursorPosition.Call(uintptr(buf), 0)
		if windows.WriteConsole(buf, unsafe.SliceData(s), uint32(len(s)-1), &n, nil) != nil ||
			windows.GetConsoleScreenBufferInfo(buf, &info) != nil {
			return nil
		}
		if info.CursorPosition.X == 2 {
			wide[r] = true
		}
	}
	return wide
}
