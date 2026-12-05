package view_test

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// Settings › folders ends with a row pointing to the Game Config page, where a game outside
// Steam is added (16 §2.14 "Folders"): players looked for it among the folders.
func TestFoldersGameInstallsRow(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	for _, g := range view.SettingsPage(e.App, nil) {
		for _, s := range g.Sections {
			if s.Key != view.GroupFolders {
				continue
			}
			last := s.Items[len(s.Items)-1]
			if last.Key != "folders.game" || last.Note == "" || len(last.Actions) != 1 || last.Actions[0].Argv[0] != "game-page" {
				t.Fatalf("last folders row: %+v", last)
			}
			if view.SettingCommand(last.Actions[0].Argv) == nil {
				t.Fatal("the button opens a page; it is no settings command")
			}
			return
		}
	}
	t.Fatal("no folders section")
}
