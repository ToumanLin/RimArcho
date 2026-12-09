package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// Locating a game folder (folder set game:<id>, Settings' "locate") names the same game
// moved; a folder that is another game is the Game Config's change of game folder (env set
// --game, 03 §6.2), which folder set refuses with that command instead of "the directory
// overlaps …" (#62: a player whose first Game Config pointed at a stray folder could not
// change it in Settings). AnotherGameFolder tells the two apart: the old folder still holds a
// game, or another installation's Game Config uses the chosen one (03 §4.2).
func TestLocateAnotherGameIsGameConfigChange(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	stray := filepath.Join(e.Root, "Stray", "RimWorld")
	e.CopyTemplate("core", filepath.Join(stray, "Data", "Core"))
	e.MustRun("env", "add", "1.7", "--game", stray, "--user-data", e.UserData, "--workshop", e.Workshop)
	e.MustRun("env", "add", "1.7-2", "--game", e.Game, "--saves", "own")
	e.MustRun("env", "use", "1.7")
	cur, _ := e.App.Env()
	id := "game:" + cur.ID

	// the real game, used by another Game Config, while the stray folder is still there
	if name, err := e.App.AnotherGameFolder(id, e.Game); err != nil || name != "1.7" {
		t.Fatalf("AnotherGameFolder = %q, %v; want 1.7", name, err)
	}
	out, code := e.Run("folder", "set", id, e.Game)
	if code == 0 || !strings.Contains(out, "is another game") || !strings.Contains(out, "archo env set 1.7 --game") {
		t.Fatalf("folder set to another game: exit %d\n%s", code, out)
	}
	// the change the refusal names works, as on the Game Config page
	e.MustRun("env", "set", "1.7", "--game", e.Game, "--yes")
	if cur, _ = e.App.Env(); cur.GameRoot != e.Game {
		t.Fatalf("env set --game left %s", cur.GameRoot)
	}

	// the game folder moved (the old one gone): locating is the same game, as before
	moved := filepath.Join(e.Root, "Moved", "RimWorld")
	e.MkdirAll(filepath.Dir(moved))
	e.MustRun("env", "use", "1.7-2")
	other, _ := e.App.Env()
	e.MustRun("env", "use", "1.7")
	if err := os.Rename(e.Game, moved); err != nil {
		t.Fatal(err)
	}
	if name, err := e.App.AnotherGameFolder("game:"+other.ID, moved); err != nil || name != "" {
		t.Fatalf("moved folder: AnotherGameFolder = %q, %v; want \"\"", name, err)
	}
	e.MustRun("folder", "set", "game:"+other.ID, moved)
	if cur, _ = e.App.Env(); cur.GameRoot != moved {
		t.Fatalf("locating the moved folder left %s", cur.GameRoot)
	}
	// not a game folder row, or the folder's own place: nothing to tell apart
	for _, c := range [][2]string{{"lock", moved}, {"game:" + cur.ID, moved}} {
		if name, err := e.App.AnotherGameFolder(c[0], c[1]); err != nil || name != "" {
			t.Fatalf("AnotherGameFolder(%s) = %q, %v", c[0], name, err)
		}
	}
}
