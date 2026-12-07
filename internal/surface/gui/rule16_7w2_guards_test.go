//go:build windows || cgo

package gui

import (
	"io/fs"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// 16 §7.1 "Motion tokens" and §7.3 rule 10: five motion tokens, --t-press 120 ms, --t-enter
// 200 ms, --t-exit 150 ms, --t-layout 250 ms (the base) and --t-flash 400 ms; --ease is an
// ease-out curve, and --ease-in is used only with --t-exit (exits).
func TestRule167W2MotionTokenValues(t *testing.T) {
	t.Parallel()
	css := rule167Style(t)
	rules := rule167Rules(css)
	for name, want := range map[string]string{"--t-press": "120ms", "--t-enter": "200ms", "--t-exit": "150ms", "--t-layout": "250ms", "--t-flash": "400ms"} {
		if got := rule167Var(rules, "", ":root", name); got != want {
			t.Errorf(":root %s = %q, want %q (16 §7.1)", name, got, want)
		}
	}
	// ease-out: the curve's first control point rises faster than it advances
	ease := regexp.MustCompile(`cubic-bezier\(\s*([\d.]+)\s*,\s*([\d.]+)`).FindStringSubmatch(rule167Var(rules, "", ":root", "--ease"))
	if ease == nil || !(rule167W2Float(ease[2]) > rule167W2Float(ease[1])) {
		t.Errorf(":root --ease is not an ease-out cubic-bezier (16 §7.3 rule 10)")
	}
	// every var(--ease-in) sits in a transition item, or a rule, that runs for --t-exit
	for _, r := range rules {
		if !strings.Contains(r.body, "var(--ease-in)") {
			continue
		}
		for _, item := range strings.Split(r.body, ",") {
			if strings.Contains(item, "var(--ease-in)") && !strings.Contains(item, "var(--t-exit)") && !strings.Contains(r.body, "transition-duration: var(--t-exit)") {
				t.Errorf("%s: --ease-in without --t-exit (%s); --ease-in is for exits only (16 §7.1)", r.sel, strings.TrimSpace(item))
			}
		}
	}
}

// 16 §7.1 "Press feedback": the pressed look is a darker tint plus a shade along the top
// edge (an inset shadow with a downward offset), and a key that runs a button echoes the
// pressed look for 120 ms.
func TestRule167W2PressShadeAndEcho(t *testing.T) {
	t.Parallel()
	css := cssComments.ReplaceAllString(rule167Style(t), "")
	m := pressRule.FindStringSubmatch(css)
	if m == nil || !strings.Contains(m[2], "var(--press-shade)") {
		t.Fatalf("the pressed rule must add var(--press-shade) (16 §7.1)")
	}
	shade := regexp.MustCompile(`--press-shade:\s*inset\s+0\s+([1-9]\d*)px`)
	if got := shade.FindAllStringSubmatch(css, -1); len(got) < 2 {
		t.Errorf("--press-shade must be an inset top shade in the light and dark scheme, found %d", len(got))
	}
	js, err := fs.ReadFile(assets, "assets/js/press.js")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`export const ECHO_MS = 120;`).Match(js) {
		t.Errorf("press.js: the key echo must last 120 ms (ECHO_MS, 16 §7.1)")
	}
}

// 16 §7.4: the accent offers 15 Radix 3.0.0 scales besides default, and accent.js carries the
// Radix MIT notice.
func TestRule167W2AccentFifteenScalesAndNotice(t *testing.T) {
	t.Parallel()
	b, err := fs.ReadFile(assets, "assets/js/accent.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	m := regexp.MustCompile(`(?s)export const scales = \{(.*?)\n\};`).FindStringSubmatch(src)
	if m == nil {
		t.Fatal("no scales table in accent.js")
	}
	if n := len(regexp.MustCompile(`(?m)^\s*"[a-z]+": \{`).FindAllString(m[1], -1)); n != 15 {
		t.Errorf("accent.js has %d scales, want 15 (16 §7.4)", n)
	}
	for _, s := range []string{"Radix Colors 3.0.0", "MIT License"} {
		if !strings.Contains(src, s) {
			t.Errorf("accent.js lacks %q (16 §7.4)", s)
		}
	}
}

// 16 §7.1 "Page entry": a page enters by fading in and rising 4px (@keyframes view-in).
func TestRule167W2PageEntryRises4px(t *testing.T) {
	t.Parallel()
	css := cssComments.ReplaceAllString(rule167Style(t), "")
	m := regexp.MustCompile(`@keyframes view-in \{\s*from \{([^}]*)\}\s*\}`).FindStringSubmatch(css)
	if m == nil {
		t.Fatal("style.css has no @keyframes view-in { from { … } }")
	}
	if !regexp.MustCompile(`opacity:\s*0;`).MatchString(m[1]) || !regexp.MustCompile(`transform:\s*translateY\(4px\)`).MatchString(m[1]) {
		t.Errorf("view-in must start at opacity 0, 4px lower: %s", m[1])
	}
}

func rule167W2Float(s string) float64 {
	f, _ := strconv.ParseFloat(s, 64)
	return f
}
