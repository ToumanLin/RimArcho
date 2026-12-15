//go:build windows || cgo

package gui

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// 16 §7 and §7.1: the two-tone icons (kubai-icons, js/icons.js) move only where the motion
// means something: once, held while the pointer stays, when a button, link, tab or menu item
// around them is hovered; never in a loop and not at all under the system's reduced motion
// or settings › motion: reduced. A state glyph (a row's source, problem marks, categories)
// never moves, nor a row mark that borrows an action's icon (js/rowmarks.js).
func TestRule167IconMotion(t *testing.T) {
	t.Parallel()
	rules := rule167Rules(rule167Style(t))
	n := 0
	for _, r := range rules {
		if !strings.Contains(r.sel, "svg.kd") || !strings.Contains(r.body, "animation") {
			continue
		}
		n++
		if r.media != "@media (prefers-reduced-motion: no-preference)" {
			t.Errorf("%s: an icon's motion sits outside @media (prefers-reduced-motion: no-preference) (in %q)", r.sel, r.media)
		}
		for _, s := range splitStyleShadows(r.sel) {
			s = strings.TrimSpace(s)
			if !strings.HasPrefix(s, `:root:not([data-motion="reduced"]) `) {
				t.Errorf("%s: an icon's motion must start with :root:not([data-motion=\"reduced\"]) so settings › motion: reduced stills it", s)
			}
			if !strings.Contains(s, ":hover") {
				t.Errorf("%s: an icon moves only on hover", s)
			}
			if !strings.Contains(s, "svg.kd:not(:is(.mk, .lib-mk) > svg)") {
				t.Errorf("%s: a row mark (.mk, .lib-mk) borrows action icons and must keep still", s)
			}
		}
		if strings.Contains(r.body, "infinite") {
			t.Errorf("%s: an icon's motion plays once, never in a loop", r.sel)
		}
	}
	if n == 0 {
		t.Fatal("style.css has no svg.kd motion rule; the parser no longer reads it")
	}

	b, err := fs.ReadFile(assets, "assets/js/icons.js")
	if err != nil {
		t.Fatal(err)
	}
	entry := regexp.MustCompile(`(?m)^  '?([\w-]+)'?: '(.*)',\r?$`)
	still := map[string]bool{"textures": true, "official": true, "workshop": true, "local": true, "git": true,
		"err": true, "warn": true, "warnFill": true, "hint": true, "vers": true, "refused": true, "needs": true}
	moving, seen := 0, 0
	for _, m := range entry.FindAllStringSubmatch(string(b), -1) {
		name, body := m[1], m[2]
		seen++
		if still[name] || strings.HasPrefix(name, "cat-") {
			if strings.Contains(body, `class="m"`) {
				t.Errorf("icon %s is a state glyph but has moving layers", name)
			}
		} else if strings.Contains(body, `class="m"`) {
			moving++
		}
	}
	if seen < 40 || moving == 0 {
		t.Fatalf("read %d two-tone icons, %d moving: the KD block of js/icons.js is no longer read", seen, moving)
	}
}
