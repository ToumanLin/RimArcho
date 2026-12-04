package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/view"
)

func TestStartupDirectoryPromptCanSkipAndRelocate(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	moved := filepath.Join(e.Root, "relocated-workshop")
	if err := os.Rename(e.Workshop, moved); err != nil {
		t.Fatal(err)
	}
	m := New(Options{App: e.App}).(*model)
	m.Init()
	if m.panel == nil || len(m.panel.choices) < 2 {
		t.Fatal("startup did not offer missing directories and skip")
	}
	m.panelKey("esc")
	if m.panel != nil {
		t.Fatal("the directory prompt could not be skipped")
	}
	m.promptDirectories()
	m.panelKey("enter")
	if m.prompt == nil {
		t.Fatal("choosing a directory did not open the new-path input")
	}
	submit := m.prompt.submit
	m.prompt = nil
	submit(m, moved)
	dirs, err := e.App.ManagedDirectories()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range dirs {
		if d.Kind == "workshop" && (d.Path != moved || d.Status != "ok") {
			t.Fatalf("directory still missing: %+v", d)
		}
	}
}

// 03 §6 (review of finding 1): a game folder several Game Configs share moves for all of
// them. The startup prompt, Can it run's locate and Settings › Folders name them all.
func TestLocateSharedGameFolderNamesItsGameConfigs(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	e.MustRun("env", "add", "sib", "--like", "main")
	main, _ := e.App.Store.EnvByName("main")
	moved := e.Game + "-moved"
	if err := os.Rename(e.Game, moved); err != nil {
		t.Fatal(err)
	}
	for _, it := range view.DirectoryGroup(e.App).Items {
		if it.Directory == "game:"+main.ID && len(it.Configs) != 2 {
			t.Fatalf("Settings › Folders names %v", it.Configs)
		}
	}
	m := New(Options{App: e.App}).(*model)
	m.Init()
	if m.panel == nil {
		t.Fatal("startup did not offer the moved game folder")
	}
	picked := false
	for _, c := range m.panel.choices {
		if strings.Contains(c, e.Game) {
			m.panel.onPick(m, c)
			picked = true
		}
	}
	if !picked || m.prompt == nil || !strings.Contains(m.prompt.label, "main") || !strings.Contains(m.prompt.label, "sib") {
		t.Fatalf("the startup prompt does not name both Game Configs: %+v", m.prompt)
	}
	m.prompt = nil
	k := m.actionKey(view.Action{Kind: view.ActLocateDirectory, Label: "locate", Refs: []string{"game:" + main.ID}, Lines: []string{e.Game, "main", "sib"}}, "")
	k.run(m)
	if m.prompt == nil || !strings.Contains(m.prompt.label, "sib") {
		t.Fatalf("Can it run's locate does not name both Game Configs: %+v", m.prompt)
	}
	m.prompt = nil
	out := e.MustRun("folder", "set", "game:"+main.ID, moved)
	if !strings.Contains(out, "main") || !strings.Contains(out, "sib") {
		t.Fatalf("folder set does not name both Game Configs:\n%s", out)
	}
}
