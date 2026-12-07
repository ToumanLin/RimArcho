package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// rule16214w3fSettings is the TUI's settings panel text, one line each.
func rule16214w3fSettings(t *testing.T) ([]string, *model) {
	t.Helper()
	e, _ := fixture(t)
	view.SetLang("en")
	m := New(Options{App: e.App}).(*model)
	m.Init()
	m.palRun("settings")(m)
	if m.panel == nil {
		t.Fatal("no settings panel")
	}
	return strings.Split(strings.Join(m.panel.lines, "\n"), "\n"), m
}

// 16 §2.14: the TUI's settings show the window's groups in the window's order (About, then
// the Game Config groups, then the rest), each section one step in under its group.
func TestRule16214W3fTUISettingsGroupOrder(t *testing.T) {
	lines, m := rule16214w3fSettings(t)
	groups := view.SettingsPage(m.app, m.st)
	groups = slices.Insert(groups, 1, view.EnvGroups(m.app, m.st)...)
	// a group's title is the only line not indented
	var want, got []string
	for _, g := range groups {
		want = append(want, g.Title)
	}
	at := map[string]int{}
	for i, l := range lines {
		if l != "" && !strings.HasPrefix(l, " ") {
			got = append(got, l)
			at[l] = i
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("groups %q, want %q", got, want)
	}
	for _, g := range groups {
		for _, s := range g.Sections {
			if !slices.Contains(lines[at[g.Title]:], "  "+s.Title) {
				t.Fatalf("section %q is not one step in under %q", s.Title, g.Title)
			}
		}
	}
}

// 16 §2.14 "About › author": the TUI prints each of the author's links in full.
func TestRule16214W3fTUIAuthorLinksInFull(t *testing.T) {
	lines, _ := rule16214w3fSettings(t)
	text := strings.Join(lines, "\n")
	for _, l := range view.AuthorGroup().Author.Links {
		if !strings.Contains(text, l.Label+": "+l.URL) {
			t.Errorf("author link %q not printed in full", l.URL)
		}
	}
}
