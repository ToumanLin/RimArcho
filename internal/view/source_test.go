package view

import (
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// 16 §2.16, 18 §2: a kept text finds the interface string whose expression matches first,
// and only the expressions of strings that share its fixed words are compiled.
func TestRule16SourceCompilesOnlyLikelyFormats(t *testing.T) {
	defer SetLang(Lang())
	for _, lang := range []string{"en", "zh", "ko"} {
		SetLang(lang)
		sourceMu.Lock()
		delete(sourceTables, lang)
		sourceMu.Unlock()
		tab := sourceFor()
		if len(tab.formats) < 500 {
			t.Fatalf("%s: only %d formats", lang, len(tab.formats))
		}
		Source("Project X: C:\\Games\\RimWorld (1.6)")
		compiled := 0
		for _, f := range tab.formats {
			if f.re != nil {
				compiled++
			}
		}
		t.Logf("%s: %d of %d formats compiled for one text", lang, compiled, len(tab.formats))
		if compiled > len(tab.formats)/20 {
			t.Errorf("%s: %d of %d formats compiled for one text", lang, compiled, len(tab.formats))
		}
		all := make([]*regexp.Regexp, len(tab.formats)) // every expression, as if compiled ahead
		for i, f := range tab.formats {
			p := "^" + regexp.QuoteMeta(f.lits[0])
			for j, l := range f.lits[1:] {
				p += map[bool]string{true: `(\d[\d,]*)`, false: `(.+?)`}[f.count[j]] + regexp.QuoteMeta(l)
			}
			all[i] = regexp.MustCompile(p + "$")
		}
		for i := 0; i < len(tab.formats); i += 9 {
			for _, arg := range []string{"12", "a b", "x\ny"} {
				s := strings.Join(tab.formats[i].lits, arg)
				var wantKey string
				var want []string
				for j, re := range all {
					if m := re.FindStringSubmatch(s); m != nil {
						wantKey, want = fmt.Sprint(j), m[1:]
						break
					}
				}
				f, got := tab.match(s)
				gotKey := ""
				for j := range tab.formats {
					if f == &tab.formats[j] {
						gotKey = fmt.Sprint(j)
					}
				}
				if gotKey != wantKey || !reflect.DeepEqual(got, want) {
					t.Errorf("%s %q: format %s %q, want %s %q", lang, s, gotKey, got, wantKey, want)
				}
			}
		}
	}
}
