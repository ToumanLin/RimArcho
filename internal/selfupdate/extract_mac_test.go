package selfupdate

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// 17 §5: the macOS release zip holds RimArcho.app alone, with both programs in
// Contents/MacOS; anything beside the bundle, or a bundle without the window, is refused
// and nothing is left unpacked.
func TestExtractMacBundle(t *testing.T) {
	bundle := []zipEntry{
		{name: "RimArcho.app/Contents/Info.plist", data: "<plist/>"},
		{name: "RimArcho.app/Contents/MacOS/archo", data: "archo"},
		{name: "RimArcho.app/Contents/MacOS/RimArcho", data: "window"},
		{name: "RimArcho.app/Contents/Resources/monitor/ArchoMonitor/About/About.xml", data: "<About/>"},
	}
	for _, tc := range []struct {
		name    string
		entries []zipEntry
		want    string
	}{
		{"bundle", bundle, ""},
		{"beside the bundle", append(append([]zipEntry{}, bundle...), zipEntry{name: "README.md", data: "x"}), "unexpected top-level entry"},
		{"no window", bundle[:2], "missing program"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			zipPath := filepath.Join(dir, "archo-0.9.1-darwin-arm64.zip")
			if err := os.WriteFile(zipPath, makeZip(t, tc.entries), 0o644); err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(dir, "out")
			err := ExtractMac(zipPath, out)
			if tc.want != "" {
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatal(err)
				}
				if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
					t.Fatal("left unpacked")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(filepath.Join(out, "RimArcho.app", "Contents", "MacOS", "RimArcho"))
			if err != nil || runtime.GOOS != "windows" && info.Mode()&0o111 == 0 {
				t.Fatal("window not executable", err)
			}
		})
	}
}
