package l10ndata

import (
	"fmt"
	"slices"
	"testing"
)

// 16 §4.1: identify generated summaries separately from translated names in all locales.
func TestDetailCapabilityAndSummaryWording(t *testing.T) {
	for _, lang := range []string{"zh", TraditionalChinese, "ja", "ko", "ru"} {
		table := Locales[lang]()
		for _, key := range []string{"Capability", "None detected", "Machine summary"} {
			if got := table.Text[key]; got == "" || got == key {
				t.Errorf("%s lacks %q", lang, key)
			}
		}
	}
}

// A shown text is traced back to its English format and arguments (a hidden Can it run item,
// 16 §2.14): arguments in a translation's own order, a count as a number, English singulars.
func TestWordingOf(t *testing.T) {
	key := "%s is not an exact copy of %s. Nothing was moved. If it isn't needed, move it out of Mods/ by hand."
	zh := Locales["zh"]().Text[key]
	w, ok := WordingOf("zh", fmt.Sprintf(zh, `D:\a`, `D:\b`))
	if !ok || w.Format != key || !slices.Equal(w.Args, []string{`D:\a`, `D:\b`}) {
		t.Fatalf("positional: %+v %v", w, ok)
	}
	if w, ok := WordingOf("ja", fmt.Sprintf(Locales["ja"]().Text["%d mods"], 7)); !ok || w.Format != "%d mods" || fmt.Sprint(FormatArgs(w.Format, w.Args)) != "[7]" {
		t.Fatalf("count: %+v %v", w, ok)
	}
	if w, ok := WordingOf("en", "Core: 1 translation pack disabled"); !ok || w.Format != "%s: %d translation packs disabled" || w.English() != "Core: 1 translation pack disabled" {
		t.Fatalf("English singular: %+v %v", w, ok)
	}
	if _, ok := WordingOf("zh", "not a sentence anyone wrote"); ok {
		t.Fatal("matched a text no format makes")
	}
	// language not known: the format that says most of it
	if w, ok := WordingIn([]string{"en", "zh"}, fmt.Sprintf(zh, "x", "y")); !ok || w.Format != key {
		t.Fatalf("any language: %+v", w)
	}
}
