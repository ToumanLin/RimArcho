package view

import (
	"strings"
	"testing"
)

// rule163Item is a row as ModItem indexes it: names (name and alias), author and the
// free text, lower case.
func rule163Item(name, alias, author string) Item {
	it := Item{Name: name, Author: author}
	it.names = strings.ToLower(name + " " + alias)
	it.author = strings.ToLower(author)
	it.text = it.names + " " + it.author
	return it
}

func rule163Names(items []Item, q string) string {
	var out []string
	for _, i := range ParseQuery(q).Filter(items, MatchFacts{}) {
		out = append(out, items[i].Name)
	}
	return strings.Join(out, ",")
}

// 16 §3.7: a free word is a case-insensitive substring of the name, alias or author; all free
// words must match; name: and author: look only there; id: takes a package ID substring, an
// exact Workshop ID or a #reference; - negates; "quoted text" is one word; has:note / has:alias
// / category: / lang: match the row's facts; a single free word that matches nothing falls
// back to its letters in order in the name (hsl finds Hair Style Lib).
func TestRule163SearchSyntax(t *testing.T) {
	t.Parallel()
	hsl := rule163Item("Hair Style Lib", "", "Someone")
	hsl.Package, hsl.Workshop, hsl.Ref = "some.hairstyle", "1234567", "#a1"
	ce := rule163Item("Combat Extended", "CE", "N7Huntsman")
	ce.Package, ce.Workshop, ce.Ref, ce.Note, ce.Alias, ce.Cat, ce.Lang = "ceteam.combatextended", "2890901044", "#b2", "keep", true, "code", "own"
	harmony := rule163Item("Harmony", "", "Brrainz")
	harmony.Package, harmony.Workshop, harmony.Ref, harmony.Cat, harmony.Lang = "brrainz.harmony", "2009463077", "#c3", "library", "none"
	items := []Item{hsl, ce, harmony}
	for q, want := range map[string]string{
		"COMBAT":                      "Combat Extended",                 // case-insensitive substring of the name
		"ce":                          "Combat Extended",                 // the alias
		"brrainz":                     "Harmony",                         // the author
		"combat huntsman":             "Combat Extended",                 // every free word must match
		"combat brrainz":              "",                                // AND, not OR
		"name:brrainz":                "",                                // name: is the name and alias only
		"name:ce":                     "Combat Extended",                 // name: includes the alias
		"author:brrainz":              "Harmony",                         // author: only the author
		"author:harmony":              "",                                // author: not the name
		"id:combatext":                "Combat Extended",                 // a package ID substring
		"id:2009463077":               "Harmony",                         // an exact Workshop ID
		"id:200946":                   "",                                // a Workshop ID is not a substring
		"id:#a1":                      "Hair Style Lib",                  // a #reference
		"-harmony":                    "Hair Style Lib,Combat Extended",  // negation
		`"style lib"`:                 "Hair Style Lib",                  // quoted words stay together
		`"lib style"`:                 "",                                // a quoted phrase is one substring
		"has:note":                    "Combat Extended",                 // has:note
		"has:alias":                   "Combat Extended",                 // has:alias
		"category:library":            "Harmony",                         // category:
		"lang:own":                    "Combat Extended",                 // lang:
		"-lang:none":                  "Hair Style Lib,Combat Extended",  // a negated lang:
		"hsl":                         "Hair Style Lib",                  // letters in order, as nothing contains hsl
		"hsl harmony":                 "",                                // the fallback is for one free word only
		"":                            "Hair Style Lib,Combat Extended,Harmony",
	} {
		if got := rule163Names(items, q); got != want {
			t.Errorf("%q: got %q, want %q", q, got, want)
		}
	}
	// no name contains "hr", so its letters in order find both names that have them
	if got := rule163Names(items, "hr"); got != "Hair Style Lib,Harmony" {
		t.Errorf("hr: got %q, want the letters in order in both names", got)
	}
	if got := rule163Names(items, "harm"); got != "Harmony" {
		t.Errorf("harm: got %q; a substring match leaves the subsequence fallback out", got)
	}
}
