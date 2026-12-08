//go:build windows || cgo

package gui

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// rule167Rule is one style rule of style.css with the @media prelude it sits in ("" at top level).
type rule167Rule struct {
	media, sel, body string
}

// rule167Rules lists the rules of a stylesheet, one level of @media deep, comments removed.
func rule167Rules(src string) []rule167Rule {
	css := cssComments.ReplaceAllString(src, " ")
	var out []rule167Rule
	var walk func(s, media string)
	walk = func(s, media string) {
		for {
			open := strings.IndexByte(s, '{')
			if open < 0 {
				return
			}
			prelude := strings.Join(strings.Fields(s[:open]), " ")
			if strings.HasPrefix(prelude, "@") {
				depth, end := 0, -1
				for i := open; i < len(s); i++ {
					if s[i] == '{' {
						depth++
					} else if s[i] == '}' {
						depth--
						if depth == 0 {
							end = i
							break
						}
					}
				}
				if end < 0 {
					return
				}
				if strings.HasPrefix(prelude, "@media") {
					walk(s[open+1:end], prelude)
				}
				s = s[end+1:]
				continue
			}
			close := strings.IndexByte(s[open:], '}')
			if close < 0 {
				return
			}
			out = append(out, rule167Rule{media: media, sel: prelude, body: strings.Join(strings.Fields(s[open+1:open+close]), " ")})
			s = s[open+close+1:]
		}
	}
	walk(css, "")
	return out
}

