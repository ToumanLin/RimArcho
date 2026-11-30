package view

import "testing"

// 16 §2.10: a cluster links to the Can it run items about its first attributed Mod, with the
// match relateNeeds uses: a dependency that Mod needs, or a shared-log hint about it. Items
// merged into another, other Mods' items and unattributed clusters get none, and one
// cluster links to logRelatedMax items at most.
func TestRelateLogRows(t *testing.T) {
	dep := func(id, by string) Need {
		return Need{ID: id, Section: SectionStart, code: "dep.inactive", RequiredBy: []ModOwner{{ID: by}}, Title: id + " title", Text: id + " text"}
	}
	merged := dep("need:merged", "a")
	merged.Into = "need:dep-a"
	n := &Needs{Items: []Need{
		dep("need:dep-a", "a"),
		merged,
		dep("need:dep-b", "b"),
		{ID: "need:hint-a", Section: SectionHint, Mods: []string{"z", "a"}, Text: "hint about a"},
		{ID: "need:order", Section: SectionBefore, code: "order.wrong", Mods: []string{"a"}, Text: "order"},
		{ID: "need:hint-a2", Section: SectionHint, Mods: []string{"a"}, Text: "second hint"},
		{ID: "need:hint-a3", Section: SectionHint, Mods: []string{"a"}, Text: "third hint"},
	}}
	p := &LogPage{Rows: []LogRow{{ID: "E1", modID: "a"}, {ID: "E2", modID: "b"}, {ID: "E3"}, {ID: "E4", modID: "c"}}}
	RelateLogRows(p, n)
	got := func(r LogRow) string {
		s := ""
		for _, x := range r.Related {
			s += x.ID + "=" + x.Text + ";"
		}
		return s
	}
	if g, want := got(p.Rows[0]), "need:dep-a=need:dep-a title;need:hint-a=hint about a;need:hint-a2=second hint;"; g != want {
		t.Errorf("E1 related %q, want %q", g, want)
	}
	if g, want := got(p.Rows[1]), "need:dep-b=need:dep-b title;"; g != want {
		t.Errorf("E2 related %q, want %q", g, want)
	}
	if got(p.Rows[2]) != "" || got(p.Rows[3]) != "" {
		t.Errorf("unattributed %q, unrelated %q", got(p.Rows[2]), got(p.Rows[3]))
	}
	RelateLogRows(p, nil) // Can it run not built yet: the rows stay
	RelateLogRows(nil, n)
}
