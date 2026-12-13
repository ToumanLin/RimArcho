package tui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// rule163Pos is the cursor's place in the focused list.
func rule163Pos(m *model) int { return m.current().pos }

// rule163Tags are the tags of the mod named name, in whichever list has it.
func rule163Tags(t *testing.T, m *model, name string) []string {
	t.Helper()
	for k := range m.cols {
		for _, it := range m.cols[k].items {
			if it.name == name {
				return it.tags
			}
		}
	}
	t.Fatalf("no %s in the lists", name)
	return nil
}

// 16 §3.2, §3.3 (TUI): 1–4 jump to the areas; ←→ and h l step to the neighbouring area
// without wrapping; ↑↓ and j k move the cursor; ← from the detail returns to the list it
// shows; g opens the tags row and G does nothing; the arrows never change the list
// (16 §3.1 rule 1).
func TestRule163TUIAreasAndArrows(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	m := direct(t, e, 160, 40)
	before := activeNames(t, e)
	for a := 1; a <= 3; a++ {
		press(m, string(rune('0'+a)))
		if m.area() != a || m.detailFocus {
			t.Fatalf("%d: area %d", a, m.area())
		}
	}
	press(m, "4")
	if !m.detailFocus || m.focus != cStaging {
		t.Fatalf("4: detail %v focus %d", m.detailFocus, m.focus)
	}
	press(m, "right")
	if !m.detailFocus {
		t.Fatal("→ from the detail wrapped or left it")
	}
	press(m, "left")
	if m.detailFocus || m.focus != cStaging {
		t.Fatalf("← from the detail: detail %v focus %d, want the list it shows", m.detailFocus, m.focus)
	}
	press(m, "1")
	press(m, "left")
	if m.area() != 1 {
		t.Fatalf("← from area 1 wrapped to %d", m.area())
	}
	press(m, "l")
	if m.area() != 2 {
		t.Fatalf("l: area %d", m.area())
	}
	press(m, "h")
	if m.area() != 1 {
		t.Fatalf("h: area %d", m.area())
	}
	press(m, "2")
	press(m, "home")
	press(m, "j")
	if m.col().cursor != 1 {
		t.Fatalf("j: cursor %d", m.col().cursor)
	}
	press(m, "k")
	press(m, "up")
	if m.col().cursor != 0 {
		t.Fatalf("k, ↑ at the top: cursor %d (no wrap)", m.col().cursor)
	}
	press(m, "end")
	press(m, "down")
	if m.col().cursor != len(m.col().view)-1 {
		t.Fatalf("↓ at the end: cursor %d (no wrap)", m.col().cursor)
	}
	tab, area, cur := m.tab, m.area(), m.col().cursor
	press(m, "G")
	if m.tab != tab || m.area() != area || m.col().cursor != cur || m.tags != nil || m.popupName() != "" {
		t.Fatalf("G did something: tab %d area %d cursor %d popup %q", m.tab, m.area(), m.col().cursor, m.popupName())
	}
	press(m, "g")
	if m.tags == nil {
		t.Fatal("g did not open the tags row")
	}
	press(m, "esc")
	for _, k := range []string{"up", "down", "left", "right", "up", "left", "down", "right", "right"} {
		press(m, k)
	}
	if got := activeNames(t, e); got != before {
		t.Fatalf("arrows changed the list: %s, was %s", got, before)
	}
}

