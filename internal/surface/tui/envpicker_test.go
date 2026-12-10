package tui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// E groups the Game Configs by installation (16 §9.1): a faint heading with the game and
// its folder, then that installation's Game Configs, then + Add Game Config.
func TestEnvPickerGroupsByInstallation(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	other := e.OtherGame("other-game", "1.5.4409 rev1118")
	e.MustRun("env", "add", "legacy", "--game", other, "--saves", "own")
	e.MustRun("env", "add", "copy", "--like", "main")
	e.MustRun("env", "use", "main")
	m := direct(t, e, 160, 40)
	key(m, runes("E"))
	p := m.panel
	if p == nil || p.title != T("switch Game Config") {
		t.Fatalf("no picker: %+v", p)
	}
	game := map[string]string{}
	es, _ := e.App.Store.Envs()
	for _, x := range es {
		game[x.Name] = x.GameID
	}
	if len(p.choiceHeads) != 2 || p.choiceHeads[0] == "" {
		t.Fatalf("headings %v", p.choiceHeads)
	}
	for i := 1; i < len(p.choices)-1; i++ {
		head := p.choiceHeads[i] != ""
		if changed := game[p.choices[i]] != game[p.choices[i-1]]; changed != head {
			t.Fatalf("choice %d %q: heading %v, installation changed %v (%q)", i, p.choices[i], head, changed, p.choices)
		}
	}
	if !p.choiceCurrent[p.choice] || p.choices[p.choice] != "main" {
		t.Fatalf("cursor on %q", p.choices[p.choice])
	}
	s := screen(m)
	if !strings.Contains(s, "RimWorld 1.5") || !strings.Contains(s, "RimWorld 1.6") {
		t.Fatalf("no installation headings:\n%s", s)
	}
	// a heading is not a choice: down from the last of one installation lands on the next's first
	for p.choice = 0; p.choiceHeads[p.choice+1] == ""; p.choice++ {
	}
	press(m, "down")
	if p.choiceHeads[p.choice] == "" {
		t.Fatalf("down landed on %d %q", p.choice, p.choices[p.choice])
	}
}

// The shared-game-folder notice stays until the player acknowledges it with x: opening and
// closing the picker, or the window's Game Config page drawing it, is not reading it.
func TestEnvPickerAliasNoticeUntilAcknowledged(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	other := e.OtherGame("old-alias", "1.6.4633 rev1261")
	e.MustRun("env", "add", "legacy", "--game", other, "--saves", "own")
	legacy, _ := e.App.Store.EnvByName("legacy")
	if _, err := e.App.Store.DB.Exec("UPDATE game SET game_root=? WHERE id=?", e.Game, legacy.GameID); err != nil {
		t.Fatal(err)
	}
	m := direct(t, e, 160, 40)
	notice := Tf("these two Game Configs use the same game folder: %s", "legacy, main")
	for range 2 {
		key(m, runes("E"))
		if s := ansi.Strip(screen(m)); !strings.Contains(s, notice) || !strings.Contains(s, T("x: got it, don't show this again")) {
			t.Fatalf("no notice:\n%s", s)
		}
		press(m, "esc")
		if got := e.App.Store.Meta("notice.shared-game-folder"); got != "" {
			t.Fatalf("showing the notice marked it %q", got)
		}
	}
	key(m, runes("E"))
	key(m, runes("x"))
	if m.panel == nil || len(m.panel.lines) != 0 || len(e.App.AliasNotice()) != 0 {
		t.Fatalf("x: panel %v, notice %q", m.panel, e.App.AliasNotice())
	}
	press(m, "esc")
	key(m, runes("E"))
	if strings.Contains(ansi.Strip(screen(m)), notice) {
		t.Fatal("acknowledged notice came back")
	}
}

