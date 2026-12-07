package tui

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// rule164W2Stop is the ideographic full stop (U+3002) that ends a Chinese sentence.
var rule164W2Stop = string(rune(0x3002))

// rule164W2Model is a Can it run page on synthetic data with problems of several kinds: Core
// missing from the list, two Mods before the one they require, and a missing requirement.
func rule164W2Model(t *testing.T) *model {
	t.Helper()
	e := testkit.New(t)
	e.AddWorkshop("2009463077", testkit.Mod{PackageID: "brrainz.harmony", Name: "Harmony"})
	a := testkit.Sample("tester.a", "Alpha")
	a.Deps = []string{"brrainz.harmony"}
	e.AddWorkshop("1001", a)
	c := testkit.Sample("tester.c", "Gamma")
	c.Deps = []string{"brrainz.harmony"}
	e.AddWorkshop("1002", c)
	b := testkit.Sample("tester.b", "Beta")
	b.Deps = []string{"tester.gone"}
	e.WriteMod(filepath.Join(e.Game, "Mods", "B"), b)
	e.WriteModsConfig("1.6.4633 rev1261", "tester.a", "tester.c", "brrainz.harmony", "tester.b")
	e.WriteFile(filepath.Join(e.Steam, "steam.exe"), "")
	e.AddEnv(false)
	e.MustRun("scan")
	m := direct(t, e, 160, 46)
	m.tab = tabProblems
	return m
}

// 16 §5: each Can it run item is one sentence in plain words; finding codes, #refs, pkg: and
// p: never appear in an item, a key label or on the screen; the top bar's count equals the
// counted items, and the order violations are one item counted once (16 §5 "Counts"); Core
// missing or out of place offers S sort (16 §5 T1).
// This is TestT8NeedsReal's check on synthetic data, so it runs in every suite.
func TestRule164W2NeedsPlainWordsOnFixture(t *testing.T) {
	m := rule164W2Model(t)
	defer SetLang("en")
	for _, lang := range []string{"en", "zh"} {
		SetLang(lang)
		m.loadProblems()
		if len(m.prob.items) < 2 {
			t.Fatalf("[%s] %d items on a list with three problems", lang, len(m.prob.items))
		}
		if got, want := m.needCount(), countedNeeds(m); got != want {
			t.Errorf("[%s] top bar %d, counted items %d", lang, got, want)
		}
		t.Logf("[%s] %q", lang, needItems(m))
		sortKey, core := false, false
		for i, it := range m.prob.items {
			if it.text == "" || strings.Contains(it.text, "\n") || strings.Contains(strings.TrimSuffix(it.text, "."), ". ") ||
				strings.Count(strings.TrimSuffix(it.text, rule164W2Stop), rule164W2Stop) > 0 {
				t.Errorf("[%s] item %d is not one sentence: %q", lang, i, it.text)
			}
			if leakRe.MatchString(it.text) {
				t.Errorf("[%s] item %d shows a code or a ref: %q", lang, i, it.text)
			}
			for _, k := range it.keys {
				if leakRe.MatchString(k.label) {
					t.Errorf("[%s] key label shows a code or a ref: %q", lang, k.label)
				}
				if k.key == "S" && strings.Contains(it.text, "Core") {
					sortKey = true
				}
			}
			core = core || strings.Contains(it.text, "Core")
			m.prob.cursor, m.prob.off = i, 0
			for _, l := range m.needLines(4000) {
				if p := ansi.Strip(l); leakRe.MatchString(p) {
					t.Errorf("[%s] screen line shows a code or a ref: %q", lang, p)
				}
			}
		}
		folds := 0
		for _, it := range m.prob.items {
			if it.fold && len(it.parts) == 2 && it.counted {
				folds++
			}
		}
		if folds != 1 {
			t.Errorf("[%s] the two order violations are not one counted item: %q", lang, needItems(m))
		}
		if !core || !sortKey {
			t.Errorf("[%s] no item offers S sort for Core missing / out of order; items: %v", lang, needItems(m))
		}
	}
}

// 16 §7 "Icons": the Nerd Font icon set (ui.icons nerd) uses only the Font Awesome 4 range,
// U+F000–U+F2FF, which every Nerd Font carries.
func TestRule167W2NerdIconsInFA4Range(t *testing.T) {
	v := reflect.ValueOf(nerdIcons)
	for i := 0; i < v.NumField(); i++ {
		for _, r := range v.Field(i).String() {
			if r < 0xF000 || r > 0xF2FF {
				t.Errorf("nerd icon %s is U+%04X, outside the FA4 range", v.Type().Field(i).Name, r)
			}
		}
	}
}
