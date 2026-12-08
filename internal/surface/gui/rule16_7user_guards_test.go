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