// No Game Config loads (no game added yet): keys that need a list or a Game Config do nothing
// and say why; quit, help, : and E still work, and help shows over the no-game screen.
func TestNoGameConfigKeys(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.Remove(e.Game) // nothing to detect: enter adds nothing (TestNoGameDetected)
	scans := 0
	m := New(Options{App: e.App, Scan: func(string) (string, error) { scans++; return "", errors.New("no game") }}).(*model)
	m.Init()
	m.update(tea.WindowSizeMsg{Width: 120, Height: 40})
	if !errors.Is(m.loadErr, app.ErrNoEnv) {
		t.Fatalf("loadErr %v", m.loadErr)
	}
	for _, k := range []tea.KeyMsg{runes("R"), runes("P"), runes("L"), runes("!"), runes("@"), runes("%"), runes("&"), runes("w"), runes("T"), runes("S"), runes("e"), runes("c"),
		{Type: tea.KeyTab}, {Type: tea.KeyF10}, {Type: tea.KeyCtrlK}, {Type: tea.KeyEnter}, {Type: tea.KeySpace, Runes: []rune(" ")}} {
		key(m, k)
		if m.panel != nil || m.pal != nil || m.tab != tabList || scans != 0 || m.status != T("No game added yet.") {
			t.Fatalf("%s: panel %v palette %v tab %d scans %d status %q", k, m.panel != nil, m.pal != nil, m.tab, scans, m.status)
		}
	}
	key(m, runes("E"))
	if m.status != T("no Game Configs yet (archo env add)") {
		t.Fatalf("E: %q", m.status)
	}
	key(m, runes("?"))
	if m.panel == nil || strings.Contains(screen(m), T("No game added yet.")) {
		t.Fatalf("help is not shown over the no-game screen:\n%s", screen(m))
	}
	press(m, "esc")
	key(m, runes(":"))
	if !m.cmdOn {
		t.Fatal(": did not open the command line")
	}
	m.update(tea.KeyMsg{Type: tea.KeyEsc})
	key(m, runes("q"))
	if !m.quitting {
		t.Fatal("q did not quit")
	}
}

// No game added, but detection finds some (16 §9): the screen lists them, enter adds them
// all (a later version on the same user data folder with its own saves) and reads their
// Mods one after another; the help names the first-run choices as config set lines.
func TestNoGameDetected(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	g17 := e.OtherGame("RimWorld 1.7", "1.7.5014 rev1300")
	e.App.Detect.ManualRoots = []string{g17}
	var scanned []string
	m := New(Options{App: e.App, Scan: func(n string) (string, error) { scanned = append(scanned, n); return "scan complete", nil }}).(*model)
	m.Init()
	m.update(tea.WindowSizeMsg{Width: 120, Height: 40})
	s := screen(m)
	for _, want := range []string{T("No game added yet."), T("RimArcho found:"), "RimWorld 1.6", "RimWorld 1.7", T("its own saves"), T("adds them and reads their Mods")} {
		if !strings.Contains(s, want) {
			t.Fatalf("no %q on the empty screen:\n%s", want, s)
		}
	}
	// The hint wraps instead of losing its end at 120 columns (VM 2026-12-06 V3 bug 11).
	if !strings.Contains(s, "yourself)") {
		t.Fatalf("the hint is cut:\n%s", s)
	}
	key(m, runes("?"))
	for _, setting := range []string{"monitor.default off", "network.fallback on|off"} {
		if m.panel == nil || !strings.Contains(strings.Join(m.panel.lines, "\n"), "archo config set "+setting) {
			t.Fatalf("the help has no config set line for %s:\n%s", setting, screen(m))
		}
	}
	press(m, "esc")
	cmd := m.noGameKey("enter")
	if cmd == nil {
		t.Fatal("enter did nothing")
	}
	m.update(cmd())
	if strings.Join(scanned, ",") != "1.6,1.7" || m.loadErr != nil || m.envName != "1.6" {
		t.Fatalf("scanned %v, loadErr %v, env %q", scanned, m.loadErr, m.envName)
	}
	envs, _ := e.App.Store.Envs()
	if len(envs) != 2 {
		t.Fatalf("envs %d", len(envs))
	}
}

