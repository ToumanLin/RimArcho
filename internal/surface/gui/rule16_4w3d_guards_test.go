//go:build windows || cgo

package gui

import (
	"strings"
	"testing"
)

// 16 §4.2: Enter opens the one shared full-details page: from the editor (its full verb, on
// the focused details or the selected row) and from Mod library › all mods (Enter on the
// cursor's copy).
func TestRule164W3DEnterOpensFullDetails(t *testing.T) {
	t.Parallel()
	rule167W3Need(t, "main.js", rule167W3Src(t, "js/main.js"), "16 §4.2 Enter in the editor",
		`case "full":\s*if \(S\.focus===3 && S\.detail\?\.id\) return fullPage\.full\("plan",S\.detail\.id\);\s*if \(sel\.length && sel\[0\]\.id\) \{ lastList = k; return scr\.full\(\); \}`)
	rule167W3Need(t, "library.js", rule167W3Src(t, "js/library.js"), "16 §4.2 Enter in the Mod library",
		`if \(k === "Enter"\) \{\s*done\(\);\s*if \(L\.full\) return setFull\(false\);\s*const i = cursorCopy\(\);\s*if \(i && \(i\.id \|\| i\.ref\)\) return full\("library", i\.id \|\| i\.ref\);`)
}

// 16 §4.2: on the full-details page the number keys focus its numbered cards: the page's
// keys go through the numbered-area keys (16 §3.5) before the page's own (fullKey).
func TestRule164W3DFullDetailsNumberKeys(t *testing.T) {
	t.Parallel()
	src := rule167W3Src(t, "js/main.js")
	area := strings.Index(src, `if (S.screen !== "home" && scr.areaKey(e)) return;`)
	full := strings.Index(src, `if (S.screen === "full") return scr.fullKey(e);`)
	if area < 0 || full < 0 || area > full {
		t.Errorf("main.js: the full page's number keys must reach scr.areaKey before scr.fullKey (area at %d, full at %d)", area, full)
	}
}
