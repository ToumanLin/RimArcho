package tui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// TestRule162W2FileSearchResults: 16 §2.9 "TUI" search files: the case shortcut restarts a
// nonempty search; ↓ past the last field reaches the results; right/left expand and collapse a
// file; Enter or ctrl+o opens the containing folder (no viewer); Esc in the results
// returns to the editor.
func TestRule162W2FileSearchResults(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	for _, mod := range ix.Mods {
		if mod.Name == "Alpha" {
			e.WriteFile(filepath.Join(ix.ModDir(mod), "Defs", "ThingDefs", "multi.xml"), "<Defs>\n<li>zz_multi</li>\n<li>zz_multi</li>\n</Defs>\n")
		}
	}
	m := direct(t, e, 160, 40)
	var dirs []string
	m.opts.OpenDir = func(d string) error { dirs = append(dirs, d); return nil }
	runAlias(m, "search files")
	key(m, runes("zz_multi"))
	key(m, tea.KeyMsg{Type: tea.KeyEnter})
	if len(m.fs.rows) == 0 || m.fs.running {
		t.Fatalf("no results: %+v", m.fs.rows)
	}
	seq := m.fs.seq
	key(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("c"), Alt: true})
	if !m.fs.cs || m.fs.seq == seq {
		t.Fatal("alt+c did not restart the search")
	}
	for i := 0; i < 3; i++ {
		key(m, tea.KeyMsg{Type: tea.KeyDown})
	}
	if !m.fs.results || m.fs.editing {
		t.Fatalf("↓ past mods: results %v editing %v", m.fs.results, m.fs.editing)
	}
	rows := len(m.fs.rows)
	press(m, "right")
	if len(m.fs.rows) <= rows {
		t.Fatalf("right did not expand: %d rows", len(m.fs.rows))
	}
	press(m, "left")
	if len(m.fs.rows) != rows {
		t.Fatalf("left did not collapse: %d rows", len(m.fs.rows))
	}
	press(m, "enter")
	key(m, tea.KeyMsg{Type: tea.KeyCtrlO})
	if len(dirs) != 2 || dirs[0] != dirs[1] || !strings.EqualFold(filepath.Base(dirs[0]), "ThingDefs") {
		t.Fatalf("opened %q", dirs)
	}
	text := screen(m)
	if strings.Contains(text, "match 1 of") {
		t.Fatalf("a viewer is drawn:\n%s", text)
	}
	press(m, "esc")
	if m.tab != tabList {
		t.Fatalf("esc in the results: tab %d", m.tab)
	}
}
