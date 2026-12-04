//go:build windows || cgo

package gui

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// englishWords finds English words left in a line once its paths and names are taken out.
var (
	englishWords = regexp.MustCompile(`\b[a-z]{4,}\b`)
	// Windows and POSIX paths (CI's linux-gui job runs these tests under /tmp)
	pathTok = regexp.MustCompile(`[A-Za-z]:\\[^\s;\x{ff0c}\x{ff1b}]*|(?:^|\s)/[^\s;\x{ff0c}\x{ff1b}]*|_Archo_\S*|src:\S+`)
)

func englishIn(line string, names ...string) string {
	line = pathTok.ReplaceAllString(line, " ") // paths first: a name inside one is the path's
	for _, n := range names {
		line = strings.ReplaceAll(line, n, " ")
	}
	return strings.Join(englishWords.FindAllString(line, -1), " ")
}

// The folder-move confirmation's links read in the interface language (VM V3 bug 8:
// "detach and reattach -> …" in the Chinese window).
func TestDirectoryMovePreviewLanguage(t *testing.T) {
	e, api, _ := fixture(t)
	managedLink(t, e, filepath.Join(e.Workshop, "1001"))
	dirs, err := api.Directories()
	if err != nil {
		t.Fatal(err)
	}
	var id string
	for _, d := range dirs {
		if d.Kind == "workshop" {
			id = d.ID
		}
	}
	view.SetLang("zh")
	defer view.SetLang("en")
	lines, err := api.DirectoryMovePreview(id, filepath.Join(e.Root, "moved-workshop"))
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) == 0 {
		t.Fatal("no links to move: the fixture changed")
	}
	for _, l := range lines {
		if left := englishIn(l, "RimWorld", "Steam", "Mods", "steamapps", "workshop", "content", "common"); left != "" {
			t.Errorf("English in %q: %s", l, left)
		}
	}
}

// After a setting changes the status line says so in the interface language, never the
// command's own line ("set ui.lang = zh"; VM rounds 12-03).
func TestApplySettingSaysSaved(t *testing.T) {
	_, api, _ := fixture(t)
	defer view.SetLang("en")
	out, err := api.ApplySetting([]string{"config", "set", "ui.lang", "{}"}, "zh")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0] != view.T("setting saved") || englishIn(out[0]) != "" {
		t.Fatalf("status after a setting: %q", out)
	}
}

// managedLink records a link RimArcho made in the game's Mods/ to target, as a launch leaves it.
func managedLink(t *testing.T, e *testkit.Env, target string) {
	t.Helper()
	mods, err := filepath.EvalSymlinks(filepath.Join(e.Game, "Mods"))
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(mods, "_Archo_"+filepath.Base(target))
	if err := source.CreateLink(link, target); err != nil {
		t.Fatal(err)
	}
	info, err := source.ReadLink(link)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.App.Store.RecordLinkIntent([]store.ManagedLink{{Operation: "fixture-" + filepath.Base(target), Mods: mods, Name: filepath.Base(link), Kind: info.Kind, Instance: "test", NextPath: link, NextTarget: target}}); err != nil {
		t.Fatal(err)
	}
	if err := e.App.Store.LinkPhase("fixture-"+filepath.Base(target), "complete"); err != nil {
		t.Fatal(err)
	}
}

// Removing a pack names the game links into it in the interface language too.
func TestPackRemovePreviewLanguage(t *testing.T) {
	e, api, _ := fixture(t)
	e.MustRun("enable", "pkg:brrainz.harmony")
	e.MustRun("pack", "build", "p")
	dir, err := e.App.RemovePack("p", true)
	if err != nil {
		t.Fatal(err)
	}
	managedLink(t, e, dir)
	view.SetLang("zh")
	defer view.SetLang("en")
	lines, err := api.PackRemovePreview("p")
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) == 0 {
		t.Fatal("no links into the pack: the fixture changed")
	}
	for _, l := range lines {
		if left := englishIn(l, "RimWorld", "Steam", "Mods", "steamapps", "common", "packs"); left != "" {
			t.Errorf("English in %q: %s", l, left)
		}
	}
}

// The Import page says in the interface language why RimCrow's Mod folder is not added:
// the reason goes through ImportSurvey (VM 12-03 V3 bug 7; review of 12-04).
func TestImportSurveyRimCrowFolderWhyLanguage(t *testing.T) {
	e, api, _ := fixture(t)
	install := filepath.Join(e.Root, "RimCrow")
	self := filepath.Join(e.Game, "Mods") // a Mod folder already: it overlaps and is refused
	conf, _ := json.Marshal(map[string]string{"self_mods_path": self})
	e.WriteFile(filepath.Join(install, "data", "config.json"), string(conf))
	game := e.OtherGame("crowgame", "1.6.4633 rev1261")
	user := filepath.Join(e.Root, "Crow data", "p")
	e.WriteFile(filepath.Join(user, "Config", "ModsConfig.xml"), `<?xml version="1.0"?><ModsConfigData><version>1.6.4633 rev1261</version><activeMods><li>ludeon.rimworld</li></activeMods></ModsConfigData>`)
	db := filepath.Join(install, "data", "mod_manager.db")
	e.MkdirAll(filepath.Dir(db))
	testkit.RimCrowProfiles(t, db, testkit.CrowProfile{ID: "p", Name: "Crow", Game: game, UserData: user})
	view.SetLang("zh")
	defer view.SetLang("en")
	ms, err := api.ImportSurvey([]app.ManagerImport{{Manager: "RimCrow", Kind: "rimcrow", Path: db}})
	if err != nil {
		t.Fatal(err)
	}
	var why []string
	for _, m := range ms {
		for _, g := range m.Groups {
			for _, p := range g.Parts {
				if p.ModFolderWhy != "" {
					why = append(why, p.ModFolderWhy)
				}
			}
		}
	}
	if len(why) == 0 {
		t.Fatalf("no reason for the refused folder: %+v", ms)
	}
	for _, w := range why {
		if left := englishIn(w, "RimWorld", "Steam", "Mods", "steamapps", "common"); left != "" {
			t.Errorf("English in %q: %s", w, left)
		}
	}
}