// 16 §3.4 (TUI): shift+↓ extends a contiguous selection, ctrl+space and v toggle, plain
// and ctrl arrows keep it, esc clears it, so does changing list area; ctrl+a selects the
// displayed (filtered) rows. After an action g keeps the selection, space clears it (the
// rows leave), J/K in Enabled keep it.
func TestRule163TUISelection(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	m := direct(t, e, 160, 40)
	press(m, "2")
	press(m, "home")
	pressAll(m, "shift+down", "shift+down")
	if m.selCount() != 3 {
		t.Fatalf("shift+↓ twice: %d selected", m.selCount())
	}
	pressAll(m, "up", "ctrl+down")
	if m.selCount() != 3 {
		t.Fatalf("plain and ctrl arrows dropped the selection: %d", m.selCount())
	}
	press(m, "esc")
	if m.selCount() != 0 {
		t.Fatal("esc kept the selection")
	}
	press(m, "home")
	press(m, "ctrl+space")
	press(m, "down")
	press(m, "v")
	if m.selCount() != 2 {
		t.Fatalf("ctrl+space, v: %d selected", m.selCount())
	}
	press(m, "v")
	if m.selCount() != 1 {
		t.Fatalf("v again: %d selected", m.selCount())
	}
	press(m, "left")
	if m.selCount() != 0 {
		t.Fatal("changing list area kept the selection")
	}

	// J in Enabled and g keep the selection
	cursorOn(t, m, "Alpha")
	press(m, "v")
	press(m, "J")
	if m.selCount() != 1 {
		t.Fatalf("J dropped the selection: %d", m.selCount())
	}
	press(m, "g")
	typeIn(m, "kept")
	press(m, "enter")
	if m.selCount() != 1 || m.tags != nil {
		t.Fatalf("g + enter: %d selected, bar open %v", m.selCount(), m.tags != nil)
	}
	press(m, "esc")
	cursorOn(t, m, "Alpha")
	press(m, "v")
	press(m, "t")
	if m.selCount() != 0 {
		t.Fatalf("t kept the selection: %d", m.selCount())
	}

	// ctrl+a takes only the rows a search leaves; space enables them and clears the selection
	press(m, "1")
	press(m, "/")
	typeIn(m, "Beta")
	press(m, "enter")
	m.update(tea.KeyMsg{Type: tea.KeyCtrlA})
	if m.selCount() != 1 || !m.marked[m.current().id] {
		t.Fatalf("ctrl+a with a search: %d selected", m.selCount())
	}
	press(m, "space")
	if m.selCount() != 0 {
		t.Fatalf("space kept the selection: %d", m.selCount())
	}
	if !strings.Contains(activeNames(t, e), "Beta") {
		t.Fatalf("space did not enable Beta: %s", activeNames(t, e))
	}
}

// 16 §3.2 (TUI): the position line names the focused area, the cursor's place, "filtered"
// with a search, the selection count and the open overlay; the detail and the full details
// say the Mod; it shows on the screen while the status line is empty.
func TestRule163TUIPositionLine(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	m := direct(t, e, 160, 40)
	press(m, "2")
	press(m, "home")
	if got := m.position(); got != "Enabled  1 / 3" {
		t.Fatalf("position %q", got)
	}
	m.status = ""
	if !strings.Contains(screen(m), "Enabled  1 / 3") {
		t.Fatalf("the position line is not on the screen:\n%s", screen(m))
	}
	press(m, "v")
	press(m, "down")
	if got := m.position(); got != "Enabled  2 / 3  selected 1" {
		t.Fatalf("with a selection: %q", got)
	}
	press(m, "g")
	if got := m.position(); !strings.HasSuffix(got, " › Tags") {
		t.Fatalf("with the tags row: %q", got)
	}
	press(m, "esc")
	press(m, "esc")
	press(m, "/")
	typeIn(m, "a")
	press(m, "enter")
	if got := m.position(); !strings.HasPrefix(got, "Enabled  ") || !strings.Contains(got, T("Filtered")) {
		t.Fatalf("with a search: %q", got)
	}
	if m.bar.typing || !m.bar.active() {
		t.Fatalf("enter ends the input and keeps the search: typing %v active %v", m.bar.typing, m.bar.active())
	}
	press(m, "esc")
	if m.bar.active() {
		t.Fatal("esc kept the search")
	}
	press(m, "3")
	press(m, "/")
	if !m.editing || m.bar.typing {
		t.Fatalf("Staging's / is its own search: editing %v bar %v", m.editing, m.bar.typing)
	}
	press(m, "esc")
	press(m, "@")
	if got := m.position(); !strings.HasPrefix(got, "Diagnostics") {
		t.Fatalf("Can it run: %q", got)
	}
	press(m, "$")
	cursorOn(t, m, "Alpha")
	press(m, "4")
	if got := m.position(); !strings.HasPrefix(got, "Details  Alpha") {
		t.Fatalf("detail focused: %q", got)
	}
	press(m, "left")
	press(m, "enter")
	if got := m.position(); !strings.HasPrefix(got, "Enabled › Alpha (2 / 3)") {
		t.Fatalf("full details: %q", got)
	}
}

