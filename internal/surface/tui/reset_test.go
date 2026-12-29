package tui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// A list whose game list was left without mods says so in the editor; save and launch ask
// which list, the kept one first, and go on with the answer. esc writes nothing.
func TestResetQuestion(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	e.MustRun("save")
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	file := e.ReadModsConfig()
	m := direct(t, e, 160, 40)
	if !strings.Contains(m.View(), "Your list kept · 2 mods · The game's list changed · only Core") {
		t.Fatalf("editor:\n%s", m.View())
	}
	narrow := direct(t, e, 100, 30)
	if !strings.Contains(narrow.View(), "Choose: your list or the game's") {
		t.Fatalf("narrow editor:\n%s", narrow.View())
	}
	key(m, runes("w"))
	if m.panel == nil || m.panel.title != "Which list to save?" || len(m.panel.choices) != 2 || m.panel.choices[0] != "Keep my list" || m.panel.choice != 0 {
		t.Fatalf("question %+v", m.panel)
	}
	key(m, tea.KeyMsg{Type: tea.KeyEsc})
	if e.ReadModsConfig() != file || m.resetAsk() == nil {
		t.Fatal("esc answered or wrote")
	}
	key(m, runes("w"))
	key(m, tea.KeyMsg{Type: tea.KeyEnter})
	if !strings.Contains(e.ReadModsConfig(), "tester.a") || m.resetAsk() != nil || !strings.Contains(m.status, "Saved as") {
		t.Fatalf("keep and save: %q\n%s", m.status, e.ReadModsConfig())
	}

	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	m.reload()
	m.doListAction(view.ListLaunch)
	if m.panel == nil || m.panel.title != "Which list to launch?" {
		t.Fatalf("question %+v", m.panel)
	}
	key(m, tea.KeyMsg{Type: tea.KeyDown})
	key(m, tea.KeyMsg{Type: tea.KeyEnter})
	if len(e.Launched) != 1 || strings.Contains(e.ReadModsConfig(), "tester.a") || len(m.st.List) != 1 {
		t.Fatalf("use and launch: %q, launched %v", m.status, e.Launched)
	}
}

// Save and launch name the folder the game will load in the status line.
func TestListActionCopyWarning(t *testing.T) {
	e := testkit.New(t)
	e.AddEnv(true)
	e.MustRun("env", "set", "main", "--launch", "direct")
	e.WriteMod(filepath.Join(e.SteamCMD, "8888"), testkit.Sample("tester.cmd", "CmdOnly"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.MustRun("scan")
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	for _, mod := range ix.Mods {
		if mod.Name == "CmdOnly" {
			e.MustRun("enable", ix.Ref(mod.ID))
		}
	}
	old := testkit.Sample("tester.cmd", "CmdOnly")
	old.Files = map[string]string{"Defs/Old.xml": "<Defs/>"}
	e.WriteMod(filepath.Join(e.Game, "Mods", "CmdOld"), old)
	e.MustRun("scan")
	if out := e.MustRun("save", "--dry-run"); !strings.Contains(out, "Mods/CmdOld") {
		t.Fatal(out)
	}
	m := direct(t, e, 160, 40)
	for _, what := range []string{view.ListSave, view.ListLaunch} {
		m.doListAction(what)
		if !strings.Contains(m.status, "Mods/CmdOld") || m.panel != nil {
			t.Errorf("%s: %q", what, m.status)
		}
	}
}
