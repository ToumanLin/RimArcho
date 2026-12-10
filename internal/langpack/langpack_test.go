package langpack

import (
	"slices"
	"testing"
)

const (
	zh = "chinesesimplified"
	ja = "japanese"
	ko = "korean"
	ru = "russian"
)

// Native words are written as escapes: source files stay in English (17 §4).
var (
	hanzi   = "\u6c49\u5316"                   // "Chinese localisation"
	nihongo = "\u65e5\u672c\u8a9e\u7ffb\u8a33" // "Japanese translation"
	kana    = "\u3072\u3089\u304c\u306a"
	hangul  = "\ud55c\uad6d\uc5b4"
	russky  = "\u0420\u0443\u0441\u0438\u0444\u0438\u043a\u0430\u0442\u043e\u0440" // "Russifier"
	ukr     = "\u0423\u043a\u0440\u0430\u0457\u043d\u0441\u044c\u043a\u0430"       // "Ukrainian"
)

func TestKey(t *testing.T) {
	for in, want := range map[string]string{
		"ChineseSimplified":                            zh,
		"ChineseSimplified (\u7b80\u4f53\u4e2d\u6587)": zh,
		"Chinese_Simplified":                           zh,
		"Japanese (\u65e5\u672c\u8a9e)":                ja,
		"Russian":                                      ru,
	} {
		if got := Key(in); got != want {
			t.Errorf("Key(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestClassify(t *testing.T) {
	link := []string{"author.content"}
	cases := []struct {
		name string
		m    Mod
		lang string
		want Tier
	}{
		{"language only with a link", Mod{Langs: []string{zh}, Links: link}, zh, Sure},
		{"patches and textures are allowed", Mod{Langs: []string{ja}, Links: link}, ja, Sure},
		{"no link", Mod{Langs: []string{zh}}, zh, None},
		{"only the game", Mod{Langs: []string{zh}, Links: []string{"ludeon.rimworld", "ludeon.rimworld.ideology"}}, zh, None},
		{"a pack for a framework", Mod{Langs: []string{ru}, Links: []string{"unlimitedhugs.hugslib"}}, ru, Sure},
		{"other language folder", Mod{Langs: []string{ru}, Links: link}, zh, None},
		{"defs without keyword", Mod{Langs: []string{zh}, Defs: true, Links: link}, zh, None},
		{"defs with keyword", Mod{Names: []string{"Thing " + hanzi}, Defs: true, Links: link}, zh, Maybe},
		{"dll with translation word and folder", Mod{Names: []string{"Thing Translation"}, Langs: []string{ko}, DLL: true, Links: link}, ko, Maybe},
		{"dll with translation word, no folder", Mod{Names: []string{"Thing Translation"}, DLL: true, Links: link}, ko, None},
		{"japanese title is not chinese", Mod{Names: []string{"Thing " + nihongo}, Defs: true, Links: link}, zh, None},
		{"japanese title is japanese", Mod{Names: []string{"Thing " + nihongo}, Defs: true, Links: link}, ja, Maybe},
		{"kana rules chinese out", Mod{Names: []string{kana + " zh"}, DLL: true, Links: link}, zh, None},
		{"korean word", Mod{Names: []string{"Thing " + hangul}, DLL: true, Links: link}, ko, Maybe},
		{"russian word", Mod{Names: []string{russky + " Thing"}, DLL: true, Links: link}, ru, Maybe},
		{"ukrainian is not russian", Mod{Names: []string{ukr + " " + russky}, DLL: true, Links: link}, ru, None},
		{"code in packageId", Mod{PackageID: "someone.thing.ru", Defs: true, Links: link}, ru, Maybe},
		// an author's namespace is no language: jp.adjacentlight, jp.animalslikehay (study §7.3)
		{"code as the packageId's namespace", Mod{PackageID: "jp.thing", Names: []string{"Thing"}, DLL: true, Links: link}, ja, None},
		{"code after the namespace", Mod{PackageID: "someone.thing.jp", DLL: true, Links: link}, ja, Maybe},
	}
	for _, c := range cases {
		if got := Classify(c.m, c.lang); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestTargets(t *testing.T) {
	cands := []Candidate{
		{"ludeon.rimworld", nil},
		{"oskar.vfecore", []string{"Vanilla Expanded Framework"}},
		{"oskar.vte", []string{"Vanilla Traits Expanded"}},
		{"ghost.notinstalled", nil},
	}
	cases := []struct {
		pack    Mod
		targets []string
		also    []string
	}{
		{Mod{Names: []string{"Vanilla Traits Expanded " + hanzi}}, []string{"oskar.vte"}, []string{"ludeon.rimworld", "oskar.vfecore", "ghost.notinstalled"}},
		{Mod{Names: []string{"[1.6] Vanilla Traits Expanded - Russian"}}, []string{"oskar.vte"}, nil},
		{Mod{PackageID: "rwzh.chinesepack.vanillatraitsexpanded", Names: []string{hanzi}}, []string{"oskar.vte"}, nil},
		{Mod{Names: []string{"Something Else zh"}}, nil, nil},
	}
	for _, c := range cases {
		got, also := Targets(c.pack, cands)
		if !slices.Equal(got, c.targets) {
			t.Errorf("%v: targets %v, want %v", c.pack.Names, got, c.targets)
		}
		if c.also != nil && !slices.Equal(also, c.also) {
			t.Errorf("%v: also %v, want %v", c.pack.Names, also, c.also)
		}
	}
}