// 16 §3.5 (TUI): J/K move the object one place, alt+J/alt+K ten (alt+j/k too); tab on the
// list does not change areas.
func TestRule163TUIMoveKeys(t *testing.T) {
	t.Parallel()
	_, m := v3Fixture(t)
	cursorOn(t, m, "P001")
	at := rule163Pos(m)
	m.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("J"), Alt: true})
	if got := rule163Pos(m); got != at+10 {
		t.Fatalf("alt+J: %d → %d", at, got)
	}
	m.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("k"), Alt: true})
	if got := rule163Pos(m); got != at {
		t.Fatalf("alt+k: %d, want %d", got, at)
	}
	press(m, "J")
	if got := rule163Pos(m); got != at+1 {
		t.Fatalf("J: %d, want %d", got, at+1)
	}
	press(m, "K")
	if got := rule163Pos(m); got != at {
		t.Fatalf("K: %d, want %d", got, at)
	}
	area := m.area()
	m.update(tea.KeyMsg{Type: tea.KeyTab})
	if m.area() != area {
		t.Fatalf("tab changed the area %d → %d", area, m.area())
	}
}

// 16 §3.5 (TUI): shift+1…8 arrive as !@#$%^&* and visit the sidebar's pages; tab visits the
// sibling subpages (Mod library cycles); i toggles the technical details.
func TestRule163TUIPageKeys(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	m := direct(t, e, 160, 40)
	for _, c := range []struct {
		key string
		tab int
	}{{"!", tabHome}, {"@", tabProblems}, {"$", tabList}, {"^", tabLibrary}} {
		press(m, c.key)
		if m.tab != c.tab {
			t.Fatalf("%s: tab %d, want %d", c.key, m.tab, c.tab)
		}
	}
	for _, want := range []int{tabChanges, tabSubscribe, tabSearch, tabLibrary} {
		updatePage(m, tea.KeyMsg{Type: tea.KeyTab})
		if m.tab != want {
			t.Fatalf("tab in the library: %d, want %d", m.tab, want)
		}
	}
	press(m, "$")
	tech := m.detailTech
	press(m, "i")
	if m.detailTech == tech {
		t.Fatal("i did not toggle the technical details")
	}
	press(m, "i")
	if m.detailTech != tech {
		t.Fatal("i twice")
	}
}

// 16 §3.5 (TUI): shift+1…8 leave a page the TUI shows as a panel (game log's chooser,
// packs, texture optimisation, games) as they leave any other page; esc is not needed first
// (Linux VM round 2026-12-10, bug 4).
func TestRule163TUIPageKeysOverPanels(t *testing.T) {
	t.Parallel()
	e, _ := v3Fixture(t)
	e.WriteFile(filepath.Join(e.UserData, "Player.log"), "RimWorld 1.6.4633 rev1261\n") // game log has a log to choose
	m := direct(t, e, 160, 40)
	for _, from := range []string{"#", "%", "&", "*"} {
		for _, to := range []struct {
			key string
			tab int
		}{{"!", tabHome}, {"@", tabProblems}, {"^", tabLibrary}} {
			press(m, "$")
			press(m, from)
			if m.panel == nil || m.panel.nav != navKeys[from] {
				t.Fatalf("%s: no page panel", from)
			}
			press(m, to.key)
			if m.panel != nil || m.tab != to.tab {
				t.Fatalf("%s then %s: tab %d, panel %v; want tab %d and no panel", from, to.key, m.tab, m.panel != nil, to.tab)
			}
		}
	}
	// a page panel to another page panel
	press(m, "%")
	press(m, "#")
	if m.panel == nil || m.panel.nav != 3 {
		t.Fatal("packs then shift+3: not the game log's chooser")
	}
}

