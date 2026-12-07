package view

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/store"
)

func rule163w3Names(items []Item, q string, f MatchFacts) string {
	var out []string
	for _, i := range ParseQuery(q).Filter(items, f) {
		out = append(out, items[i].Name)
	}
	return strings.Join(out, ",")
}

// 16 §3.7: content: / type: read the snapshot's content kinds: assembly has a DLL, xml has
// none (xml-only), language is a pack of only Languages (language-pack); a row with no
// content record matches none of them.
func TestRule163ContentKinds(t *testing.T) {
	t.Parallel()
	code := rule163Item("Code", "", "")
	code.ID = "1"
	xml := rule163Item("Xml", "", "")
	xml.ID = "2"
	pack := rule163Item("Pack", "", "")
	pack.ID = "3"
	unread := rule163Item("Unread", "", "")
	unread.ID = "4"
	items := []Item{code, xml, pack, unread}
	f := MatchFacts{Content: map[string]int{"1": store.HasDLL | store.HasDefsPatch, "2": store.HasDefsPatch, "3": store.HasLanguages}}
	for q, want := range map[string]string{
		"content:assembly":   "Code",
		"type:assembly":      "Code",
		"content:xml":        "Xml,Pack",
		"type:xml-only":      "Xml,Pack",
		"content:language":   "Pack",
		"type:language-pack": "Pack",
		"-content:assembly":  "Xml,Pack,Unread",
	} {
		if got := rule163w3Names(items, q, f); got != want {
			t.Errorf("%q: got %q, want %q", q, got, want)
		}
	}
	if !ParseQuery("content:xml").NeedsContent() || ParseQuery("type:workshop").NeedsContent() {
		t.Error("only content kinds ask for the file lists")
	}
}

// 16 §3.7: has:problem is an actionable item: not a row whose only mark is a hint (corpus)
// or the version reminder, nor an unloadable dim row; has:error is a load failure (an error
// or a log error, or a missing Mod).
func TestRule163HasProblemAndError(t *testing.T) {
	t.Parallel()
	names := []string{"Warn", "Err", "Log", "Hint", "Version", "Dim", "Missing", "Fine"}
	status := map[string]int{"Warn": StatusWarn, "Err": StatusErr, "Log": StatusLog, "Hint": StatusHint, "Version": StatusVersion}
	var items []Item
	for _, n := range names {
		it := rule163Item(n, "", "")
		it.ID = n
		it.Dim = n == "Dim"
		it.Missing = n == "Missing"
		items = append(items, it)
	}
	f := MatchFacts{Status: status}
	if got := rule163w3Names(items, "has:problem", f); got != "Warn,Err,Log,Missing" {
		t.Errorf("has:problem: %q", got)
	}
	if got := rule163w3Names(items, "has:error", f); got != "Err,Log,Missing" {
		t.Errorf("has:error: %q", got)
	}
}

// 16 §3.7: completion offers lang:'s three values own, pack, none.
func TestRule163LangCompletion(t *testing.T) {
	t.Parallel()
	for q, want := range map[string]string{"la": "ng:", "lang:o": "wn", "lang:p": "ack", "lang:n": "one", "-lang:p": "ack"} {
		if got := CompleteQuery(q, nil); got != want {
			t.Errorf("%q: %q, want %q", q, got, want)
		}
	}
}
