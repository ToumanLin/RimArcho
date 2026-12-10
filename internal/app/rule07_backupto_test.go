package app_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// twoGames is pinFixture with a second game, its own Game Config "other" on another game
// folder whose list has been opened, and a third Game Config "main-too" on the first game's
// folder; main is current.
func twoGames(t *testing.T) (*testkit.Env, string, string) {
	t.Helper()
	e, ws := pinFixture(t)
	other := e.OtherGame("other-game", "1.5.4409 rev1118")
	e.MustRun("env", "add", "other", "--game", other, "--user-data", e.UserData, "--workshop", e.Workshop)
	e.MustRun("env", "add", "main-too", "--game", e.Game, "--saves", "own")
	e.App.EnvName = "other" // its list has been opened: the player has used it
	e.MustRun("list", "--active")
	e.App.EnvName = ""
	e.MustRun("env", "use", "main")
	scanNow(t, e)
	return e, ws, other
}

// 07 §5.2 (GitHub #54, #63): pin --into-mods --game <Game Config> copies into the Mods folder
// of that Game Config's game when it is another game: the same folder name, origin marker,
// Lineage and note as a copy into the current game's Mods/, the original untouched; the
// current list and the other game's lists are not changed, and the outcome says so. A dry
// run writes nothing; a taken name there is refused; --game without --into-mods is refused.
// A Game Config on the current game's folder is the current game: the list switches.
func TestRule07BackupIntoOtherGame(t *testing.T) {
	t.Parallel()
	e, ws, other := twoGames(t)
	up := refID(t, e, "Lockable", source.Workshop)
	ref := refOf(t, e, "Lockable", source.Workshop)
	dst := filepath.Join(other, "Mods", "Lockable-5100")
	wsBefore := treeText(t, ws)

	if out, code := e.Run("pin", ref, "--game", "other"); code == 0 || !strings.Contains(out, "use it with --into-mods") {
		t.Fatalf("--game alone: %d\n%s", code, out)
	}
	out := e.MustRun("pin", ref, "--into-mods", "--game", "other", "--dry-run")
	if !strings.Contains(out, dst) || !strings.Contains(out, "--game other") || !strings.Contains(out, "unchanged: the copy is in another game's Mods folder") {
		t.Fatalf("dry run:\n%s", out)
	}
	if _, err := os.Lstat(dst); err == nil {
		t.Fatal("the dry run made the folder")
	}

	out = e.MustRun("pin", ref, "--into-mods", "--game", "other", "--reason", "for 1.5")
	if !strings.Contains(out, "copied into the Mods folder of Game Config other: "+dst) {
		t.Fatalf("pin --into-mods --game other:\n%s", out)
	}
	if fi, err := os.Lstat(dst); err != nil || !fi.IsDir() || source.IsLink(dst) {
		t.Fatalf("not a real folder in the other game's Mods/: %v %v", fi, err)
	}
	if _, err := os.Lstat(filepath.Join(e.Game, "Mods", "Lockable-5100")); err == nil {
		t.Fatal("copied into the current game's Mods/ too")
	}
	var og scan.Origin
	if b, err := os.ReadFile(filepath.Join(dst, filepath.FromSlash(scan.OriginFile))); err != nil || json.Unmarshal(b, &og) != nil || og.InstanceID != up {
		t.Fatalf("origin marker %+v %v", og, err)
	}
	if !inPlan(t, e, up) {
		t.Fatal("the current list must stay on the original")
	}
	if treeText(t, ws) != wsBefore {
		t.Fatal("the Workshop copy changed")
	}
	if out, code := e.Run("pin", ref, "--into-mods", "--game", "other"); code == 0 || !strings.Contains(out, "other: Mods/Lockable-5100 already exists") {
		t.Fatalf("a taken name in the other game: %d\n%s", code, out)
	}

	e.App.EnvName = "other"
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	cp := ix.ModAt(dst)
	if cp == nil || cp.Kind != source.Local || cp.LineageID != ix.ByID[up].LineageID {
		t.Fatalf("the copy is not in the other game's Mods/ in the upstream's Lineage: %+v", cp)
	}
	notes, _ := e.App.Store.CopyNotes(ix.Env.GameID, cp.ID)
	if n := notes[cp.ID]; n == nil || n.Made == nil || n.Made.Kind != app.MadeIntoMods || n.Made.Reason != "for 1.5" {
		t.Fatalf("the copy's note: %+v", n)
	}
	if inPlan(t, e, cp.ID) {
		t.Fatal("the other game's list must not change")
	}
	e.App.EnvName = ""

	// main-too is on the current game's folder: the current game, so the list switches
	out = e.MustRun("pin", ref, "--into-mods", "--game", "main-too")
	if !strings.Contains(out, "copied into the game's Mods folder: "+filepath.Join(e.Game, "Mods", "Lockable-5100")) || inPlan(t, e, up) {
		t.Fatalf("--game naming a Game Config of the current game:\n%s", out)
	}
}

