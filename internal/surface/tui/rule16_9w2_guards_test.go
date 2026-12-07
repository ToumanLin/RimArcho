package tui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/bbcode"
	"github.com/ToumanLin/RimArcho/internal/lanzou"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// writeRule169w2 writes a synthetic file.
func writeRule169w2(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// rule169w2Panel is the open panel's text.
func rule169w2Panel(t *testing.T, m *model) string {
	t.Helper()
	if m.panel == nil {
		t.Fatal("no panel is open")
	}
	return strings.Join(m.panel.lines, "\n")
}

// 16 §9.1: a download-page update needs new files chosen in the window; the TUI leaves it
// out and names `archo subscribe update --from`.
func TestRule169DownloadPageUpdateNamesFrom(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	m := direct(t, e, 120, 30)
	if cmd := m.updatePending([]view.PendingUpdate{{Kind: app.LibPage, Ref: "page:colony", Name: "Colony"}}); cmd != nil {
		t.Fatal("a download page alone started an update")
	}
	if !strings.Contains(m.status, "archo subscribe update --from <zip|folder>") || !strings.Contains(m.status, "window") {
		t.Fatalf("status %q", m.status)
	}
}

// 16 §9.1: Mod settings is a text panel: each settings file with its window title and at
// most 10 stored values ("… N" for the rest), and `archo mod-settings <ref>` for the rest.
func TestRule169ModSettingsPanelTenValues(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	var vals strings.Builder
	for i := 1; i <= 12; i++ {
		fmt.Fprintf(&vals, "<key%02d>%d</key%02d>", i, i, i)
	}
	path := filepath.Join(dir, "Mod_1001_AMod.xml")
	writeRule169w2(t, path, "<SettingsBlock><ModSettings>"+vals.String()+"</ModSettings></SettingsBlock>")
	l := &app.ModSettingsList{Config: dir, Mods: []app.ModSettingsMod{{Instance: "i1", Name: "Alpha", Folder: "1001",
		Files: []app.ModSettingsFile{{Class: "AMod", Title: "Alpha options", File: "Mod_1001_AMod.xml", Path: path, Exists: true}}}}}
	text := modSettingsText(l)
	shown := 0
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "  key") {
			shown++
		}
	}
	if shown != 10 || !strings.Contains(text, "  … 2\n") || !strings.Contains(text, "“Alpha options”") || !strings.HasSuffix(text, ": archo mod-settings <ref>\n") {
		t.Fatalf("%d values shown:\n%s", shown, text)
	}
}

// 16 §9.1: Background tasks is a read-only text panel grouped running, queued, today,
// yesterday, earlier, one row per task with view.TaskStatus's failure reason.
func TestRule169TasksPanelGroups(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	m := direct(t, e, 120, 30)
	ts := m.taskList()
	failed := ts.Begin(view.TaskSelfCheck, "RimArcho", nil)
	ts.Finish(failed, app.TaskFailed, "the release page did not answer")
	ts.Begin(view.TaskSourceDecompile, "14 mods", nil)
	m.showTasks()
	text := rule169w2Panel(t, m)
	run, today := strings.Index(text, "running\n"), strings.Index(text, "\ntoday\n")
	if m.panel.title != T("background tasks") || run != 0 || today < 0 || !strings.Contains(text[today:], "the release page did not answer") {
		t.Fatalf("%q:\n%s", m.panel.title, text)
	}
	if m.panel.choices != nil || m.panel.onEnter != nil || m.panel.keys != nil {
		t.Fatal("the tasks panel acts on tasks")
	}
}

