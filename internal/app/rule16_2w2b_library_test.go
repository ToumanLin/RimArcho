package app_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule162W2NoteFilterAndSearch: the Mod note belongs to the Lineage; has:note checks
// only the Mod note, while the text search reads both the Mod note and a copy's own note
// (16 §2.9).
func TestRule162W2NoteFilterAndSearch(t *testing.T) {
	t.Parallel()
	e := libFixture(t)
	if err := e.App.SetNote("pkg:tester.idle", "zebra plans"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.SetCopyNote("pkg:tester.old", "yak copy"); err != nil {
		t.Fatal(err)
	}
	lib := mustLib(t, e)
	for _, c := range []struct {
		search  string
		include []string
		want    []string
	}{
		{"", []string{"has:note"}, []string{"Idle"}},
		{"zebra", nil, []string{"Idle"}},
		{"yak", nil, []string{"Oldie"}},
	} {
		if got := filtered(t, lib, app.LibQuery{Search: c.search, Include: c.include}); !slices.Equal(got, c.want) {
			t.Errorf("search %q include %v: %v, want %v", c.search, c.include, got, c.want)
		}
	}
}

// TestRule162W2DuplicateMoveListsLinks: moving a duplicate Mods/ folder into the lock library
// (save --move-duplicates) previews the links other games have into it as a lock-library
// move does: the game, the link, its target and detach and reattach (16 §2.9, 09 §3).
func TestRule162W2DuplicateMoveListsLinks(t *testing.T) {
	t.Parallel()
	e := setup(t, true)
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	e.WriteMod(filepath.Join(e.SteamCMD, "8888"), testkit.Sample("tester.cmd", "CmdOnly"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	scanNow(t, e)
	e.MustRun("enable", refOf(t, e, "CmdOnly", ""))
	e.MustRun("save")
	mods := filepath.Join(e.Game, "Mods")
	copyDir := filepath.Join(mods, "CmdCopy")
	e.WriteMod(copyDir, testkit.Sample("tester.cmd", "CmdOnly"))
	os.Remove(filepath.Join(mods, "_Archo_steamcmd_8888"))
	game := secondGame(e, "IncomingDup")
	e.MustRun("env", "add", "IncomingDup", "--game", game)
	link := filepath.Join(game, "Mods", "_Archo_env_dup")
	e.Junction(link, copyDir)
	scanNow(t, e)
	out := e.MustRun("save", "--dry-run", "--move-duplicates")
	if !strings.Contains(out, "IncomingDup: ") || !strings.Contains(out, filepath.Join("IncomingDup", "Mods", "_Archo_env_dup")+" -> ") || !strings.Contains(out, "detach and reattach") {
		t.Fatalf("the duplicate move's preview does not list the incoming link:\n%s", out)
	}
	if !source.IsLink(link) {
		t.Fatal("the dry run detached the link")
	}
}
