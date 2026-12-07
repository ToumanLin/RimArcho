package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 03 §4.1: the Archo Monitor folder and the lock library are RimArcho's own Mod folders;
// folder remove refuses them.
func TestRule03OwnFoldersAreNotRemoved(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(false)
	for _, label := range []string{app.MonitorLabel, app.LockLabel} {
		dir := filepath.Join(e.Root, "own-"+label)
		s := &source.Source{ID: e.App.NewID(), EnvID: store.Shared, Kind: source.Extra, Label: label, Root: dir, Status: source.StatusOK}
		if err := e.App.Store.InsertSource(s); err != nil {
			t.Fatal(err)
		}
		if _, err := e.App.FolderRemove("src:" + label); err == nil || !strings.Contains(err.Error(), "RimArcho's own folder") {
			t.Fatalf("folder remove src:%s: %v", label, err)
		}
	}
}

// 03 §6.1 rule 1: Game Config names are unique; env add refuses a name already taken.
func TestRule03EnvAddRefusesATakenName(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(false)
	g2 := secondGame(e, "Game15")
	if out, code := e.Run("env", "add", "main", "--game", g2); code == 0 || !strings.Contains(out, "already exists") {
		t.Fatalf("env add with a taken name: exit %d\n%s", code, out)
	}
	if es, _ := e.App.Store.Envs(); len(es) != 1 {
		t.Fatalf("%d Game Configs after the refused add", len(es))
	}
}

// 03 §6.4: an import adds RimCrow's own Mod folder only when it holds Mods: an empty one is
// left alone, and the preview names none.
func TestRule03RimCrowEmptyModFolderIsLeftAlone(t *testing.T) {
	e := loadoutEnv(t)
	scanNow(t, e)
	db, _, mods := crowInstall(t, e, "")
	if err := os.RemoveAll(filepath.Join(mods, "SelfMod")); err != nil {
		t.Fatal(err)
	}
	dry, err := e.App.ImportRimCrow(app.RimCrowOptions{DB: db, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if dry.ModFolder != "" || dry.ModFolderAdded != "" {
		t.Fatalf("empty folder %s: preview folder %q added %q", mods, dry.ModFolder, dry.ModFolderAdded)
	}
}
