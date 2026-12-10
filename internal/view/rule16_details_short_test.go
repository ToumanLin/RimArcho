package view_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §4.1 (2026-12-09, the maintainer's decision): the details pane's actions are a word or
// two, not sentences: every op the pane shows (a detail op or a version op, group 4) whose
// label is longer than two words has a Short of at most two words, and the label stays
// whole as the button's hover text and accessible name, so nothing is deleted for the agent
// that reads it; the menu keeps the label. An op's key does not change with it.
func TestRule16DetailsShortActions(t *testing.T) {
	t.Parallel()
	words := func(s string) int { return len(strings.Fields(s)) }
	for _, o := range view.OpTable() {
		if !o.Detail && o.Group != 4 {
			continue
		}
		shown := o.Label
		if o.Short != "" {
			shown = o.Short
			if o.Short == o.Label || !strings.Contains(o.Label, " ") {
				t.Errorf("%s: a short label %q for a label that is already short (%q)", o.Code, o.Short, o.Label)
			}
		}
		if o.Code == view.OpLinked { // a field's own words (FieldLinked), not a button of the bar
			continue
		}
		if words(shown) > 2 {
			t.Errorf("%s: the details pane shows %q; give it a Short of a word or two, the label stays its hover text", o.Code, shown)
		}
		if one := view.OpOf(o.Code); one.Short != o.Short || one.Key != o.Key {
			t.Errorf("%s: OpOf %+v differs from OpTable %+v", o.Code, one, o)
		}
	}
	if pin := view.OpOf(view.OpPin); pin.Short != "backup" || pin.Label != "backup this version" {
		t.Errorf("backup: %+v", pin)
	}
}
