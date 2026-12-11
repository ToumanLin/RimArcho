package modsec

import (
	"math/rand"
	"reflect"
	"testing"
)

// textPrefilter finds what reTextPrefilter finds (05 §5.7 links in XML texts): the same
// matches at the same places, case folded alike, on random text made of the pieces of its
// words, other letters and multi-byte UTF-8 (valid and broken).
func TestTextPrefilterIsTheRegexp(t *testing.T) {
	pieces := []string{":", "/", "//", "d", "D", "i", "I", "s", "S", "\u017f", "c", "o", "O", "r", "g", "G", ".", "q", "Q",
		"t", "T", "m", "M", "e", "E", "x", "<", ">", "é", "\xc5", "\xbf", "\xe2\x84\xaa", " ", "discord", "DISCORD", "t.me", "://"}
	r := rand.New(rand.NewSource(1))
	for n := 0; n < 200000; n++ {
		var b []byte
		for k := r.Intn(24); k >= 0; k-- {
			b = append(b, pieces[r.Intn(len(pieces))]...)
		}
		lim := 1 + r.Intn(4)
		want, got := reTextPrefilter.FindAllIndex(b, lim), textPrefilter(b, lim)
		if len(want) == 0 && len(got) == 0 {
			continue
		}
		if !reflect.DeepEqual(want, got) {
			t.Fatalf("%q (n %d): regexp %v, textPrefilter %v", b, lim, want, got)
		}
	}
}
