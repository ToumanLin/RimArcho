package app_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// 16 §2.16.1 W08: the uninstall script waits for the process (about 1 s a check, 300 tries)
// before deleting, retries each target about every 1 s up to 10 times and records leftovers.
func TestRule162161FBUninstallScriptWaitsAndRetries(t *testing.T) {
	t.Parallel()
	x := app.AfterExit{Dirs: []string{`C:\d`}, Files: []string{`C:\f.exe`}}
	s := app.AfterExitScript(x, 4242, `C:\log.txt`)
	for _, want := range []string{
		`if %n% geq 300 goto gone`,      // 300 tries
		`ping.exe" -n 2 127.0.0.1 >nul`, // about 1 s between tries
		`for /l %%i in (1,1,10) do if exist "C:\d" (rd /s /q`,
		`for /l %%i in (1,1,10) do if exist "C:\f.exe" (del /f /q`,
		`echo left: "C:\d">>"C:\log.txt"`,
		`echo left: "C:\f.exe">>"C:\log.txt"`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("script lacks %q:\n%s", want, s)
		}
	}
}