// 16 §9.1: Update RimArcho is a text panel like the window's row: version, release notes,
// and after a failed automatic download the Lanzou share, `o` to open it and
// `:update --from <zip>`; enter installs.
func TestRule169UpdatePanel(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the install action is Windows-only")
	}
	t.Parallel()
	e, _ := fixture(t)
	e.App.SelfVersion = "1.0.10"
	b, _ := json.Marshal(app.SelfUpdate{Checked: e.App.Now().UTC(), State: "new version available", Manual: "1.0.11",
		Release: &selfupdate.Release{Version: "1.0.11", Notes: "Fixes the colony.", Page: "https://example.invalid/r/1.0.11", Mirror: true,
			Zip: selfupdate.Asset{Name: selfupdate.ZipName("1.0.11", "windows", "amd64")}}})
	if err := e.App.Store.SetMeta("self-update", string(b)); err != nil {
		t.Fatal(err)
	}
	m := direct(t, e, 120, 30)
	m.selfUpdatePanel()
	text := rule169w2Panel(t, m)
	for _, want := range []string{"RimArcho 1.0.10", "1.0.11", "Fixes the colony.", lanzou.DefaultShareURL, lanzou.DefaultPassword, ":update --from <", "o: open the download page", "enter: install"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in:\n%s", want, text)
		}
	}
	if m.panel.onEnter == nil || m.panel.keys["o"] == nil {
		t.Fatal("enter or o does nothing")
	}
}

// 16 §9.2, §9.4: ui.tui.theme is auto, dark or light; auto follows the terminal's answer
// (dark when it says so); `config set ui.tui.theme` and `config set ui.icons` take effect at
// once, without a restart.
func TestRule169ThemeAndIconsAtOnce(t *testing.T) {
	oldDark, oldIc := darkTerminal, ic
	t.Cleanup(func() { darkTerminal, ic = oldDark, oldIc; applyPalette(darkPalette) })
	darkTerminal = func() bool { return false }
	SetTheme("auto")
	if cText != lightPalette.text {
		t.Fatal("auto on a light terminal is not light")
	}
	darkTerminal = func() bool { return true }
	SetTheme("")
	if cText != darkPalette.text {
		t.Fatal("the default on a dark terminal is not dark")
	}
	e, _ := fixture(t)
	m := direct(t, e, 120, 30)
	runLine(t, m, "config set ui.tui.theme light")
	if cText != lightPalette.text {
		t.Fatal("config set ui.tui.theme light did not apply at once")
	}
	runLine(t, m, "config set ui.tui.theme dark")
	if cText != darkPalette.text {
		t.Fatal("config set ui.tui.theme dark did not apply at once")
	}
	runLine(t, m, "config set ui.icons nerd")
	if ic != nerdIcons {
		t.Fatal("config set ui.icons nerd did not apply at once")
	}
	runLine(t, m, "config set ui.icons compat")
	if ic != compatIcons {
		t.Fatal("config set ui.icons compat did not apply at once")
	}
}

// 16 §9.3: links are not clickable; their domain follows the link text, unless the text
// already shows it.
func TestRule169LinkDomainAfterText(t *testing.T) {
	t.Parallel()
	got := ansi.Strip(strings.Join(wrapSpans([]bbcode.Span{{Text: "See "}, {Text: "the wiki", Link: "https://example.com/wiki"}}, 60, sText), "\n"))
	if !strings.Contains(got, "the wiki (example.com)") {
		t.Fatalf("%q", got)
	}
	got = ansi.Strip(strings.Join(wrapSpans([]bbcode.Span{{Text: "example.com/wiki", Link: "https://example.com/wiki"}}, 60, sText), "\n"))
	if strings.Contains(got, "(example.com)") {
		t.Fatalf("domain repeated: %q", got)
	}
}

// 16 §9.6: the hint line shows at most 7 pairs; when they do not fit it drops pairs from the
// middle, so the first action and "? all keys" stay.
func TestRule169HintsDropFromMiddle(t *testing.T) {
	t.Parallel()
	pairs := [][2]string{{"a", "first"}, {"b", "second"}, {"c", "third"}, {"d", "fourth"}, {"e", "fifth"}, {"f", "sixth"}, {"g", "seventh"}, {"?", "all keys"}}
	wide := ansi.Strip((&model{w: 300}).hintRender(pairs, ""))
	if !strings.Contains(wide, "f sixth") || strings.Contains(wide, "seventh") || !strings.HasSuffix(wide, "? all keys") {
		t.Fatalf("7 pairs: %q", wide)
	}
	narrow := ansi.Strip((&model{w: 34}).hintRender(pairs, ""))
	if !strings.HasPrefix(narrow, "a first") || !strings.HasSuffix(narrow, "? all keys") || strings.Contains(narrow, "fourth") {
		t.Fatalf("narrow: %q", narrow)
	}
}

