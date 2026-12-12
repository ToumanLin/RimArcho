package tui

import (
	"strings"
	"testing"
)

// 16 §4.3 item 6 (#72): the TUI's details cover [spoiler] text with a dim ░ per cell (a wide
// character takes two), spaces kept so it wraps as the text would, and no key opens it; the
// text around it and [strike] outside it show as before.
func TestRule16SpoilerCoveredInTheTUI(t *testing.T) {
	t.Parallel()
	got := strings.Join(rule164W3BLines("before [spoiler]the boss dies \u7ed3\u5c40[/spoiler] after [strike]old[/strike] [spoiler][url=https://example.invalid/x]link[/url][/spoiler]", 80, false), "\n")
	if strings.Contains(got, "boss") || strings.Contains(got, "\u7ed3\u5c40") || strings.Contains(got, "example.invalid") || strings.Contains(got, "link") {
		t.Errorf("spoiler text shows: %q", got)
	}
	if want := "  before ░░░ ░░░░ ░░░░ ░░░░ after old ░░░░"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
