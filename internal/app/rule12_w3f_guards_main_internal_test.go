package app

import (
	"path/filepath"
	"strings"
	"testing"
)

// 12 §4.3: the CLI and MCP text of the last-load row gives both nonzero counts with
// singular or plural nouns, the kind count, the log and the time.
func TestRule12W3FLastLoadTextSingularPlural(t *testing.T) {
	for _, tc := range []struct {
		l    SaveLoad
		want string
	}{
		{SaveLoad{Errors: 1, Kinds: 1, Log: "Player.log"}, "1 error while loading it (1 kind; Player.log)"},
		{SaveLoad{Warnings: 1, Kinds: 1, Log: "Player.log"}, "1 warning while loading it (1 kind; Player.log)"},
		{SaveLoad{Errors: 2, Warnings: 3, Kinds: 4, Log: "Player.log"}, "2 errors and 3 warnings while loading it (4 kinds; Player.log)"},
	} {
		if got := tc.l.text(); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
	if got := (&SaveLoad{Errors: 1, Kinds: 1, Log: filepath.Join("x", "Player.log")}).text(); !strings.Contains(got, "; Player.log") {
		t.Errorf("log not named by its file: %q", got)
	}
}
