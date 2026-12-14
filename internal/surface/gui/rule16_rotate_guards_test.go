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

// 16 §2.5, §2.9 (GitHub #71): the copy switch is wired where it shows. A click in Enabled
// switches the list to that copy ("use", one undo step); in Disabled it only picks the copy
// the row stands for, and [ ] there step that pick; Disabled is one row per Mod; the editor's
// rows (Disabled, Enabled; no source icon on the left) and the Mod library's Mod row (its
// source column) carry the same switch; a row with a switch keeps its marks' slot at full
// width, so the switches line up and a late mark moves nothing.
func TestRule16CopySwitchWired(t *testing.T) {
	t.Parallel()
	for file, wants := range map[string][]string{
		"main.js": {
			`return edited(() => api.RunOp("use", [id]), true, [id]);`,
			`if (k === 0) return stepPicks(sel, name === "rotate-back" ? -1 : 1);`,
			`G.pick.set(rowItem.lineage, id);`,
		},
		"disabledgroups.js": {`if (k === 0) c.view = oneRowPerMod(c);`},
		"lists.js":          {`k < 2 && it.copyCount > 1 ? rowSwitch(it)`, `(sw ? " has-sw" : "")`, `+ sw + marksSlot(it, st)`, `wireSwitch(box,`},
		"library.js":        {`wireSwitch(rows,`, `c.key === "source" && x.t === "lin" ? libSwitch(x.r)`},
	} {
		b, err := fs.ReadFile(assets, "assets/js/"+file)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range wants {
			if !strings.Contains(string(b), want) {
				t.Errorf("%s lacks %s", file, want)
			}
		}
	}
	b, _ := fs.ReadFile(assets, "assets/js/lists.js")
	if strings.Contains(string(b), "sourceIcon(") {
		t.Error("lists.js: an editor row shows no source icon (GitHub #71)")
	}
	css, _ := fs.ReadFile(assets, "assets/style.css")
	for _, want := range []string{".copy-sw {display:inline-flex;flex:none;align-items:center;gap:2px;width:var(--copy-sw-w);", ".row.has-sw .s {width:58px;min-width:58px;}"} {
		if !strings.Contains(string(css), want) {
			t.Errorf("style.css lacks %s", want)
		}
	}
}
