//go:build windows || cgo

package gui

import (
	"regexp"
	"strings"
	"testing"
)

// 16 §7.3: Launch is exempt from the general size rules but keeps its own few font sizes:
// 12px, 17px, 26px and 40px, and responsive clamp() headlines; no other fixed size appears
// between the home markers of style.css.
func TestRule167W3FLaunchKeepsItsFontSizes(t *testing.T) {
	t.Parallel()
	css := rule167Style(t)
	i := strings.Index(css, "/* home: special case, 16 §7.3 */")
	j := strings.Index(css, "/* end home */")
	if i < 0 || j < i {
		t.Fatal("style.css has no home section")
	}
	home := css[i:j]
	allowed := map[string]bool{"12px": true, "17px": true, "26px": true, "40px": true}
	sizeRe := regexp.MustCompile(`font-size:\s*([^;}]+)`)
	fontRe := regexp.MustCompile(`font:\s*[0-9]*\s*([0-9.]+px)\b`)
	for _, m := range sizeRe.FindAllStringSubmatch(home, -1) {
		if v := strings.TrimSpace(m[1]); !allowed[v] && !strings.HasPrefix(v, "clamp(") && !strings.HasPrefix(v, "var(") {
			t.Errorf("Launch uses another font size: %s", m[0])
		}
	}
	for _, m := range fontRe.FindAllStringSubmatch(home, -1) {
		if !allowed[m[1]] {
			t.Errorf("Launch uses another font size: %s", m[0])
		}
	}
}
