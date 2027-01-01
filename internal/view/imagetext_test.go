package view

import (
	"net/url"
	"strings"
	"testing"
	"unicode/utf16"
)

// 16 §4.3: a text longer than Bing Translator handles in one page goes in parts that each
// fit, cut between paragraphs, sentences or words; nothing is left out.
func TestRule164TranslateParts(t *testing.T) {
	han := string([]rune{0x6a21, 0x7ec4, 0x3002}) // ends in a full-width full stop
	squash := func(s string) string { return strings.Join(strings.Fields(s), "") }
	for name, text := range map[string]string{
		"short":      "Tomb maker\nNeeds 120 stone blocks.",
		"paragraphs": strings.Repeat(strings.Repeat("word ", 60)+"\n", 9),
		"sentences":  strings.Repeat("The keepers wake at dawn and carry stone. ", 80),
		"words":      strings.Repeat("stone ", 700),
		"no break":   strings.Repeat("x", 2500),
		"Chinese":    strings.Repeat(han, 700),
		"emoji":      strings.Repeat(string(rune(0x1f600)), 900),
		"percent":    strings.Repeat("100% & more? #1+2 ", 150),
	} {
		parts := TranslateParts(text)
		if squash(strings.Join(parts, "")) != squash(text) {
			t.Errorf("%s: text lost in %d parts", name, len(parts))
		}
		for i, p := range parts {
			n := len(utf16.Encode([]rune(p)))
			u := TranslateURL(p, "zh")
			if n > 1000 || len(u) > 4000 || p != strings.TrimSpace(p) {
				t.Errorf("%s part %d: %d characters, address of %d", name, i, n, len(u))
			}
			if back, err := url.Parse(u); err != nil || back.Query().Get("text") != p || back.Host != "www.bing.com" {
				t.Errorf("%s part %d does not come back from its address: %v", name, i, err)
			}
			if i+1 < len(parts) && (name == "sentences" && !strings.HasSuffix(p, ".") || name == "Chinese" && !strings.HasSuffix(p, string(rune(0x3002)))) {
				t.Errorf("%s part %d ends inside a sentence: …%q", name, i, p[len(p)-12:])
			}
		}
	}
	if n := len(TranslateParts("one\ntwo")); n != 1 {
		t.Errorf("a short text in %d parts", n)
	}
	if n := len(TranslateParts(" \n ")); n != 0 {
		t.Errorf("no text in %d parts", n)
	}
}

// 16 §4.3: the web translation goes to the interface's language; an English interface names
// English only for a text in another script. Paragraphs and spaces survive the address.
func TestRule164TranslateURL(t *testing.T) {
	for lang, to := range map[string]string{"zh": "zh-Hans", "zh-TW": "zh-Hant", "ja": "ja", "ko": "ko", "ru": "ru", "en": ""} {
		u, _ := url.Parse(TranslateURL("Tomb maker", lang))
		if got := u.Query().Get("to"); got != to {
			t.Errorf("%s: to=%q, want %q", lang, got, to)
		}
	}
	u := TranslateURL(string([]rune{0x77f3, 0x5de5})+" Mod", "en")
	if !strings.Contains(u, "to=en&") && !strings.Contains(TranslateURL(string([]rune{0x77f3, 0x5de5, 0x574a, 0x7684}), "en"), "to=en&") {
		t.Errorf("a Chinese text in the English interface: %s", u)
	}
	if got := TranslateURL("a b\nc", "ja"); !strings.HasSuffix(got, "text=a%20b%0Ac") {
		t.Error(got)
	}
}
