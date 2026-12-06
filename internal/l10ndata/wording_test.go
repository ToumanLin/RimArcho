package l10ndata

import (
	"fmt"
	"slices"
	"testing"
)

// A shown text is traced back to its English format and arguments (a hidden Can it run item,
// 16 §2.14): arguments in a translation's own order, a count as a number, English singulars.
func TestWordingOf(t *testing.T) {
	key := "%s is not an exact copy of %s; nothing was moved (move it out of Mods/ yourself if you do not need it)"
	zh := Locales["zh"]().Text[key]
	w, ok := WordingOf("zh", fmt.Sprintf(zh, `D:\a`, `D:\b`))
	if !ok || w.Format != key || !slices.Equal(w.Args, []string{`D:\a`, `D:\b`}) {
		t.Fatalf("positional: %+v %v", w, ok)
	}
	if w, ok := WordingOf("ja", fmt.Sprintf(Locales["ja"]().Text["%d mods"], 7)); !ok || w.Format != "%d mods" || fmt.Sprint(FormatArgs(w.Format, w.Args)) != "[7]" {
		t.Fatalf("count: %+v %v", w, ok)
	}
	if w, ok := WordingOf("en", "Core has 1 translation pack that is off"); !ok || w.Format != "%s has %d translation packs that are off" || w.English() != "Core has 1 translation pack that is off" {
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
