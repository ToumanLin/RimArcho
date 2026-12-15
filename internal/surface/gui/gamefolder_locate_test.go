package gui

import (
	"strings"
	"testing"
)

// Settings › Folders: the confirmation of "locate" given another game opens with which Game
// Config starts the chosen game from now on: the change's own lines say what happens to the
// game folder, not whose it is (6be5ce54).
func TestGameFolderLocateNamesGameConfig(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	cur, _ := e.App.Env()
	other := e.OtherGame("RimWorld 1.7", "1.7.5028 rev1300")
	g, err := api.GameFolderLocate("game:"+cur.ID, other)
	if err != nil || len(g.Lines) == 0 {
		t.Fatalf("GameFolderLocate = %+v, %v", g, err)
	}
	if !strings.Contains(g.Lines[0], cur.Name) || !strings.Contains(strings.ToLower(g.Lines[0]), "starts this game") {
		t.Fatalf("the first line does not say Game Config %q starts this game: %q", cur.Name, g.Lines)
	}
}
