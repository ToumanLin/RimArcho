package view_test

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// The 1.1.9 VM round's small findings (1.1.10): English inside the Chinese interface, rows
// named after the wrong thing, and a pack for another game version that left the packs page.

func hotfixEnv(t *testing.T) *testkit.Env {
	t.Helper()
	e := testkit.New(t)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	return e
}

func writePack(t *testing.T, e *testkit.Env, p app.Pack) {
	t.Helper()
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	e.WriteFile(filepath.Join(e.App.PacksDir(), p.Name, "pack.json"), string(b))
}

// With a game running, the pack page's note is all in the interface language, not "launch
// blocked: …": in each of the five.
func TestPackPageRunningGameInZh(t *testing.T) {
	t.Cleanup(func() { view.SetLang("en") })
	e := hotfixEnv(t)
	writePack(t, e, app.Pack{Format: 2, Name: "page", Game: "1.6.4633 rev1261", Entries: []app.PackEntry{{PackageID: "ludeon.rimworld", Name: "Core", Official: true}}})
	e.App.GameProbe = func(string) *app.GameRun { return &app.GameRun{PID: 42} }
	for _, lang := range []string{"en", "zh", "ja", "ko", "ru"} {
		view.SetLang(lang)
		want := view.Tf("what a launch would go past is not known now: %s", view.T("a game is already running"))
		pg, err := view.BuildPackPage(e.App, "page")
		if err != nil || pg.Unchecked != want || strings.Contains(pg.Unchecked, "launch blocked") || lang != "en" && strings.Contains(pg.Unchecked, "running") {
			t.Fatalf("%s: %q, want %q %v", lang, pg.Unchecked, want, err)
		}
	}
}

// A pack for a game version no Game Config has stays on the packs page (its page plays it);
// one with no game version does not join every game's.
func TestPackForAnotherVersionIsListed(t *testing.T) {
	view.SetLang("en")
	e := hotfixEnv(t)
	writePack(t, e, app.Pack{Format: 2, Name: "old", Game: "1.5.4104 rev435", Entries: []app.PackEntry{{PackageID: "ludeon.rimworld", Name: "Core", Official: true}}})
	// a pack with no game version is no game's: not listed for every game
	writePack(t, e, app.Pack{Format: 2, Name: "unknown", Entries: []app.PackEntry{{PackageID: "ludeon.rimworld", Name: "Core", Official: true}}})
	rows, others, err := view.PackRows(e.App)
	if err != nil || others != 1 || len(rows) != 1 || rows[0].Name != "old" {
		t.Fatalf("rows %+v, others %d, %v", rows, others, err)
	}
	pg, err := view.BuildPackPage(e.App, "old")
	if err != nil || pg.Dir == "" {
		t.Fatalf("page: %+v %v", pg, err)
	}
}

// A broken game link: its ignore says it lasts until restored, not "until the mod changes";
// Settings › ignored warnings titles it "game link", in Chinese, with the path as on disk and
// the Game Config whose Mods/ holds it; the include button names that Game Config.
func TestIgnoredLinkRowInZh(t *testing.T) {
	view.SetLang("en")
	t.Cleanup(func() { view.SetLang("en") })
	e := hotfixEnv(t)
	link := filepath.Join(e.Game, "Mods", "_Archo_Old_Missing")
	e.Junction(link, filepath.Join(e.Root, "gone"))
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	var item *view.Need
	for _, it := range view.BuildNeeds(e.App, ps.State, ps).Items {
		if it.Title == "game mod links need attention" {
			item = &it
		}
	}
	if item == nil {
		t.Fatal("no links item")
	}
	var ignore *view.Action
	include := false
	for i, a := range item.Actions {
		if a.Kind == view.ActIgnore {
			ignore = &item.Actions[i]
		}
		include = include || a.Label == "include unproven link: _Archo_Old_Missing in main"
	}
	if ignore == nil || ignore.Done != "ignored; Settings › ignored warnings brings it back" || !include {
		t.Fatalf("actions: %+v", item.Actions)
	}
	if _, err := view.Do(e.App, *ignore, 0); err != nil {
		t.Fatal(err)
	}
	view.SetLang("zh")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, it := range view.IgnoredGroup(e.App, st).Items {
		if strings.HasPrefix(it.Key, "ignored.i:") {
			found = true
			if it.Label != "游戏链接" || !strings.Contains(it.Value, "坏掉的游戏链接") || !strings.Contains(it.Value, "_Archo_Old_Missing") || !strings.Contains(it.ValueNote, "main") {
				t.Fatalf("row: %+v", it)
			}
		}
	}
	if !found {
		t.Fatal("no ignored row")
	}
	if got := view.Text("restored 1"); got != "已恢复 1 项" {
		t.Fatalf("restore status: %q", got)
	}
}

// A warning that copies the save joins its sentence with the language's own separator.
func TestSaveCopyJoinInZh(t *testing.T) {
	view.SetLang("zh")
	t.Cleanup(func() { view.SetLang("en") })
	got := view.WarningTexts([]app.Warning{{Kind: app.WarnGone, Args: []string{"D:/x", "Y"}, SaveCopy: true}})
	if len(got) != 1 || strings.Contains(got[0], "; ") || !strings.Contains(got[0], "Y，") {
		t.Fatalf("%q", got)
	}
}
