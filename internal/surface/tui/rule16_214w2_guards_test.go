package tui

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.14 "Changelog": the TUI's settings show the running version's heading and "N versions:
// read them in the window (archo gui) or in CHANGELOG.md", not the notes themselves.
func TestRule16214ChangelogInTheTerminal(t *testing.T) {
	view.SetLang("en")
	e, _ := fixture(t)
	m := New(Options{App: e.App}).(*model)
	m.Init()
	m.palRun("settings")(m)
	if m.panel == nil {
		t.Fatal("no settings panel")
	}
	text := strings.Join(m.panel.lines, "\n")
	c := view.ChangelogGroup().Changelog
	var current *view.ChangelogVersion
	for i := range c.Versions {
		if c.Versions[i].Current {
			current = &c.Versions[i]
		}
	}
	if current == nil || !strings.Contains(text, current.Title) {
		t.Fatalf("no current version heading:\n%s", text)
	}
	if want := view.Tf("%d versions: read them in the window (archo gui) or in CHANGELOG.md", len(c.Versions)); !strings.Contains(text, want) {
		t.Fatalf("lacks %q:\n%s", want, text)
	}
	if line, _, _ := strings.Cut(strings.TrimSpace(current.Text), "\n"); len(line) > 40 && strings.Contains(text, line) {
		t.Fatalf("the notes are in the terminal: %q", line)
	}
}
