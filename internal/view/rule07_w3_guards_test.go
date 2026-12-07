package view_test

import (
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 07 §6.2: the first run does not offer another manager's Mod folder that lies inside a
// game folder (the game's own files), even when it holds Mods.
func TestRule07FirstRunSkipsFoldersInsideAGame(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	inside := filepath.Join(e.Game, "ModsBackup")
	e.WriteMod(filepath.Join(inside, "Old"), testkit.Sample("a.old", "Old"))
	f := view.FirstRun(e.App, []app.ManagerFolder{{Manager: "RimSort", Path: inside}})
	if len(f.Games) != 1 || len(f.Managers) != 0 {
		t.Fatalf("games %d, managers %+v", len(f.Games), f.Managers)
	}
}
