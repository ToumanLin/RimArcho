package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRule1629w3rSettingsReadAtMost5000Values guards 16 §2.9: ReadSettingsFile reads at
// most 5,000 values of one file.
func TestRule1629w3rSettingsReadAtMost5000Values(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	b.WriteString("<SettingsBlock><ModSettings Class=\"Big.Settings\">")
	for i := 0; i < 5003; i++ {
		fmt.Fprintf(&b, "<v%d>1</v%d>", i, i)
	}
	b.WriteString("</ModSettings></SettingsBlock>")
	sc, err := parseSettings(strings.NewReader(b.String()))
	if err != nil || len(sc.Values) != 5000 {
		t.Fatalf("values read: %d %v, want 5000", len(sc.Values), err)
	}
}

// TestRule1629w3rKeyedLabelBounds guards 16 §2.9: a stored key is named from a Keyed entry
// only when the key has at least 4 letters and the text at most 120 characters and one line.
func TestRule1629w3rKeyedLabelBounds(t *testing.T) {
	t.Parallel()
	keyed := map[string]string{
		"Mod_abc":     "Short key",
		"Mod_speed":   "Speed",
		"Mod_long":    strings.Repeat("x", 121),
		"Mod_lines":   "two\nlines",
		"Mod_okayish": strings.Repeat("y", 120),
	}
	for key, want := range map[string]bool{"abc": false, "speed": true, "long": false, "lines": false, "okayish": true} {
		if _, ok := keyedLabel(keyed, key); ok != want {
			t.Errorf("%s named: %v, want %v", key, ok, want)
		}
	}
}

// TestRule1629w3rChangelogInRootOrAbout guards 16 §2.9: a shipped changelog (Changelog,
// Changes, release notes…, .md or .txt) is found in the Mod's folder, else in About/.
func TestRule1629w3rChangelogInRootOrAbout(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(rel string) {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("## 1.0\n- first\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("About/Changes.txt")
	if got := changelogFile(dir); got != "About/Changes.txt" {
		t.Fatalf("About/ changelog: %q", got)
	}
	write("CHANGELOG.md")
	if got := changelogFile(dir); got != "CHANGELOG.md" {
		t.Fatalf("the folder's own changelog comes first: %q", got)
	}
}