// TestRule16NoGameDetectedLeavesOutAFolderThatCannotStart: a found folder with the game's
// data but none of its programs is marked "no game program here" on the empty screen, as the
// window's guide marks it, and enter leaves it out; with only such folders, enter adds
// nothing and says how to choose one (16 §9; 1.1.11 VM round V3, Bug 7).
func TestRule16NoGameDetectedLeavesOutAFolderThatCannotStart(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	stray := filepath.Join(e.Root, "Stray", "RimWorld")
	e.WriteFile(filepath.Join(stray, "Version.txt"), "1.6.4633 rev1261")
	e.WriteFile(filepath.Join(stray, "Data", "Core", "About", "About.xml"), "<ModMetaData><packageId>ludeon.rimworld</packageId><name>Core</name></ModMetaData>")
	e.App.Detect.ManualRoots = []string{stray}
	var scanned []string
	m := New(Options{App: e.App, Scan: func(n string) (string, error) { scanned = append(scanned, n); return "scan complete", nil }}).(*model)
	m.Init()
	m.update(tea.WindowSizeMsg{Width: 140, Height: 40})
	s := screen(m)
	if !strings.Contains(s, "Stray") || strings.Count(s, T("no game program here")) != 1 || !strings.Contains(s, T("adds it and reads its Mods")) {
		t.Fatalf("the stray folder is not marked, or enter would add it:\n%s", s)
	}
	cmd := m.noGameKey("enter")
	if cmd == nil {
		t.Fatal("enter did nothing")
	}
	m.update(cmd())
	envs, _ := e.App.Store.Envs()
	if len(envs) != 1 || env.PathKey(envs[0].GameRoot) != env.PathKey(e.Game) || strings.Join(scanned, ",") != "1.6" {
		t.Fatalf("added %d (%v), scanned %v", len(envs), envs, scanned)
	}

	// only folders that cannot start: nothing to add
	e2 := testkit.New(t)
	progs, _ := filepath.Glob(filepath.Join(e2.Game, "RimWorld*"))
	for _, p := range progs {
		if err := os.RemoveAll(p); err != nil {
			t.Fatal(err)
		}
	}
	m = New(Options{App: e2.App, Scan: func(string) (string, error) { return "", nil }}).(*model)
	m.Init()
	m.update(tea.WindowSizeMsg{Width: 140, Height: 40})
	if len(m.detected) == 0 || len(startable(m.detected)) != 0 {
		t.Fatalf("setup: found %d, %d of them can start", len(m.detected), len(startable(m.detected)))
	}
	if s := screen(m); strings.Contains(s, T("adds it and reads its Mods")) {
		t.Fatalf("enter offers to add a folder that cannot start:\n%s", s)
	}
	m.noGameKey("enter")
	if envs, _ := e2.App.Store.Envs(); len(envs) != 0 {
		t.Fatalf("added %d", len(envs))
	}
}

// VM 2026-12-06 V2 bug 9: `archo env use` in another terminal switches the open TUI at its
// next poll: the header names the new Game Config (16 §9.1); --env keeps the TUI on its own.
func TestTUIFollowsOutsideEnvUse(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	e.MustRun("env", "add", "copy", "--like", "main")
	e.MustRun("env", "use", "main")
	m := direct(t, e, 160, 40)
	if m.envName != "main" {
		t.Fatalf("start on %q", m.envName)
	}
	if err := e.App.Store.SetCurrentEnv(envID(t, e, "copy")); err != nil { // another process
		t.Fatal(err)
	}
	m.Update(liveTick{})
	if m.envName != "copy" || !strings.Contains(screen(m), "copy") {
		t.Fatalf("header kept %q after an outside env use", m.envName)
	}
	m.app.EnvName = "copy" // opened with --env copy
	if err := e.App.Store.SetCurrentEnv(envID(t, e, "main")); err != nil {
		t.Fatal(err)
	}
	m.Update(liveTick{})
	if m.envName != "copy" {
		t.Fatalf("--env followed an outside switch to %q", m.envName)
	}
}

func envID(t *testing.T, e *testkit.Env, name string) string {
	t.Helper()
	x, err := e.App.Store.EnvByName(name)
	if err != nil || x == nil {
		t.Fatalf("env %s: %v", name, err)
	}
	return x.ID
}