// 16 §3.8 (TUI): the tags row: ✎ type… sits left of the first candidate and typing goes
// there; a tag only some selected Mods have shows [~x] and enter gives it to all; one all
// have shows [✓x] and enter removes it; enter keeps the selection. Tags are player data:
// u does not undo them and the status offers no undo.
func TestRule163TUITagRow(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	e.MustRun("tag", "add", "pkg:tester.a", "x")
	m := direct(t, e, 160, 40)
	m.reload()
	cursorOn(t, m, "Alpha")
	press(m, "J") // an undoable change before the tags
	cursorOn(t, m, "Alpha")
	press(m, "v")
	cursorOn(t, m, "Harmony")
	press(m, "v")
	press(m, "g")
	if m.tags == nil || len(m.tags.cands) == 0 {
		t.Fatal("no tags row")
	}
	press(m, "left")
	if m.tags.sel != -1 {
		t.Fatalf("← from the first candidate: %d, want the input", m.tags.sel)
	}
	press(m, "right")
	x := -1
	for i, c := range m.tags.cands {
		if c.tag == "x" {
			x = i
		}
	}
	for m.tags.sel < x {
		press(m, "right")
	}
	if line := m.tagBarLine(150); !strings.Contains(line, "[~x]") {
		t.Fatalf("some have x: %q", line)
	}
	press(m, "enter")
	if m.selCount() != 2 {
		t.Fatalf("enter dropped the selection: %d", m.selCount())
	}
	if a, h := rule163Tags(t, m, "Alpha"), rule163Tags(t, m, "Harmony"); !strings.Contains(strings.Join(a, ","), "x") || !strings.Contains(strings.Join(h, ","), "x") {
		t.Fatalf("[~x] enter: Alpha %v Harmony %v", a, h)
	}
	if strings.Contains(m.status, "u ") {
		t.Fatalf("the status offers an undo for tags: %q", m.status)
	}
	press(m, "u")
	if h := rule163Tags(t, m, "Harmony"); !strings.Contains(strings.Join(h, ","), "x") {
		t.Fatalf("u undid a tag: Harmony %v", h)
	}
	if m.selCount() != 2 {
		t.Fatalf("u dropped the selection: %d", m.selCount())
	}
	press(m, "g")
	for i, c := range m.tags.cands {
		if c.tag == "x" {
			x = i
		}
	}
	press(m, "right")
	typeIn(m, "q")
	if m.tags.sel != -1 || m.tags.input != "q" {
		t.Fatalf("typing went to %d %q, want the input", m.tags.sel, m.tags.input)
	}
	pressKey(m, tea.KeyBackspace)
	for m.tags.sel < x {
		press(m, "right")
	}
	if line := m.tagBarLine(150); !strings.Contains(line, "[✓x]") {
		t.Fatalf("all have x: %q", line)
	}
	press(m, "enter")
	if a := rule163Tags(t, m, "Alpha"); strings.Contains(strings.Join(a, ","), "x") {
		t.Fatalf("[✓x] enter did not remove x: %v", a)
	}
}

// 16 §3.1 (TUI editor): at most 3 esc presses return to the base state: the detail first,
// then the selection, then the filters.
func TestRule163TUIEscToBase(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	m := direct(t, e, 160, 40)
	press(m, "2")
	press(m, "/")
	typeIn(m, "a")
	press(m, "enter")
	press(m, "home")
	press(m, "shift+down")
	press(m, "4")
	if !m.detailFocus || m.selCount() == 0 || !m.bar.active() {
		t.Fatalf("not built: detail %v selected %d filters %v", m.detailFocus, m.selCount(), m.bar.active())
	}
	for i := 0; ; i++ {
		if atBase(m, tabList) && !m.bar.active() {
			break
		}
		if i == 3 {
			t.Fatalf("not back after 3 esc: detail %v selected %d filters %v", m.detailFocus, m.selCount(), m.bar.active())
		}
		press(m, "esc")
	}
}
