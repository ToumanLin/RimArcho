package gui

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// 16 §2.9 (GitHub #80): a library row behind the Workshop tints its Update date cell and
// says the count on hover; the cell keeps its text and box (no width, padding, margin,
// border or font change), so a count that arrives late, after a details read, moves no
// column and no row. The count is read by detail.js for both the editor and the
// Mod library (behindFor), and Sync is a call the environment guard covers.
func TestRule16BehindTintKeepsLayout(t *testing.T) {
	t.Parallel()
	read := func(name string) string {
		b, err := fs.ReadFile(assets, name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	css := read("assets/style.css")
	m := regexp.MustCompile(`\.lib-row[^{},]*(?:, \.row-wide\))? \.c\.updated\.behind[^{]*\{([^}]*)\}`).FindStringSubmatch(css)
	if m == nil {
		t.Fatal("style.css has no rule for a behind row's Update date")
	}
	for _, p := range strings.Split(m[1], ";") {
		name := strings.TrimSpace(strings.SplitN(p, ":", 2)[0])
		for _, bad := range []string{"width", "padding", "margin", "font", "border-width", "border:", "height", "line-height", "letter-spacing", "display"} {
			if name == strings.TrimSuffix(bad, ":") || strings.HasPrefix(name, bad) && !strings.HasPrefix(name, "border-radius") {
				t.Errorf("the behind tint sets %s, which can move the row", name)
			}
		}
	}
	lib := read("assets/js/library.js") + read("assets/js/libcells.js")
	for _, want := range []string{
		`if (key === "updated" && cells.behind) { cell.classList.add("behind");`,
		`document.addEventListener("copy-behind"`,
		`behindFor(f, i.id, current)`,
	} {
		if !strings.Contains(lib, want) {
			t.Errorf("library.js lacks %s", want)
		}
	}
	if !strings.Contains(read("assets/js/detail.js"), `behindFor(f, it.id, current)`) {
		t.Error("the editor's details do not read the count")
	}
	if strings.Contains(read("assets/js/detail.js"), `api.IgnoreBehind(id, false)`) {
		t.Error("compact history should offer Sync alone, not Ignore")
	}
	if !strings.Contains(read("assets/js/api.js"), `"SyncUpdate"`) {
		t.Error("SyncUpdate is not among the calls the environment guard covers")
	}
}
