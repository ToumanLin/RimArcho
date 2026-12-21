//go:build windows || cgo

package gui

import (
	"regexp"
	"strings"
	"testing"
)

// 16 §7.3 "Disabled buttons": a button that cannot run looks it, whatever its kind and
// wherever it sits: every .btn and dialog button (.pop .btns button), disabled or
// aria-disabled, has grey text, no accent, no shadow and no brightness filter, and hover
// changes none of it (the declarations are !important, so they hold over every hover rule);
// a primary (.btn.primary, .pop .btns button.go)
// keeps its filled shape in --pill with --muted text. The cursor is not-allowed, and the
// pointer still reaches the button (no pointer-events: none, no extra opacity), so its title
// can say why. GitHub #94's Compare order "Use this order" looked enabled while disabled.
func TestRule167DisabledButtonsLookDisabled(t *testing.T) {
	t.Parallel()
	rules := rule167Rules(rule167Style(t))
	const off = `:is(:disabled, [aria-disabled="true"])`
	want := []struct {
		sels  []string
		decls map[string]string
	}{
		{[]string{`:is(.btn, .pop .btns button)` + off},
			map[string]string{"color": "var(--faint) !important", "background": "transparent !important", "box-shadow": "none !important", "filter": "none !important", "cursor": "not-allowed", "opacity": "1"}},
		{[]string{`:is(.btn.primary, .pop .btns button.go)` + off},
			map[string]string{"color": "var(--muted) !important", "background": "var(--pill) !important", "border-color": "transparent !important"}},
	}
	decl := regexp.MustCompile(`([\w-]+)\s*:\s*([^;]+)`)
	for _, w := range want {
		found := false
		for _, r := range rules {
			if r.media != "" || strings.Join(strings.Fields(r.sel), " ") != strings.Join(w.sels, ", ") {
				continue
			}
			found = true
			got := map[string]string{}
			for _, d := range decl.FindAllStringSubmatch(r.body, -1) {
				got[d[1]] = strings.TrimSpace(d[2])
			}
			for k, v := range w.decls {
				if got[k] != v {
					t.Errorf("%s { %s: %q }, want %q (16 §7.3 disabled buttons)", r.sel, k, got[k], v)
				}
			}
		}
		if !found {
			t.Errorf("no rule %s: disabled buttons must have one look (16 §7.3)", strings.Join(w.sels, ", "))
		}
	}
	// no other rule takes the pointer away from a disabled button or fades it further
	disabledBtn := regexp.MustCompile(`(\.btn|\.btns button)[^ ,>+~]*(:disabled|\[aria-disabled="true"\])`)
	for _, r := range rules {
		if !disabledBtn.MatchString(r.sel) {
			continue
		}
		for _, d := range decl.FindAllStringSubmatch(r.body, -1) {
			v := strings.TrimSpace(d[2])
			if (d[1] == "pointer-events" && v == "none") || (d[1] == "opacity" && v != "1") {
				t.Errorf("%s { %s: %s }: a disabled button keeps its pointer (for its title) and the one disabled look (16 §7.3)", r.sel, d[1], v)
			}
		}
	}
}