// 16 §9.6: at 80×24 every screen keeps its body, status and hint lines: 24 lines, none wider
// than 80, row 2 blank, the body from row 3, the hint line last; the navigation row is in its
// digit form at 80 columns.
func TestRule169EveryScreenAt80x24(t *testing.T) {
	t.Parallel()
	e, _ := v3Fixture(t)
	e.WriteFile(filepath.Join(e.UserData, "Player.log"), "RimWorld 1.6.4633 rev1261\n")
	wideNav := ansi.Strip(strings.Split(direct(t, e, 200, 40).View(), "\n")[0])
	nav := ansi.Strip(strings.Split(direct(t, e, 80, 24).View(), "\n")[0])
	if name := T("mod library"); !strings.Contains(wideNav, name) || strings.Contains(nav, name) {
		t.Fatalf("navigation row at 200 %q, at 80 %q", wideNav, nav)
	}
	for _, s := range escPages {
		t.Run(s.name, func(t *testing.T) {
			m := direct(t, e, 80, 24)
			s.setup(m)
			lines := strings.Split(m.View(), "\n")
			if len(lines) != 24 {
				t.Fatalf("%d lines", len(lines))
			}
			body := false
			for i, l := range lines {
				if w := lipgloss.Width(l); w > 80 {
					t.Fatalf("line %d is %d cells", i, w)
				}
				if i >= bodyTop && i < 22 && strings.TrimSpace(ansi.Strip(l)) != "" {
					body = true
				}
			}
			if m.menu == nil && !m.cmdOn && strings.TrimSpace(ansi.Strip(lines[2])) != "" {
				t.Fatalf("row 2 is not blank: %q", ansi.Strip(lines[2]))
			}
			if !body || strings.TrimSpace(ansi.Strip(lines[23])) == "" {
				t.Fatalf("body %v, hint line %q:\n%s", body, ansi.Strip(lines[23]), ansi.Strip(m.View()))
			}
		})
	}
}

// 16 §9.1: the editor's filter bar spans the full width (its toggle at the right edge), not
// one column, because the Disabled column cannot fit the filters.
func TestRule169FilterBarFullWidth(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	m := direct(t, e, 160, 30)
	if len(m.layout().slots) < 2 {
		t.Fatalf("not a multi-column layout: %+v", m.layout())
	}
	line := ansi.Strip(strings.Split(m.View(), "\n")[bodyTop])
	if lipgloss.Width(line) != 160 || !strings.HasSuffix(line, `\ filter`) {
		t.Fatalf("filter bar %d cells: %q", lipgloss.Width(line), line)
	}
}

// 16 §9.1: in Can it run, l picks a log (the current Player.log among the choices) and enter
// reads it, back on Can it run.
func TestRule169LogChooser(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	e.WriteFile(filepath.Join(e.UserData, "Player.log"), "RimWorld 1.6.4633 rev1261\n")
	m := direct(t, e, 120, 30)
	m.tab = tabProblems
	m.loadProblems()
	press(m, "l")
	if m.panel == nil || len(m.panel.choices) == 0 || !strings.HasSuffix(m.panel.choices[0], "Player.log") {
		t.Fatalf("l: panel %+v", m.panel)
	}
	press(m, "enter")
	if m.panel != nil || m.tab != tabProblems || !strings.Contains(m.status, T("the log is read")) {
		t.Fatalf("enter: tab %d, status %q", m.tab, m.status)
	}
}
