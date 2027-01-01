package view

import (
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/l10ndata"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// searchLangs are the interface's languages, each with a word file.
var searchLangs = []string{"en", "zh", "zh-TW", "ja", "ko", "ru"}

func inLang(t *testing.T, lang string) {
	t.Helper()
	was := Lang()
	SetLang(lang)
	t.Cleanup(func() { SetLang(was) })
}

// TestRule16SearchFindsEverything: every page of the sidebar and its foot, every section with
// a fixed place, and every group, section and row of Settings is found by its own name, in
// each interface language, by the window's search (16 §3.5, GitHub #105).
func TestRule16SearchFindsEverything(t *testing.T) {
	e := testkit.New(t)
	e.AddEnv(false)
	for _, lang := range searchLangs {
		t.Run(lang, func(t *testing.T) {
			inLang(t, lang)
			settings := SettingPlaces(SettingsPage(e.App, nil))
			if len(settings) < 60 {
				t.Fatalf("only %d places in Settings", len(settings))
			}
			all := SearchEntries(settings)
			for _, want := range slices.Concat(PagePlaces(), SectionPlaces(), settings) {
				got := PalRankPage(want.Name, "library", all)
				if !slices.ContainsFunc(got, func(g PalEntry) bool { return g.Name == want.Name && g.Where == want.Where }) {
					t.Errorf("%q (%s, %s) is not found by its name", want.Name, want.Where, want.ID)
				}
			}
		})
	}
}

// TestRule16SearchWords: the other words that find a place come from a file per language; each
// language has one, for the same places, and each place exists (16 §3.5).
func TestRule16SearchWords(t *testing.T) {
	e := testkit.New(t)
	e.AddEnv(false)
	inLang(t, "en")
	known := map[string]bool{}
	for _, p := range slices.Concat(PagePlaces(), SectionPlaces()) {
		known[p.ID] = true
	}
	for _, g := range SettingsPage(e.App, nil) {
		known[PageSettings+"/"+g.Key] = true
		for _, s := range g.Sections {
			known[PageSettings+"/"+s.Key] = true
		}
		for _, s := range SettingSections([]SettingGroup{g}) {
			for _, it := range s.Items {
				known[PageSettings+"/"+settingKey(it)] = true
			}
		}
	}
	known[PageSettings+"/ui.rowlook"] = true
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" { // the Steam Connector's rows are there only on Windows x64
		known[PageSettings+"/account.connector"], known[PageSettings+"/workshop.engine"] = true, true
	}
	en := l10ndata.SearchWords("en")
	for key := range en {
		if !known[key] {
			t.Errorf("locale/en/search.txt: no place %q", key)
		}
	}
	for _, lang := range searchLangs {
		words := l10ndata.SearchWords(lang)
		for key := range words {
			if en[key] == nil {
				t.Errorf("locale/%s/search.txt: %q is not in the English file", lang, key)
			}
			if slices.Contains(words[key], "") {
				t.Errorf("locale/%s/search.txt: %q has an empty word", lang, key)
			}
		}
		for key := range en {
			if words[key] == nil {
				t.Errorf("locale/%s/search.txt: no line for %q", lang, key)
			}
		}
	}
	dirs, err := os.ReadDir("../l10ndata/locale")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range dirs {
		if d.IsDir() && !slices.Contains(searchLangs, d.Name()) {
			t.Errorf("locale/%s is a language this test does not cover", d.Name())
		}
	}
}

// TestRule16SearchRanking: what the program has comes before Mods named alike, a Mod or a
// place is not found by letters scattered over its name, and at most the first Mods stay
// (16 §3.5).
func TestRule16SearchRanking(t *testing.T) {
	inLang(t, "en")
	all := SearchEntries([]PalEntry{{Kind: PalPlace, ID: "settings@Network/Proxy", Name: "Proxy", Where: "Settings"}})
	for _, n := range []string{"Proxy", "Proxy Two", "Proxy Three", "Pretty roads, oxen and yaks"} {
		all = append(all, PalEntry{Kind: PalMod, ID: n, Name: n})
	}
	got := PalRankPage("proxy", "library", all)
	var names []string
	for _, e := range CapMods(got, 2) {
		names = append(names, e.Name)
	}
	if s := strings.Join(names, "|"); s != "Proxy|Proxy|Proxy Two" || got[0].Kind != PalPlace {
		t.Errorf("proxy found %s (first kind %d)", s, got[0].Kind)
	}
	for q, want := range map[string]string{"textures": "Texture optimisation", "lag": "Performance reports", "dds": "Texture optimisation"} {
		if got := PalRankPage(q, "library", all); len(got) == 0 || got[0].Name != want {
			t.Errorf("%q does not find %q first: %v", q, want, got)
		}
	}
	if got := PalRankPage("", "library", all); slices.ContainsFunc(got, func(e PalEntry) bool { return e.Kind == PalPlace || e.Kind == PalMod }) {
		t.Error("an empty search lists places or Mods")
	}
}
