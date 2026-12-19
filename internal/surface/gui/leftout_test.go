package gui

import (
	"io/fs"
	"strings"
	"testing"
)

// 16 §2.9: a confirmed op on a selection names the selected copies it does not apply to,
// never leaving them out without a word (VM round 1.1.9 V3: a resubscribe of a mixed
// selection). The confirmation of every previewed op carries leftOut's lines (library.js
// hands them to copyop.js runCopyOp as o.more, which adds them to the confirmation), counted
// against the selection only when the op was asked of it: a details button acts on one copy.
// What the lines say (one per Mod, at most five) is testdata/leftout.mjs.
func TestSelectionConfirmNamesLeftOut(t *testing.T) {
	t.Parallel()
	b, err := fs.ReadFile(assets, "assets/js/library.js")
	if err != nil {
		t.Fatal(err)
	}
	lib := string(b)
	for _, want := range []string{
		"more: leftOut(copies, among, ops.op(code).label),",
		// the selection's callers say what was selected; a details button (one copy) does not
		"b.onclick = () => run(c, copies, selected());",
		"run(c, by.get(c), selected());",
		`run(c, c === "alias" ? [i] : by.get(c), copies)`,
	} {
		if !strings.Contains(lib, want) {
			t.Errorf("library.js lacks %s", want)
		}
	}
	b, err = fs.ReadFile(assets, "assets/js/copyop.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"pop.confirm(p.title, [...p.lines, ...more]", "LibraryPreview(k, refs), (k, p) => o.done(api.LibraryDo(k, pop.previewOk(p, refs)), false), more)"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("copyop.js lacks %s", want)
		}
	}
}
