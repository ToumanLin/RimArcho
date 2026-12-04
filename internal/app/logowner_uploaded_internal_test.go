package app

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// 06 §1, §4 (review of the V2 fixes): a 1.7 log HugsLib uploaded has HugsLib's own lines
// first, so the Waylith banner is far below line 50. Its header is still read, as it was
// anywhere in the 64 KiB head before; a 1.6 Unity log that quotes the banner still has none.
func TestWaylithHeaderBelowHugsLibPreface(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows paths")
	}
	var pre strings.Builder
	pre.WriteString("Log uploaded on Thursday, December 4, 2026, 10:12:03 AM\n")
	pre.WriteString("Loaded mods:\n")
	for i := 0; i < 120; i++ {
		fmt.Fprintf(&pre, "Mod %d(author.mod%d): 1.0.%d\n", i, i, i)
	}
	pre.WriteString("Active Harmony patches:\n\n")
	header := "=== Waylith log ===\nVersion:   1.7.5028.893\nCommand:   D:\\Games\\RimWorld 1.7\\RimWorld.dll -savedatafolder=C:\\U\\own\n\n"
	b := []byte(pre.String() + header + "2026-12-04 10:11:00.000  INFO [Verse] Initialized\n")
	if got := waylithCommandRoot(b); got != filepath.Clean(`D:\Games\RimWorld 1.7`) {
		t.Fatalf("game folder below HugsLib's preface: %q", got)
	}
	if d, ok := waylithHeaderData(b); !ok || d != filepath.Clean(`C:\U\own`) {
		t.Fatalf("data folder below HugsLib's preface: %q %v", d, ok)
	}
	unity := "Mono path[0] = 'D:/Games/RimWorld/RimWorldWin64_Data/Managed'\n" + pre.String() + header
	if got := waylithCommandRoot([]byte(unity)); got != "" {
		t.Fatalf("a 1.6 log quoting the banner: %q", got)
	}
}
