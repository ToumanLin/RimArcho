package tui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// rule162W2Library is the TUI fixture with a second copy of Alpha (Mods/AlphaCopy) and an
// installed Chinese pack of Alpha, for a Chinese player; the library page is open.
func rule162W2Library(t *testing.T) *model {
	t.Helper()
	e := fixtureFiles(t)
	e.WriteFile(filepath.Join(e.UserData, "Config", "Prefs.xml"), "<PlayerPrefs><langFolderName>ChineseSimplified</langFolderName></PlayerPrefs>")
	e.AddWorkshop("1009", testkit.Mod{PackageID: "tester.a.zh", Name: "Alpha Chinese", LoadAfter: []string{"tester.a"},
		Files: map[string]string{"Languages/ChineseSimplified/Keyed/a.xml": "<LanguageData/>"}})
	e.CopyTree(filepath.Join(e.Workshop, "1001"), filepath.Join(e.Game, "Mods", "AlphaCopy"))
	e.MustRun("scan")
	m := direct(t, e, 160, 40)
	finishPage(m, m.openLibrary())
	return m
}

func rule162W2Line(m *model, name string) string {
	for i, x := range m.libr.flat {
		if m.libr.page.Rows[x.row].Name == name && (x.inst < 0 || x.lone) {
			return ansi.Strip(m.libRowLine(i, 150, 50))
		}
	}
	return ""
}

// TestRule162W2TUILibraryRowsAndKeys: the TUI library shows the window's default columns
// (size, state, source, used in, update date: GitHub #80), writes a translation pack under its Mod with └ as the
// window does, and has the window's gestures as keys: → opens a Mod's copies, steps onto
// them and focuses a copy's details, ← leaves the details and closes the Mod, s is the
// header's sort (the same column again reverses), C the copy's changes, R a rescan
// (16 §2.9, §9.1).
func TestRule162W2TUILibraryRowsAndKeys(t *testing.T) {
	t.Parallel()
	m := rule162W2Library(t)
	l := &m.libr
	var shown []string
	for _, c := range view.LibColumns {
		if c.Shown {
			shown = append(shown, c.Key)
		}
	}
	if strings.Join(shown, " ") != "name version state updated size source package author" {
		t.Fatalf("the window's default columns are %v", shown)
	}
	for _, r := range l.page.Rows {
		if r.Name != "Harmony" { // a lone copy in the plan: every default cell has a value
			continue
		}
		line := rule162W2Line(m, "Harmony")
		cells := r.Insts[0].LibCells
		if cells.Used == "" || cells.Size == "" {
			t.Fatalf("Harmony's cells %+v", cells)
		}
		for _, v := range []string{cells.Size, cells.State, cells.Source, cells.Used, cells.Updated} {
			if v != "" && !strings.Contains(line, v) {
				t.Errorf("Harmony's line lacks %q: %q", v, line)
			}
		}
	}
	if line := rule162W2Line(m, "Alpha Chinese"); !strings.Contains(line, "└ Alpha Chinese") {
		t.Errorf("the pack is not hung under its Mod: %q", line)
	}
	if line := rule162W2Line(m, "Beta"); strings.Contains(line, "└") {
		t.Errorf("a Mod that is no pack has └: %q", line)
	}

	libAt(t, m, "Alpha")
	alpha := l.page.Rows[l.flat[l.cursor].row].ID
	if l.open[alpha] {
		t.Fatal("Alpha starts open")
	}
	press(m, "right")
	if !l.open[alpha] {
		t.Fatal("→ did not open Alpha's copies")
	}
	press(m, "right")
	if l.flat[l.cursor].inst < 0 {
		t.Fatal("→ on an open Mod did not step onto its copies")
	}
	press(m, "right")
	if !l.detail {
		t.Fatal("→ on a copy did not focus its details")
	}
	press(m, "left")
	if l.detail {
		t.Fatal("← did not leave the details")
	}
	press(m, "left")
	press(m, "left")
	if l.open[alpha] || l.flat[l.cursor].inst >= 0 {
		t.Fatal("← ← did not close Alpha")
	}

	press(m, "s")
	if m.panel == nil || len(m.panel.choices) != len(l.page.Columns) {
		t.Fatalf("s opens no sort over the columns: %+v", m.panel)
	}
	finishPage(m, m.panel.onPick(m, m.panel.choices[m.panel.choice]))
	if l.sort != "-name" {
		t.Fatalf("the same column again: sort %q, want -name", l.sort)
	}
	m.panel = nil

	libAt(t, m, "Beta")
	press(m, "C")
	if m.tab != tabChanges || m.chg.ofName != "Beta" {
		t.Fatalf("C: tab %v of %q", m.tab, m.chg.ofName)
	}
	m.tab = tabLibrary
	if _, cmd := m.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("R")}); cmd == nil || !m.scanning {
		t.Fatal("R starts no rescan")
	}
}

// TestRule162W2TUIEmptyNoteRestoresGenerated: in the TUI library an empty note clears the
// player's text, and the next edit starts from RimArcho's generated version again (16 §2.9).
func TestRule162W2TUIEmptyNoteRestoresGenerated(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	m := direct(t, e, 140, 40)
	finishPage(m, m.openLibrary())
	libAt(t, m, "Beta")
	i, _ := m.cursorCopy()
	generated := i.Auto
	if generated == "" {
		t.Fatal("Beta's copy has no generated note")
	}
	press(m, "n")
	if m.prompt == nil || m.prompt.text != generated {
		t.Fatalf("the first edit does not start from the generated note: %+v", m.prompt)
	}
	m.prompt.text = "mine"
	m.update(tea.KeyMsg{Type: tea.KeyEnter})
	press(m, "n")
	m.prompt.text = ""
	m.update(tea.KeyMsg{Type: tea.KeyEnter})
	press(m, "n")
	if m.prompt == nil || m.prompt.text != generated {
		t.Fatalf("after clearing, the edit does not start from the generated note: %+v", m.prompt)
	}
}
