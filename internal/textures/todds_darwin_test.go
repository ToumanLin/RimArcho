package textures

import (
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// 17 §2.2: the macOS todds is pinned like the upstream releases (an https URL on
// RimArcho's own GitHub releases, a size and a SHA-256) and is offered only on Apple
// silicon once it is hosted.
func TestMacToddsPinned(t *testing.T) {
	if !strings.HasPrefix(ToddsZipURL, "https://github.com/ToumanLin/RimArcho/releases/download/") || ToddsZipSize <= 0 ||
		!regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(ToddsZipSHA256) {
		t.Fatal(ToddsZipURL, ToddsZipSize, ToddsZipSHA256)
	}
	if ToddsRunsHere() != (ToddsMacHosted && runtime.GOARCH == "arm64") {
		t.Fatal("offered while not hosted, or not on Apple silicon")
	}
}
