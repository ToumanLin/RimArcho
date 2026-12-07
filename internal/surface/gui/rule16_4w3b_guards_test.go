//go:build windows || cgo

package gui

import (
	"strings"
	"testing"
)

// 16 §4.2 (the full details page: its head's page buttons and vote, Used in, keys, previous
// and next Mod, breadcrumbs) and 16 §4.4 (description images: lazy <img> through /img, a
// placeholder when one fails): testdata/rule16_4w3b.mjs, run on its own so it needs no entry
// in frontendNodeSuites.
func TestRule164W3BFrontendGuards(t *testing.T) {
	t.Parallel()
	rule164W2Node(t, "testdata/rule16_4w3b.mjs")
}

// 16 §4.4: description images scale proportionally: their rules limit the width only and
// never set a height.
func TestRule164W3BDescriptionImagesScaleProportionally(t *testing.T) {
	t.Parallel()
	found := 0
	for _, r := range rule167Rules(rule167Style(t)) {
		if !strings.Contains(r.sel, ".desc img") {
			continue
		}
		found++
		if !strings.Contains(r.body, "max-width") {
			t.Errorf("%s: a description image must be limited by its width: %s", r.sel, r.body)
		}
		for _, d := range strings.Split(r.body, ";") {
			if p, _, _ := strings.Cut(strings.TrimSpace(d), ":"); p == "height" || p == "aspect-ratio" || p == "object-fit" {
				t.Errorf("%s: %s distorts or crops a description image", r.sel, strings.TrimSpace(d))
			}
		}
	}
	if found == 0 {
		t.Fatal("style.css has no .desc img rule")
	}
}
