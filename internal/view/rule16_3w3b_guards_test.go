package view

import (
	"strings"
	"testing"
)

func rule163w3bNames(items []Item, q string) string {
	var out []string
	for _, i := range ParseQuery(q).Filter(items, MatchFacts{}) {
		out = append(out, items[i].Name)
	}
	return strings.Join(out, ",")
}

// 16 §3.7: tags:<name> (what a tag click in the filter bar sets) keeps the Mods with exactly
// that tag, case ignored: a longer tag that contains it is not matched; tag: matches loosely.
func TestRule1637w3TagsIsExact(t *testing.T) {
	t.Parallel()
	items := []Item{{Name: "Short", Tags: []string{"Faction"}}, {Name: "Long", Tags: []string{"Factions"}}, {Name: "None"}}
	for q, want := range map[string]string{
		"tags:faction":  "Short",
		"tags:Factions": "Long",
		"tags:fact":     "",
		"-tags:faction": "Long,None",
		"tag:faction":   "Short,Long",
	} {
		if got := rule163w3bNames(items, q); got != want {
			t.Errorf("%s: %q, want %q", q, got, want)
		}
	}
}

// 16 §3.5: in the command palette a word may have typos at a word start (score 3): one edit for
// words of 4–7 letters, two for 8 or more, none for shorter ones.
func TestRule1635w3TypoBudget(t *testing.T) {
	t.Parallel()
	e := PalEntry{Name: "Mechanoids Expanded"}
	for q, want := range map[string]int{
		"mecahnox": 3, // 8 letters, two edits
		"mecahnx":  0, // 7 letters, two edits
		"mecahnoi": 3, // 8 letters, one edit
		"mecahn":   3, // 6 letters, one edit
		"mexh":     3, // 4 letters, one edit
		"mxh":      0, // 3 letters: exact only
	} {
		if got := PalScore(q, e); got != want {
			t.Errorf("PalScore(%q) = %d, want %d", q, got, want)
		}
	}
}
