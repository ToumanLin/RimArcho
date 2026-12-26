package l10ndata

import (
	"strings"
	"testing"
)

// Replayable is written by hand for speed; it agrees with the verb expression that says a
// wording again, on every interface text and on formats at its edges.
func TestReplayableMatchesTheVerbs(t *testing.T) {
	want := func(f string) bool { return strings.Count(f, "%") == len(verbRe.FindAllStringIndex(f, -1)) }
	formats := []string{"", "%", "%%", "a %s", "%d%%", "%[1]s %[12]q", "%[]s", "%[1", "%[1]", "%[1]f", "%.1f", "%5d", "%v%w%s", "%s %", "\u4e2d %s"}
	for k := range Locales["zh"]().Text {
		formats = append(formats, k)
	}
	for _, f := range formats {
		if Replayable(f) != want(f) {
			t.Errorf("%q: %v", f, Replayable(f))
		}
	}
}
