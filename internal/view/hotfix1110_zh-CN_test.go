package view_test

import (
	"encoding/json"
	"os"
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
		want := view.Tf("What a launch would go past is not known now: %s", view.Fragment(view.T("A game is already running")))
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
// Settings › ignored warnings titles it "Game link", in Chinese, with the path as on disk and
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
		if it.Title == "Game mod links need attention" {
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
		include = include || a.Label == "Include unproven link: _Archo_Old_Missing in main"
	}
	if ignore == nil || ignore.Done != "Ignored · Settings › Ignored warnings restores it" || !include {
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

// Links of one name in two games (the 1.1.9 VM round had three games): the include buttons
// name each Game Config, and once ignored each Settings row names the Game Config whose Mods/
// holds it, with its path as on disk, in Chinese.
func TestSameNamedLinksInTwoGames(t *testing.T) {
	view.SetLang("en")
	t.Cleanup(func() { view.SetLang("en") })
	e := hotfixEnv(t)
	other := e.OtherGame("OtherGame", "1.5.4409 rev1118")
	e.MustRun("env", "add", "second", "--game", other, "--saves", "own")
	e.MustRun("env", "use", "main")
	links := []string{filepath.Join(e.Game, "Mods", "_Archo_Same_Missing"), filepath.Join(other, "Mods", "_Archo_Same_Missing")}
	for _, l := range links {
		e.Junction(l, filepath.Join(e.Root, "gone"))
	}
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	var item *view.Need
	for _, it := range view.BuildNeeds(e.App, ps.State, ps).Items {
		if it.Title == "Game mod links need attention" {
			item = &it
		}
	}
	if item == nil {
		t.Fatal("no links item")
	}
	labels := map[string]bool{}
	var ignore *view.Action
	for i, a := range item.Actions {
		if a.Kind == view.ActIgnore {
			ignore = &item.Actions[i]
		}
		if strings.HasPrefix(a.Label, "Include unproven link") {
			if labels[a.Label] {
				t.Fatalf("two buttons read %q", a.Label)
			}
			labels[a.Label] = true
		}
	}
	if !labels["Include unproven link: _Archo_Same_Missing in main"] || !labels["Include unproven link: _Archo_Same_Missing in second"] || ignore == nil {
		t.Fatalf("actions: %+v", item.Actions)
	}
	if _, err := view.Do(e.App, *ignore, 0); err != nil {
		t.Fatal(err)
	}
	// A launch moved one out of Mods/: its row keeps the spelling of the moved copy (VM
	// 2026-12-06 V1 bug 6).
	moved := filepath.Join(e.Game, app.MovedLinksDir)
	if err := os.MkdirAll(moved, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(links[0], filepath.Join(moved, filepath.Base(links[0]))); err != nil {
		t.Fatal(err)
	}
	view.SetLang("zh")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	where := map[string]bool{}
	for _, it := range view.IgnoredGroup(e.App, st).Items {
		if !strings.HasPrefix(it.Key, "ignored.i:") {
			continue
		}
		if it.Label != "游戏链接" || !strings.Contains(it.Value, "坏掉的游戏链接") {
			t.Fatalf("row: %+v", it)
		}
		for i, l := range links {
			tail := filepath.Join(filepath.Base(filepath.Dir(filepath.Dir(l))), "Mods", "_Archo_Same_Missing")
			if strings.HasSuffix(it.Value, tail) { // as the disk spells it, not lower-cased
				where[[]string{"main", "second"}[i]] = strings.Contains(it.ValueNote, []string{"main", "second"}[i])
			}
		}
	}
	if !where["main"] || !where["second"] {
		t.Fatalf("rows by Game Config: %v", where)
	}
}

// An ignored pack warning is titled "pack" in Settings › ignored warnings, not "this list",
// and says what it was in the interface language (1.1.9 VM round).
func TestIgnoredPackRowInZh(t *testing.T) {
	view.SetLang("en")
	t.Cleanup(func() { view.SetLang("en") })
	e := hotfixEnv(t)
	writePack(t, e, app.Pack{Format: 2, Name: "old", Game: "1.5.4104 rev435", Entries: []app.PackEntry{{PackageID: "ludeon.rimworld", Name: "Core", Official: true}}})
	e.MustRun("pack", "ignore", "old")
	view.SetLang("zh")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, it := range view.IgnoredGroup(e.App, st).Items {
		if !strings.HasPrefix(it.Key, "ignored.i:") {
			continue
		}
		n++
		if it.Label != view.T("Pack") || it.Label == "pack" || it.Label == view.T("this list") || !strings.Contains(it.Value, "old") || strings.Contains(it.Value, "pack old") || strings.Contains(it.Value, "built for") || strings.Contains(it.Value, "this game") {
			t.Fatalf("row: %+v", it)
		}
	}
	if n == 0 {
		t.Fatal("no pack row")
	}
}