// 07 §5.2, 16 §2.9, §2.14: "backup" offers the backup library and each game folder's Mods
// folder once (the current game first, named by its Game Configs and version); the choice
// is remembered in backup.to by Game Config and found again whichever Game Config of that
// game is current; a remembered Game Config that is gone asks again. Settings › folders has
// the row with "ask each time" and every place. The Mod library's backup kinds preview and
// run there: another game's says its lists stay as they are. "copy into the game's Mods
// folder" is no op of its own any more.
func TestRule07BackupDestination(t *testing.T) {
	t.Parallel()
	e, _, other := twoGames(t)
	ref := refOf(t, e, "Lockable", source.Workshop)
	c := view.BackupTargets(e.App)
	if len(c.Targets) != 3 || c.Targets[0].ID != view.BackupLibrary || c.Targets[0].Kind != view.LibPin || c.Remembered != "" {
		t.Fatalf("targets %+v", c)
	}
	cur, oth := c.Targets[1], c.Targets[2]
	if !cur.Current || cur.Path != filepath.Join(e.Game, "Mods") || !strings.Contains(cur.Label, "main") || !strings.Contains(cur.Label, "main-too") {
		t.Fatalf("the current game: %+v", cur)
	}
	if oth.Current || oth.Path != filepath.Join(other, "Mods") || !strings.Contains(oth.Label, "other") || oth.Note != "RimWorld 1.5" {
		t.Fatalf("the other game: %+v", oth)
	}
	if view.BackupKind(e.App) != "" {
		t.Fatal("nothing remembered: the window asks")
	}

	p, err := view.LibPreview(e.App, oth.Kind, []string{ref})
	if err != nil || !p.Apply || !strings.Contains(strings.Join(p.Lines, "\n"), "stay as they are") {
		t.Fatalf("preview into the other game: %+v %v", p, err)
	}
	msg, err := view.LibDo(e.App, oth.Kind, []string{ref})
	if err != nil || !strings.Contains(msg, "its lists stay as they are") {
		t.Fatalf("backup into the other game: %q %v", msg, err)
	}
	if _, err := os.Stat(filepath.Join(other, "Mods", "Lockable-5100")); err != nil {
		t.Fatal(err)
	}

	if err := view.SetBackupTo(e.App, cur.ID); err != nil {
		t.Fatal(err)
	}
	if view.BackupKind(e.App) != cur.Kind {
		t.Fatalf("remembered %q, kind %q", cur.ID, view.BackupKind(e.App))
	}
	e.MustRun("env", "use", "main-too") // the same game: still remembered
	if c := view.BackupTargets(e.App); c.Remembered == "" || !c.Targets[1].Current || c.Remembered != c.Targets[1].ID {
		t.Fatalf("remembered across the game's Game Configs: %+v", c)
	}
	item := settingItem(t, e.App, "folders.backup-to")
	if item.Value != view.BackupTargets(e.App).Remembered || len(item.Choices) != 4 || item.Choices[0] != "ask" {
		t.Fatalf("Settings row %+v", item)
	}
	e.MustRun("env", "use", "main")
	if err := view.SetBackupTo(e.App, oth.ID); err != nil {
		t.Fatal(err)
	}
	e.MustRun("env", "remove", "other", "--yes")
	if c := view.BackupTargets(e.App); c.Remembered != "" || len(c.Targets) != 2 {
		t.Fatalf("a removed Game Config asks again: %+v", c)
	}
	if err := view.SetBackupTo(e.App, ""); err != nil {
		t.Fatal(err)
	}

	lib, err := e.App.Library()
	if err != nil {
		t.Fatal(err)
	}
	if ops := view.LibOpsOf(lib, ref, view.LibraryPage); !slices.Contains(ops, view.OpPin) || slices.Contains(ops, view.OpPinMods) {
		t.Fatalf("ops %v", ops)
	}
	for _, o := range view.OpTable() {
		if o.Code == view.OpPinMods {
			t.Fatal("copy into the game's Mods folder is an op again")
		}
	}
}

// settingItem is the Settings row with key, from every group and section.
func settingItem(t *testing.T, a *app.App, key string) view.SettingItem {
	t.Helper()
	var find func(gs []view.SettingGroup) *view.SettingItem
	find = func(gs []view.SettingGroup) *view.SettingItem {
		for _, g := range gs {
			for _, it := range g.Items {
				if it.Key == key {
					return &it
				}
			}
			if it := find(g.Sections); it != nil {
				return it
			}
		}
		return nil
	}
	st, _ := a.Loadout()
	if it := find(view.SettingsPage(a, st)); it != nil {
		return *it
	}
	t.Fatalf("no Settings row %s", key)
	return view.SettingItem{}
}
