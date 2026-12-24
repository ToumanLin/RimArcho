package app

import (
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// state-steamcmd-account: while RimArcho is attached to SteamCMD's console (to read its
// screen or type the password), a Ctrl+C or Ctrl+Break there reaches every process attached to it. The
// window has no handler of its own, so the default one ended RimArcho. It is ignored now.
func TestSteamConsoleCtrlBreakLeavesRimArchoRunning(t *testing.T) {
	// The window has no console of its own; a test binary may have one.
	procFreeConsole.Call()
	// ping outlives every try below (about 23 s in all): with 8 s it was gone before the
	// later ones, which then failed for that alone (CI, 2026-12-24); KillTree ends it.
	p, err := createSteamProcess(`C:\Windows\System32\ping.exe`, []string{"-n", "60", "127.0.0.1"}, windows.CREATE_NO_WINDOW, true)
	if err != nil {
		t.Fatal(err)
	}
	cp := p.(*consoleProcess)
	defer cp.KillTree()
	time.Sleep(300 * time.Millisecond)
	for range 2 { // each attach, not only the first
		before := steamCtrlSeen.Load()
		// a busy CI runner sometimes refuses the attach for a while ("The server is
		// currently disabled"; five tries 200 ms apart were not enough in the race job,
		// 2026-12-11); try again, waiting longer each time, before calling it a failure
		for try := 0; try < 10; try++ {
			err = inConsole(cp.Pid(), false, func() error {
				r, _, e := windows.NewLazySystemDLL("kernel32.dll").NewProc("GenerateConsoleCtrlEvent").Call(windows.CTRL_BREAK_EVENT, 0)
				if r == 0 {
					return e
				}
				time.Sleep(500 * time.Millisecond) // the event arrives on a thread of its own
				return nil
			})
			if err == nil {
				break
			}
			time.Sleep(time.Duration(200*(try+1)) * time.Millisecond)
		}
		if err != nil {
			t.Fatal(err)
		}
		if steamCtrlSeen.Load() == before {
			t.Fatal("the Ctrl+Break never arrived; the test proves nothing")
		}
	}
}
