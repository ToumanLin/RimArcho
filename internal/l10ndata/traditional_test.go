package l10ndata

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 13 §1.1: a Traditional Chinese language name (script Hant, or region TW, HK or MO) picks
// the Traditional Chinese locale zh-TW, from ARCHO_LANG, ui.lang or the system; Simplified
// Chinese (Hans, CN, SG or no region) keeps zh.
func TestRule13TraditionalChineseDetection(t *testing.T) {
	t.Setenv("ARCHO_LANG", "")
	for input, want := range map[string]string{
		"zh-TW": "zh-TW", "zh-tw": "zh-TW", "zh-Hant-TW": "zh-TW", "zh-Hant": "zh-TW", "zh_TW.UTF-8": "zh-TW",
		"zh_TW.Big5": "zh-TW", "zh-HK": "zh-TW", "zh_HK.UTF-8": "zh-TW", "zh-Hant-HK": "zh-TW", "zh-MO": "zh-TW",
		"zh": "zh", "zh-CN": "zh", "zh-Hans-CN": "zh", "zh_CN.UTF-8": "zh", "zh-SG": "zh", "zh-Hans-HK": "zh",
	} {
		if got := ResolveLang(input); got != want {
			t.Errorf("ResolveLang(%q) = %q, want %q", input, got, want)
		}
	}
	t.Setenv("ARCHO_LANG", "zh-Hant-TW")
	if got := ResolveLang("en"); got != TraditionalChinese {
		t.Errorf("ARCHO_LANG zh-Hant-TW: %q", got)
	}
	if LanguageName(TraditionalChinese) == TraditionalChinese || LanguageName(TraditionalChinese) == LanguageName("zh") {
		t.Errorf("zh-TW is named %q", LanguageName(TraditionalChinese))
	}
	if got := DefaultPinnedTags(TraditionalChinese); got == englishPinnedTags || got == DefaultPinnedTags("zh") {
		t.Errorf("zh-TW has no tag preset of its own: %q", got)
	}
}

// The Traditional Chinese locale is written in Traditional characters with Taiwan's terms:
// no text holds a character only Simplified Chinese writes (the ones the Simplified locale
// uses) or a mainland term listed in testdata/zh-TW-not.txt (the mainland words for default,
// folder, load, software...), so a string copied from the Simplified locale fails here.
func TestTraditionalChineseWording(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("testdata", "zh-TW-not.txt"))
	if err != nil {
		t.Fatal(err)
	}
	var simplified string
	var terms []string
	for _, line := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
		switch {
		case line == "" || strings.HasPrefix(line, "#"):
		case simplified == "":
			simplified = line
		default:
			terms = append(terms, line)
		}
	}
	if len([]rune(simplified)) < 300 || len(terms) < 20 {
		t.Fatalf("zh-TW-not.txt has %d characters and %d terms", len([]rune(simplified)), len(terms))
	}
	table := Locales[TraditionalChinese]()
	for _, m := range []map[string]string{table.Text, table.ExtraText} {
		for key, text := range m {
			if i := strings.IndexAny(text, simplified); i >= 0 {
				r := []rune(text[i:])[0]
				t.Errorf("zh-TW %q: %q has the Simplified %q", key, text, string(r))
			}
			for _, term := range terms {
				if strings.Contains(text, term) {
					t.Errorf("zh-TW %q: %q says the mainland %q", key, text, term)
				}
			}
		}
	}
}
