package app_test

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule05TranslationBundle: a bundle that links none of the Mods it translates (RimWorld
// Mod Korean) enters the map from its LoadFolders.xml: each folder loaded with one Mod and
// named after that Mod's Workshop ID, for game versions from 1.5; not a folder loaded always or
// with two Mods, not one without an ID, not an older version's (05 §5.8).
func TestRule05TranslationBundle(t *testing.T) {
	t.Parallel()
	b := app.Bundle{Lang: "korean", WorkshopID: "999000111", Title: "Bundle Korean"}
	lf := "\xef\xbb\xbf" + `<?xml version="1.0" encoding="utf-8"?>
<loadFolders>
  <v1.4>
    <li IfModActive="tester.old">Data/Old Only - 1000001</li>
  </v1.4>
  <v1.5>
    <li IfModActive="tester.a">Data/Mod A - 1000002</li>
  </v1.5>
  <v1.6>
    <li IfModActive="tester.a">Data/Mod A - 1000002/1.6</li>
    <li IfModActive="tester.b">Data/Author/Mod B - Core - 1000003/1.6</li>
    <li IfModActive="tester.c, tester.d">Data/C with D - 1000004</li>
    <li>Common</li>
    <li IfModActive="tester.e">Data/No ID</li>
  </v1.6>
</loadFolders>`
	pm := &app.PackMap{Langs: map[string]map[string][]string{"korean": {"1000003": {"555"}}}}
	n, err := pm.AddBundle(b, []byte(lf))
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("added %d, want 2", n)
	}
	for ws, want := range map[string][]string{"1000002": {"999000111"}, "1000003": {"555", "999000111"}, "1000001": nil, "1000004": nil} {
		if got := pm.Packs("korean", ws); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", ws, got, want)
		}
	}
	if pm.Titles["999000111"] != "Bundle Korean" {
		t.Errorf("title %q", pm.Titles["999000111"])
	}
	if _, err := pm.AddBundle(b, []byte("<loadFolders><v1.6>")); err == nil {
		t.Error("a broken file is no error")
	}
}

// TestBundleOffered: a Korean player's Mods that a bundle covers are each offered the bundle,
// and subscribing to their translation packs subscribes to it once (05 §5.8).
func TestBundleOffered(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	e.WriteFile(filepath.Join(e.UserData, "Config", "Prefs.xml"), "<PlayerPrefs><langFolderName>Korean (\ud55c\uad6d\uc5b4)</langFolderName></PlayerPrefs>")
	pm := &app.PackMap{Generated: "2026-12-08T00:00:00Z"}
	if _, err := pm.AddBundle(app.Bundle{Lang: "korean", WorkshopID: "3079466972", Title: "Rimworld Mod Korean"}, []byte(
		`<loadFolders><v1.6><li IfModActive="tester.a">Data/Mod A - 1000002</li><li IfModActive="tester.b">Data/Mod B - 1000003/1.6</li></v1.6></loadFolders>`)); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(map[string]any{"version": 1, "generated": pm.Generated, "langs": pm.Langs, "titles": pm.Titles})
	e.WriteFile(filepath.Join(e.App.Home, "cache", "steamDB.translations.json"), string(b))
	e.AddWorkshop("1000002", testkit.Sample("tester.a", "Mod A"))
	e.AddWorkshop("1000003", testkit.Sample("tester.b", "Mod B"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.a", "tester.b")
	scanNow(t, e)
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"pkg:tester.a", "pkg:tester.b"} {
		m, _ := ix.ResolveOne(p)
		got, _ := e.App.PackOffers(ix, m, false)
		if len(got) != 1 || got[0].WorkshopID != "3079466972" || got[0].Title != "Rimworld Mod Korean" {
			t.Errorf("%s: offers %+v", p, got)
		}
	}
	out := e.MustRun("translations", "subscribe", "--dry-run")
	if !strings.Contains(out, "1 subscription") || strings.Count(out, "Workshop 3079466972") != 1 {
		t.Errorf("translations subscribe --dry-run, want the bundle once:\n%s", out)
	}
}
