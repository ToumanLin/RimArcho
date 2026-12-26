package gui

import (
	"io/fs"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

type rgb [3]float64

func (c rgb) lum() float64 {
	f := func(v float64) float64 {
		if v /= 255; v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*f(c[0]) + 0.7152*f(c[1]) + 0.0722*f(c[2])
}

// over is c at share a over b (color-mix in srgb, and a translucent fill).
func (c rgb) over(b rgb, a float64) rgb {
	for i := range c {
		c[i] = c[i]*a + b[i]*(1-a)
	}
	return c
}

func contrast(a, b rgb) float64 {
	x, y := a.lum(), b.lum()
	return (math.Max(x, y) + 0.05) / (math.Min(x, y) + 0.05)
}

// TestRule16RowGlyphContrast: 16 §7 (GitHub #110): the glyphs of the editor's and the Mod
// library's rows (category, source mark, copy switch, Staging's source icon) read 3:1 or more
// against their row in both themes: on the card, under the pointer, in a selection, and with
// a tag colour as the row's background, for each of the eight tag colours. The lighter body of
// a two-tone glyph reads 2:1 on the card. A glyph is --glyph, the player's own category
// --glyph-set; both are a shade stronger on a tag's tint.
func TestRule16RowGlyphContrast(t *testing.T) {
	t.Parallel()
	b, err := fs.ReadFile(assets, "assets/style.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(b)
	block := func(from string) string {
		i := strings.Index(css, from)
		if i < 0 {
			t.Fatalf("style.css lacks %s", from)
		}
		s := css[i:]
		return s[:strings.Index(s, "\n}")]
	}
	token := regexp.MustCompile(`--([a-z0-9-]+):\s*#([0-9a-f]{6})\b`)
	read := func(css string, into map[string]rgb) map[string]rgb {
		for _, m := range token.FindAllStringSubmatch(css, -1) {
			n, _ := strconv.ParseUint(m[2], 16, 32)
			into[m[1]] = rgb{float64(n >> 16), float64(n >> 8 & 255), float64(n & 255)}
		}
		return into
	}
	light := read(block(":root {\n  --hairline"), map[string]rgb{})
	dark := read(block(`:root[data-scheme="dark"] {`), read(block(":root {\n  --hairline"), map[string]rgb{}))
	// what the rows' rules say: which token each is, the tints' and the body's shares
	find := func(re string) []string {
		m := regexp.MustCompile(re).FindStringSubmatch(css)
		if m == nil {
			t.Fatalf("style.css lacks %s", re)
		}
		return m[1:]
	}
	num := func(s string) float64 { n, _ := strconv.ParseFloat(s, 64); return n / 100 }
	plain := find(`(?m)^:is\(\.row, \.lib-row\), \.look-example \.tx \{ --glyph: var\(--([a-z0-9-]+)\); --glyph-set: var\(--([a-z0-9-]+)\); \}`)
	tinted := find(`:is\(\.row, \.lib-row\)\.marked, [^{]*\{ --glyph: var\(--([a-z0-9-]+)\); --glyph-set: var\(--([a-z0-9-]+)\); \}`)
	body := num(find(`:is\(\.k, \.cg, \.org, \.cs\) \{ --kd-b: color-mix\(in srgb, currentColor (\d+)%, var\(--card\)\); \}`)[0])
	tint := num(find(`\.tx\.marked \{ background: color-mix\(in srgb, var\(--mark-c\) (\d+)%, transparent\); \}`)[0])
	hover := num(find(`:where\(:hover\) \{ background: color-mix\(in srgb, var\(--mark-c\) (\d+)%, transparent\); \}`)[0])
	sel := num(find(`\.row\.sel \{ background: color-mix\(in srgb, var\(--sel\) (\d+)%, transparent\); \}`)[0])
	for _, use := range []string{
		`.row .k { color: var(--glyph);`, `:is(.row, .lib-row) .cg { display: flex; flex: none; width: 13px; color: var(--glyph); }`,
		`:is(.row, .lib-row) .cg.set { color: var(--glyph-set); }`, `.org { display: flex; flex: none; color: var(--glyph); }`,
		`.look-example .tx .cg { display: flex; flex: none; width: 13px; color: var(--glyph); }`, `line-height:1;color:var(--glyph);cursor:pointer`,
	} {
		if !strings.Contains(css, use) {
			t.Errorf("style.css lacks %s", use)
		}
	}
	check := func(what string, fg, bg rgb, want float64) {
		if r := contrast(fg, bg); r < want {
			t.Errorf("%s: %.2f:1, want %.1f:1", what, r, want)
		}
	}
	for theme, c := range map[string]map[string]rgb{"light": light, "dark": dark} {
		card := c["card"]
		check(theme+": a glyph's body", c[plain[0]].over(card, body), card, 2)
		for i, name := range []string{"glyph", "own category"} {
			fg := c[plain[i]]
			for on, bg := range map[string]rgb{"card": card, "hover": c["pill"], "cursor": c["accent-soft"], "selection": c["sel"].over(card, sel)} {
				check(theme+": "+name+" on the "+on, fg, bg, 3)
			}
			for tag, v := range c {
				if !strings.HasPrefix(tag, "tag-") {
					continue
				}
				check(theme+": "+name+" on "+tag, c[tinted[i]], v.over(card, tint), 3)
				check(theme+": "+name+" on "+tag+" under the pointer", c[tinted[i]], v.over(card, hover), 3)
			}
		}
	}
}
