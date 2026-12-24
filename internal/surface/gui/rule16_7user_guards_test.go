//go:build windows || cgo

package gui

import (
	"io/fs"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// endlessLayoutExceptions: endless keyframes allowed to change a property other than
// opacity and transform. The home page's working bar slides by `left` (decided 2026-12-07:
// the current implementation is correct).
var endlessLayoutExceptions = map[string]map[string]bool{
	"hm-bar": {"left": true},
}

// 16 §7.1: continuous (endless) animations change only opacity and transform; shimmer and
// progress move their layers by transform. The one exception is the home page's hm-bar,
// which animates `left`.
func TestRule167EndlessAnimationsOnlyOpacityAndTransform(t *testing.T) {
	t.Parallel()
	b, err := fs.ReadFile(assets, "assets/style.css")
	if err != nil {
		t.Fatal(err)
	}
	src := cssComments.ReplaceAllString(string(b), "")
	frames := map[string][]string{}
	for _, m := range regexp.MustCompile(`@keyframes\s+([\w-]+)\s*\{((?:[^{}]*\{[^{}]*\})*)\s*\}`).FindAllStringSubmatch(src, -1) {
		for _, step := range regexp.MustCompile(`\{([^{}]*)\}`).FindAllStringSubmatch(m[2], -1) {
			for _, d := range cssDeclarations.FindAllStringSubmatch(step[1], -1) {
				frames[m[1]] = append(frames[m[1]], d[1])
			}
		}
	}
	endless := map[string]bool{}
	for _, m := range cssRule.FindAllStringSubmatch(src, -1) {
		if !regexp.MustCompile(`\binfinite\b`).MatchString(m[2]) {
			continue
		}
		for _, d := range cssDeclarations.FindAllStringSubmatch(m[2], -1) {
			if d[1] != "animation" && d[1] != "animation-name" {
				continue
			}
			for _, w := range strings.FieldsFunc(d[2], func(r rune) bool { return r == ',' || r == ' ' }) {
				if _, ok := frames[w]; ok {
					endless[w] = true
				}
			}
		}
	}
	if len(endless) < 3 {
		t.Fatalf("found only %d endless keyframes; the parser broke", len(endless))
	}
	var names []string
	for n := range endless {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		for _, p := range frames[n] {
			if p != "opacity" && p != "transform" && !endlessLayoutExceptions[n][p] {
				t.Errorf("endless @keyframes %s changes %s; continuous animations change only opacity and transform", n, p)
			}
		}
	}
	for n, props := range endlessLayoutExceptions {
		for p := range props {
			found := false
			for _, q := range frames[n] {
				found = found || q == p
			}
			if !endless[n] || !found {
				t.Errorf("exception %s/%s is stale: no endless @keyframes %s changes %s", n, p, n, p)
			}
		}
	}
}

// The start page's headline row is never lower than the headline (16 §2.3): with a minimum of
// 0 a short window (125 %, 150 %) pushed the list's name out of the page's top, where no
// scrolling reaches it (VM round 13, finding 17).
func TestRule162HomeHeadlineRowHoldsTheHeadline(t *testing.T) {
	t.Parallel()
	b, err := fs.ReadFile(assets, "assets/style.css")
	if err != nil {
		t.Fatal(err)
	}
	src := cssComments.ReplaceAllString(string(b), "")
	n := 0
	for _, m := range regexp.MustCompile(`(?m)^\s*\.page\.home \{[^}]*grid-template-rows:([^;}]*)`).FindAllStringSubmatch(src, -1) {
		n++
		if strings.Contains(m[1], "minmax(0") {
			t.Errorf("the start page's rows are%s: a short window cuts the headline off", m[1])
		}
	}
	if n == 0 {
		t.Fatal("no rows found for the start page")
	}
	// beside the activity lines, so that a window it fits in does not scroll
	if !strings.Contains(src, ".hm-hero { grid-column: 1 / 13; grid-row: 1 / 3;") {
		t.Error("the headline is not in the rows of the activity lines")
	}
}

// A column of the start page that has nothing to scroll leaves the wheel to the page (16 §2.3):
// WebKitGTK stops the wheel at "overscroll-behavior: contain" even where nothing scrolls, so a
// short window's page did not scroll back up under a pointer resting on the lists.
func TestRule162HomeShortColumnLeavesTheWheel(t *testing.T) {
	t.Parallel()
	b, err := fs.ReadFile(assets, "assets/style.css")
	if err != nil {
		t.Fatal(err)
	}
	src := cssComments.ReplaceAllString(string(b), "")
	m := regexp.MustCompile(`(?m)^\.hm-picks:not\(\.scrolls\) \{([^}]*)\}`).FindStringSubmatch(src)
	if m == nil {
		t.Fatal("no rule for a start page column that does not scroll")
	}
	if !strings.Contains(m[1], "overscroll-behavior: auto") {
		t.Errorf("a column that does not scroll keeps the wheel from the page: {%s}", m[1])
	}
}
