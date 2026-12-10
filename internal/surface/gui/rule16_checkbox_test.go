package gui

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// 16 §7.1 (maintainer, 2026-12-09): every check box and radio is RimArcho's own, drawn as the
// import pages' .xc-cb and .xc-rb are (16px, the small radius or a circle, a hairline outline,
// the accent with a tick or a dot when on), never the system's square. One base rule in
// style.css draws them; any other rule that names input[type=checkbox] or input[type=radio]
// may size and place one, but not redraw it (appearance, border, radius, background,
// accent-color), nor set its width to auto, which would leave a drawn box with no size.
func TestRule16CheckboxLook(t *testing.T) {
	t.Parallel()
	b, err := fs.ReadFile(assets, "assets/style.css")
	if err != nil {
		t.Fatal(err)
	}
	css := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(string(b), "")
	const base = "input[type=checkbox], input[type=radio] {"
	if !strings.Contains(css, base) || !regexp.MustCompile(`(?s)input\[type=checkbox\], input\[type=radio\] \{[^}]*appearance: none`).MatchString(css) {
		t.Fatal("style.css: the base rule that draws every check box and radio (appearance: none) is missing")
	}
	redraw := regexp.MustCompile(`(?:^|;)\s*(appearance|-webkit-appearance|border|border-radius|background|accent-color)\s*:|width\s*:\s*auto`)
	baseRules := 0
	for _, m := range regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`).FindAllStringSubmatch(css, -1) {
		sel, body := strings.TrimSpace(m[1]), m[2]
		if !strings.Contains(sel, "type=checkbox") && !strings.Contains(sel, "type=radio") {
			continue
		}
		// the base rules: the plain selectors and their states, with nothing before "input"
		plain := true
		for _, part := range strings.Split(sel, ",") {
			if !strings.HasPrefix(strings.TrimSpace(part), "input[type=") {
				plain = false
			}
		}
		if plain {
			baseRules++
			continue
		}
		if f := redraw.FindString(body); f != "" {
			t.Errorf("style.css: %q redraws a check box or radio (%s); the base rule draws them all (size and place it only)", sel, strings.Trim(f, "; :"))
		}
	}
	if baseRules < 4 {
		t.Errorf("style.css: %d base check box and radio rules; want the box, the radio, the on state and its mark", baseRules)
	}
}