func rule167Style(t *testing.T) string {
	t.Helper()
	b, err := fs.ReadFile(assets, "assets/style.css")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// rule167Var returns the value a top-level rule with selector sel gives the custom property name.
func rule167Var(rules []rule167Rule, media, sel, name string) string {
	re := regexp.MustCompile(`(?:^|;)\s*` + regexp.QuoteMeta(name) + `\s*:\s*([^;]+)`)
	val := ""
	for _, r := range rules {
		if r.media == media && r.sel == sel {
			if m := re.FindStringSubmatch(r.body); m != nil {
				val = strings.TrimSpace(m[1])
			}
		}
	}
	return val
}

const rule167Reduced = `:root[data-motion="reduced"]`

// 16 §7.1: settings › motion: reduced stills the window as the system's reduced motion does:
// every rule under @media (prefers-reduced-motion: reduce) has a twin for
// :root[data-motion="reduced"] with the same declarations.
func TestRule167ReducedMotionTwins(t *testing.T) {
	t.Parallel()
	rules := rule167Rules(rule167Style(t))
	twins := map[string]string{} // one twin selector -> its declarations
	for _, r := range rules {
		if r.media != "" || !strings.Contains(r.sel, rule167Reduced) {
			continue
		}
		for _, s := range splitStyleShadows(r.sel) {
			twins[strings.TrimSpace(s)] = r.body
		}
	}
	n := 0
	for _, r := range rules {
		if r.media != "@media (prefers-reduced-motion: reduce)" {
			continue
		}
		for _, s := range splitStyleShadows(r.sel) {
			s = strings.TrimSpace(s)
			n++
			want := rule167Reduced + " " + s
			if strings.HasPrefix(s, "::") {
				want = rule167Reduced + s
			}
			got, ok := twins[want]
			if !ok {
				t.Errorf("16 §7.1: %q under prefers-reduced-motion has no twin %q, so settings › motion: reduced leaves it moving", s, want)
			} else if got != r.body {
				t.Errorf("16 §7.1: %q does { %s } under prefers-reduced-motion but its twin does { %s }", s, r.body, got)
			}
		}
	}
	if n < 10 {
		t.Fatalf("found only %d reduced-motion selectors; the parser no longer reads style.css", n)
	}
}

// 16 §7.3 rule 3 and §7 "Card spacing": a hairline is 1px at 100 % and 150 % and 0.5px from
// 2 dppx; cards are 4px apart, a splitter's hit area reaches 3px into each card; rows are 28px.
func TestRule167HairlineGapsAndRows(t *testing.T) {
	t.Parallel()
	rules := rule167Rules(rule167Style(t))
	for _, c := range []struct{ media, name, want string }{
		{"", "--hairline", "1px"},
		{"@media (min-resolution: 2dppx)", "--hairline", "0.5px"},
		{"", "--card-gap", "4px"},
		{"", "--grab", "3px"},
		{"", "--row-h", "28px"},
	} {
		if got := rule167Var(rules, c.media, ":root", c.name); got != c.want {
			t.Errorf("16 §7: :root %s %s is %q, want %s", c.media, c.name, got, c.want)
		}
	}
}

// 16 §7 "Fonts": Segoe UI Variable Text, Segoe UI and Microsoft YaHei UI, Cascadia Mono for
// code; Japanese puts Yu Gothic UI and Meiryo UI in YaHei's place and Korean Malgun Gothic;
// Russian field names get a wider column and wrap; numbers are tabular (§7.3 rule 9).
func TestRule167FontsPerLanguage(t *testing.T) {
	t.Parallel()
	rules := rule167Rules(rule167Style(t))
	has := func(sel, name string, want ...string) {
		t.Helper()
		v := rule167Var(rules, "", sel, name)
		for _, w := range want {
			if !strings.Contains(v, w) {
				t.Errorf("16 §7 Fonts: %s %s = %q lacks %s", sel, name, v, w)
			}
		}
	}
	has(":root", "--font", `"Segoe UI Variable Text", "Segoe UI", "Microsoft YaHei UI"`)
	has(":root", "--code", `"Cascadia Mono"`)
	has(":root:lang(ja)", "--font", `"Yu Gothic UI", "Meiryo UI"`)
	has(":root:lang(ko)", "--font", `"Malgun Gothic"`)
	if v := rule167Var(rules, "", ":root:lang(ja)", "--font"); strings.Contains(v, "YaHei") {
		t.Errorf("16 §7 Fonts: Japanese --font still names YaHei, which draws Chinese kanji shapes: %s", v)
	}
	if v := rule167Var(rules, "", ":root:lang(ko)", "--font"); strings.Contains(v, "YaHei") {
		t.Errorf("16 §7 Fonts: Korean --font still names YaHei: %s", v)
	}
	if rule167Var(rules, "", ":root:lang(ru)", "--field-k") == "" {
		t.Error("16 §7 Fonts: Russian gives the details' field names no wider column (--field-k)")
	}
	if rule167Var(rules, "", ":root:lang(ru) .frow .k", "white-space") != "normal" {
		t.Error("16 §7 Fonts: Russian field names do not wrap between words")
	}
	if !strings.Contains(rule167Var(rules, "", ".frow .k", "width"), "var(--field-k") {
		t.Error("16 §7 Fonts: .frow .k does not take its width from --field-k")
	}
	if rule167Var(rules, "", "body", "font-variant-numeric") != "tabular-nums" {
		t.Error("16 §7.3 rule 9: body numbers are not tabular-nums")
	}
}

// 16 §4.1: the details' picture rule is img.thumb only, so it never catches the vote
// buttons' thumb class.
func TestRule164DetailPictureRuleIsImgOnly(t *testing.T) {
	t.Parallel()
	found := false
	for _, r := range rule167Rules(rule167Style(t)) {
		for _, s := range cssSelectors(r.sel) {
			if !strings.Contains(s, "#detail") && !strings.Contains(s, ".lib-desc") && !strings.Contains(s, ".mod-detail") {
				continue
			}
			for _, part := range strings.Fields(s) {
				if strings.HasPrefix(part, ".thumb") {
					t.Errorf("16 §4.1: %q styles every .thumb in the details, the vote's thumbs included; use img.thumb", s)
				}
				if strings.HasPrefix(part, "img.thumb") {
					found = true
				}
			}
		}
	}
	if !found {
		t.Error("16 §4.1: no img.thumb rule for the details' picture")
	}
}
