package gui

import (
	"io/fs"
	"strings"
	"testing"
)

// 16 §2.5 (GitHub #71): in the editor ] is the next copy of each selected Mod and [ the
// previous, both one verb that calls API.Rotate; the row menu's "next copy" runs the same
// verb, and a selection of several rows is put back on the rows afterwards.
func TestRule16EditorRotateKeys(t *testing.T) {
	t.Parallel()
	b, err := fs.ReadFile(assets, "assets/js/main.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	for _, want := range []string{
		`"]": () => verb("rotate")`, `"[": () => verb("rotate-back")`,
		`rotate: "rotate"`, // the menu's op is the verb
		`api.Rotate(ids, name === "rotate-back")`,
		`for (const id of r.placed) col(1).sel.add(id)`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("main.js lacks %s", want)
		}
	}
}

// 16 §2.5 (GitHub #71, maintainer review 2026-12-14): the copy switch is Enabled's. A click
// switches the list to that copy ("use", one undo step); Not enabled and the Mod library show
// a Mod's copies as before (no switch there). Enabled rows show no source icon on the left
// (the switch's segments are the copies' source icons); Staging keeps it. The switch sits
// right beside the marks, and the unsaved dot is the row's last part, out of the flow, so it
// takes no room and moves nothing.
func TestRule16CopySwitchWired(t *testing.T) {
	t.Parallel()
	read := func(name string) string {
		b, err := fs.ReadFile(assets, name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	for file, wants := range map[string][]string{
		"main.js":  {`return edited(() => api.RunOp("use", [id]), true, [id]);`},
		"lists.js": {`k === 1 && it.copyCount > 1 ? rowSwitch(it)`, "(k !== 2 ? \"\" : `<span class=\"k\">", `sw + marksSlot(it, st) + (it.unsaved ?`, `if (k === 1) {`, `wireSwitch(box,`},
	} {
		src := read("assets/js/" + file)
		for _, want := range wants {
			if !strings.Contains(src, want) {
				t.Errorf("%s lacks %s", file, want)
			}
		}
	}
	for _, file := range []string{"library.js", "disabledgroups.js", "listgeometry.js"} {
		if src := read("assets/js/" + file); strings.Contains(src, "copyswitch") {
			t.Errorf("%s: the copy switch is Enabled's only", file)
		}
	}
	css := read("assets/style.css")
	for _, want := range []string{".row .u { position: absolute;", ".copy-sw {display:inline-flex;flex:none;align-items:center;gap:2px;width:var(--copy-sw-w);"} {
		if !strings.Contains(css, want) {
			t.Errorf("style.css lacks %s", want)
		}
	}
}
