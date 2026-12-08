package l10ndata

import "testing"

// 13 §1.1: the interface language is ARCHO_LANG, then ui.lang, then the system UI
// language ("auto" or nothing); a chosen locale is loaded once and shared.
func TestRule13LanguageOrderAndLoadOnce(t *testing.T) {
	t.Setenv("ARCHO_LANG", "ja")
	if got := ResolveLang("zh"); got != "ja" {
		t.Errorf("ARCHO_LANG ja, ui.lang zh: %q, want ja", got)
	}
	t.Setenv("ARCHO_LANG", "")
	if got := ResolveLang("zh"); got != "zh" {
		t.Errorf("ui.lang zh: %q, want zh", got)
	}
	sys := ResolveLang(systemLang())
	for _, v := range []string{"", "auto"} {
		if got := ResolveLang(v); got != sys {
			t.Errorf("ui.lang %q: %q, want the system language %q", v, got, sys)
		}
	}
	load, ok := Locales["zh"]
	if !ok {
		t.Fatal("no zh locale")
	}
	if a, b := load(), load(); a != b {
		t.Error("the zh locale is parsed again on a second use")
	}
}
