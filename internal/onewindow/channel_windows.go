package onewindow

import (
	"fmt"
	"net"
	"strings"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

// A named pipe: a Unix socket could not be bound in %TEMP% on a development machine
// (WSAEINVAL, Windows 11 26300, 2026-12-27), and a pipe leaves nothing behind.

func address(home string) string {
	return `\\.\pipe\RimArcho-window-` + key(strings.ToLower(home))
}

func dial(addr string) (net.Conn, error) {
	wait := answerIn
	return winio.DialPipe(addr, &wait)
}

// listen fails when another process has the pipe. Only this user may connect, whether either
// side runs as administrator or not.
func listen(addr string) (net.Listener, error) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	return winio.ListenPipe(addr, &winio.PipeConfig{SecurityDescriptor: fmt.Sprintf("D:P(A;;GA;;;%s)", u.User.Sid)})
}

var allowSetForegroundWindow = windows.NewLazySystemDLL("user32.dll").NewProc("AllowSetForegroundWindow")

// allowForeground lets another process take the foreground: Windows gives it only to the
// process the player used last, which is this one, and only flashes the task bar for others.
func allowForeground() {
	const anyProcess = 0xFFFFFFFF // ASFW_ANY
	allowSetForegroundWindow.Call(anyProcess)
}
