package l10ndata

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// ruleDRHeadings is the level of every Markdown heading outside fenced code, in order.
func ruleDRHeadings(t *testing.T, path string) []int {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	heading := regexp.MustCompile(`^(#{1,6}) \S`)
	var levels []int
	fenced := false
	for _, line := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
			continue
		}
		if m := heading.FindStringSubmatch(line); m != nil && !fenced {
			levels = append(levels, len(m[1]))
		}
	}
	return levels
}

// TestRuleDRUserGuidePair: docs/README: the user guide changes with player-visible features and
// its Chinese copy changes in the same commit, so the two keep the same heading structure.
func TestRuleDRUserGuidePair(t *testing.T) {
	dir := filepath.Join("..", "..", "UserGuide")
	en := ruleDRHeadings(t, filepath.Join(dir, "user-guide.md"))
	zh := ruleDRHeadings(t, filepath.Join(dir, "user-guide.zh-CN.md"))
	if len(en) < 10 {
		t.Fatalf("user-guide.md has %d headings", len(en))
	}
	if !slices.Equal(en, zh) {
		t.Fatalf("user-guide.md and user-guide.zh-CN.md differ in headings:\n en %v\n zh %v", en, zh)
	}
}
