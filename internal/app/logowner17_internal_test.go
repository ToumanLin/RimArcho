package app

import (
	"path/filepath"
	"runtime"
	"testing"
)

// 06 §4: the game folder of a Waylith header's Command: line.
func TestWaylithCommandRoot(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows paths")
	}
	for line, want := range map[string]string{
		`Command:   D:\SteamLibrary\steamapps\common\RimWorld\RimWorld.dll`:                               `D:\SteamLibrary\steamapps\common\RimWorld`,
		`Command:   c:\program files (x86)\steam\steamapps\common\RimWorld\RimWorld.dll -quicktest`:       `c:\program files (x86)\steam\steamapps\common\RimWorld`,
		`Command:   C:\Games\RimWorld 1.7\RimWorld.dll -savedatafolder=C:\U\x -logfile C:\U\x\Player.log`: `C:\Games\RimWorld 1.7`,
		`Command:   C:\x\dotnet.exe D:\Games\RimWorld\RimWorld.dll`:                                       `D:\Games\RimWorld`,
		`Command:   "C:\Games\RimWorld\RimWorld.exe" -quicktest`:                                          `C:\Games\RimWorld`,
		`Command:   C:\Games\RimWorld\RimWorld.dll.bak`:                                                   ``,
		`Command:   D:\Games\RimWorld\RimWorld.dll -logfile D:\Other\RimWorld.exe`:                        `D:\Games\RimWorld`,
		`Command:   \\nas\games\RimWorld 1.7\RimWorld.dll -quicktest`:                                     `\\nas\games\RimWorld 1.7`,
		`Command:   RimWorld.dll`: ``,
		`Version:   1.7.5028.893`: ``,
	} {
		header := "=== Waylith log ===\nVersion:   1.7.5028.893\n" + line + "\r\n\n2026-12-03 15:52:13.000  INFO [Verse] Command: Z:\\Mod\\RimWorld.dll\n"
		if got := waylithCommandRoot([]byte(header)); got != filepath.Clean(want) && !(want == "" && got == "") {
			t.Errorf("%s: %q, want %q", line, got, want)
		}
	}
}
