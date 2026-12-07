package view_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.5 "Looks view", data contract: one LooksGallery answer carries at most 2,000 rows
// (view.LooksGalleryLimit) and counts the rest in More.
func TestRule1625W3LooksGalleryLimit(t *testing.T) {
	view.SetLang("en")
	e := testkit.New(t)
	e.AddEnv(false)
	m := testkit.Mod{PackageID: "looks.many", Name: "Many", Files: map[string]string{}}
	png := looksPNG(t, 9)
	const n = view.LooksGalleryLimit + 3
	for i := 0; i < n; i++ {
		m.Files[fmt.Sprintf("Textures/Things/Many/L%04d.png", i)] = png
	}
	e.AddWorkshop("1101", m)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "looks.many")
	e.MustRun("scan")
	g, err := view.BuildLooksGallery(e.App, looksState(t, e), "1", "", "")
	if err != nil {
		t.Fatal(err)
	}
	shown := 0
	for _, grp := range g.Groups {
		shown += len(grp.Rows)
	}
	if g.Rows != view.LooksGalleryLimit || shown != view.LooksGalleryLimit || g.More != 3 {
		t.Fatalf("rows %d shown %d more %d, want %d, %d, 3", g.Rows, shown, g.More, view.LooksGalleryLimit, view.LooksGalleryLimit)
	}
	if view.LooksGalleryLimit != 2000 {
		t.Fatalf("LooksGalleryLimit = %d, want 2000", view.LooksGalleryLimit)
	}
}

// 16 §2.7: the Packs list holds the current Game Config's packs (built for its game's
// major.minor) and the packs for a game version no Game Config has; the packs of the other
// Game Configs are only counted. Each row has the name, Mod count, size and last played.
func TestRule1625W3PackRowsByGameVersion(t *testing.T) {
	view.SetLang("en")
	e := testkit.New(t)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	other := e.OtherGame("old", "1.5.4409 rev1118")
	e.MustRun("env", "add", "old", "--game", other, "--saves", "own")
	e.MustRun("scan")
	write := func(name, game string) {
		p := app.Pack{Format: 2, Name: name, Env: "main", Game: game, Entries: []app.PackEntry{{PackageID: "ludeon.rimworld", Name: "Core", Official: true}}}
		b, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		e.WriteFile(filepath.Join(e.App.PacksDir(), name, "pack.json"), string(b))
	}
	write("mine", "1.6.4871 rev590")    // the current config's major.minor, another build
	write("theirs", "1.5.4409 rev1118") // the other Game Config's game
	write("orphan", "1.4.3901 rev1")    // a version no Game Config has
	write("nogame", "")                 // no game's
	rows, others, err := view.PackRows(e.App)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, r := range rows {
		names = append(names, r.Name)
		if r.Mods != 1 || r.Played != "never played" || !strings.Contains(r.Facts, "1 mod ") || !strings.Contains(r.Facts, " rev") {
			t.Errorf("row %+v", r)
		}
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"mine", "orphan"}) || others != 2 {
		t.Fatalf("rows %v, others %d; want [mine orphan] and 2", names, others)
	}
}

// 16 §2.8: renaming a Game Config keeps its game folder, user data folder, its list and the
// list's history.
func TestRule1625W3EnvRenameKeepsPathsAndHistory(t *testing.T) {
	e := testkit.New(t)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	e.AddWorkshop("1201", testkit.Sample("tester.r", "Renamer"))
	e.MustRun("scan")
	e.MustRun("enable", "pkg:tester.r")
	before, err := e.App.Store.EnvByName("main")
	if err != nil || before == nil {
		t.Fatal(err)
	}
	plan := e.App.Store.CurrentPlanID(before.ID)
	h0, err := e.App.History()
	if err != nil || len(h0.Undo) == 0 {
		t.Fatalf("history before %+v %v", h0, err)
	}
	e.MustRun("env", "set", "main", "--name", "renamed")
	after, err := e.App.Store.EnvByName("renamed")
	if err != nil || after == nil {
		t.Fatalf("renamed config: %v", err)
	}
	if after.ID != before.ID || after.GameRoot != before.GameRoot || after.UserDataRoot != before.UserDataRoot || e.App.Store.CurrentPlanID(after.ID) != plan {
		t.Fatalf("rename changed the config:\n before %+v\n after  %+v", before, after)
	}
	e.App.EnvName = "renamed"
	h1, err := e.App.History()
	if err != nil || len(h1.Undo) != len(h0.Undo) || len(h1.Versions) != len(h0.Versions) {
		t.Fatalf("history after the rename %+v %v", h1, err)
	}
}

// 16 §2.8: removing a Game Config never deletes files: its game folder, user data folder
// and Mod folders stay.
func TestRule1625W3EnvRemoveKeepsFiles(t *testing.T) {
	e := testkit.New(t)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	mod := e.AddWorkshop("1202", testkit.Sample("tester.k", "Keeper"))
	e.MustRun("scan")
	ev, _ := e.App.Store.EnvByName("main")
	e.MustRun("env", "remove", "main", "--yes")
	for _, p := range []string{e.Game, ev.UserDataRoot, mod, filepath.Join(e.Game, "Data")} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("removing the Game Config deleted %s: %v", p, err)
		}
	}
}

// 16 §2.5 "Rows": an unloadable Mod's row is muted (Item.Dim, here About.xml disabled); a row
// that differs from the last save is marked unsaved (the accent ●), and only that row.
func TestRule1625W3RowsDimAndUnsaved(t *testing.T) {
	e := libEnv(t)
	e.MustRun("enable", "pkg:tester.idle")
	bd, err := view.BuildBoard(e.App)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, col := range bd.Cols {
		for _, it := range col {
			seen[it.Name] = true
			if (it.Name == "Hid") != it.Dim {
				t.Errorf("%s: dim %v", it.Name, it.Dim)
			}
			if it.Unsaved != (it.Name == "Idle") {
				t.Errorf("%s: unsaved %v", it.Name, it.Unsaved)
			}
		}
	}
	if !seen["Hid"] || !seen["Idle"] {
		t.Fatalf("rows %v", seen)
	}
}

// 16 §2.5 "Mod categories": categories are display only; sorting never reads them. The
// sort (internal/order) does not mention categories at all.
func TestRule1625W3SortNeverReadsCategories(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "order", "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no order sources: %v", err)
	}
	re := regexp.MustCompile(`(?i)categor`)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if loc := re.FindIndex(b); loc != nil {
			t.Fatalf("%s mentions categories at byte %d: the sort must not read them", f, loc[0])
		}
	}
}
