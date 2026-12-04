package gui

import (
	"io/fs"
	"strings"
	"testing"
)

// 16 §2.9: a confirmed op on a selection names the selected copies it does not apply to,
// never leaving them out without a word (VM round 1.1.9 V3: a resubscribe of a mixed
// selection). The confirmation of every previewed op carries leftOut's lines.
func TestSelectionConfirmNamesLeftOut(t *testing.T) {
	t.Parallel()
	b, err := fs.ReadFile(assets, "assets/js/library.js")
	if err != nil {
		t.Fatal(err)
	}
	lib := string(b)
	for _, want := range []string{
		"pop.confirm(p.title, [...p.lines, ...leftOut(copies, o.label)]",
		`Tf("%s: left out, %s does not apply to it", n, label)`,
		"if (sel.length <= copies.length) return [];",
	} {
		if !strings.Contains(lib, want) {
			t.Errorf("library.js lacks %s", want)
		}
	}
}
