package langpack

import (
	"slices"
	"testing"
)

const en = English

// TestClassifyEnglish: Languages/English alone says nothing (almost every Mod ships it); a pack
// for an English player says English in a name, and another language's translation word rules
// it out (05 §5.8, study §9).
func TestClassifyEnglish(t *testing.T) {
	link := []string{"author.content"}
	cases := []struct {
		name string
		m    Mod
		want Tier
	}{
		{"English folder only", Mod{Names: []string{"Medieval Quest Rewards"}, Langs: []string{en}, Links: link}, None},
		{"says English", Mod{Names: []string{"Rabbie The Moonrabbit - English Patch"}, Langs: []string{en}, Links: link}, Sure},
		{"packageId says it", Mod{PackageID: "sunny.rabbieenglishpatch", Names: []string{"Rabbie Patch"}, Langs: []string{en}, Links: link}, None},
		{"eng token", Mod{Names: []string{"Gene agent - ENG"}, Langs: []string{en}, Links: link}, Sure},
		{"a Chinese pack shipping English too", Mod{Names: []string{"Helldivers " + hanzi}, Langs: []string{zh, en}, Links: link}, None},
		{"a DLL: maybe", Mod{Names: []string{"Kurin English Translation"}, Langs: []string{en}, DLL: true, Links: link}, Maybe},
		{"a translation word is not enough", Mod{Names: []string{"Auto Translation"}, Langs: []string{en}, DLL: true, Links: link}, None},
		{"no link", Mod{Names: []string{"Kurin English Translation"}, Langs: []string{en}}, None},
	}
	for _, c := range cases {
		if got := Classify(c.m, en); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// TestTitleNamesPack: the map's title rule (study §6): "en" is Spanish's "in", a Japanese title
// is no Chinese pack, English needs more than "EN".
func TestTitleNamesPack(t *testing.T) {
	cases := []struct {
		title  string
		tagged bool
		lang   string
		want   bool
	}{
		{"Prison Labor en Español", true, en, false},
		{"Prison Labor en Español", true, "spanish", true},
		{"Digital Storage beta: EN Translation", false, en, true},
		{"RimLife Expansion Enemy Faction EN", false, en, false},
		{"RimLife Expansion Enemy Faction EN", true, en, true},
		{"[1.2]Silkiera Race(English)", false, en, true},
		{"Tinimar the Harfling " + nihongo, false, zh, false},
		{"Tinimar the Harfling " + nihongo, false, ja, true},
		{"Shuttle Dock" + hanzi, false, zh, true},
		{"Star Wars Bacta " + hanzi, false, ko, false},
		{"Swords (Continued) ru", false, ru, true},
	}
	for _, c := range cases {
		if got := TitleNamesPack(c.title, c.tagged, c.lang); got != c.want {
			t.Errorf("TitleNamesPack(%q, %v, %s) = %v, want %v", c.title, c.tagged, c.lang, got, c.want)
		}
	}
}

// TestWithoutFamilyTag: a language word the original's name has too is a family tag.
func TestWithoutFamilyTag(t *testing.T) {
	if TitleNamesPack(Without("[KR] Star Wars Separatist Army", "[KR] Star Wars: Droids"), false, ko) {
		t.Error("[KR] taken from the original's name still names Korean")
	}
	if !TitleNamesPack(Without("Giver Korean Translation", "Giver"), false, ko) {
		t.Error("a pack's own Korean word dropped")
	}
}

// TestTargetsAddOnBase: an add-on's pack requires the add-on and its base; only the add-on is
// translated.
func TestTargetsAddOnBase(t *testing.T) {
	pack := Mod{Names: []string{"ReGrowth 2: Aspen RUS"}}
	cands := []Candidate{{PackageID: "1", Names: []string{"ReGrowth 2"}}, {PackageID: "2", Names: []string{"ReGrowth 2: Aspen"}}}
	targets, also := Targets(pack, cands)
	if !slices.Equal(targets, []string{"2"}) || !slices.Equal(also, []string{"1"}) {
		t.Errorf("targets %v also %v, want [2] [1]", targets, also)
	}
}

// TestSearchMatch: the title-search fallback's guards (study §6.1).
func TestSearchMatch(t *testing.T) {
	cases := []struct {
		mod, title string
		tagged     bool
		lang       string
		want       bool
	}{
		{"Grudges!", "Grudges! " + hanzi, false, zh, true},
		{"Shuttle Dock", "Shuttle Dock" + hanzi, false, zh, true},
		{"Power++", "Power Switch " + hanzi, false, zh, false},
		{"Power++", "Smart Power " + hanzi, false, zh, false},
		{"Destiny Exotic Weapons", "Destiny Exotic Weapons Mega Pack " + hanzi, false, zh, true},
		{"Field Medic", "Field Medic " + nihongo, false, zh, false},
		{"Field Medic", "Field Medic " + nihongo, false, ja, true},
		{"Vehicle Framework", "Vehicle Framework RU", false, ru, false},
		{"Vehicle Framework", "Vehicle Framework RU", true, ru, true},
		{"Vehicle Framework", "Vehicle Framework Russian Language", false, ru, true},
		{"Miho, the celestial fox", "Miho, the celestial fox - English Translation", false, en, true},
		{"[KR] Star Wars: Droids", "[KR] Star Wars Mechanoid its Droid", false, ko, false},
	}
	for _, c := range cases {
		if got := SearchMatch(c.mod, c.title, c.tagged, c.lang); got != c.want {
			t.Errorf("SearchMatch(%q, %q, %v, %s) = %v, want %v", c.mod, c.title, c.tagged, c.lang, got, c.want)
		}
	}
}

func TestLanguageName(t *testing.T) {
	for in, want := range map[string]string{
		"ChineseSimplified (\u7b80\u4f53\u4e2d\u6587)": "Chinese (Simplified)",
		"PortugueseBrazilian":                          "Portuguese (Brazil)",
		"Klingon":                                      "",
	} {
		if got := Name(in); got != want {
			t.Errorf("Name(%q) = %q, want %q", in, got, want)
		}
	}
}
