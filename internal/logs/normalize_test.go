package logs

import "testing"

// Normalize runs each expression only when the message could match it; the keys stay the
// ones the expressions alone give.
func TestNormalizeSkipsOnlyWhatCannotMatch(t *testing.T) {
	plain := func(m string) string {
		if len(m) > 300 {
			m = m[:300]
		}
		m = normPath.ReplaceAllString(m, "<path>")
		m = normLordPawn.ReplaceAllString(m, "${1}<pawn>${2}")
		if len(m) > 18 && m[:18] == "Exception ticking " {
			m = normTickName(m)
		}
		m = normHex.ReplaceAllString(m, "<hex>")
		return normNum.ReplaceAllString(m, "#")
	}
	for _, m := range []string{
		"Could not resolve cross-reference: No Verse.ThingDef named KaexMissing found",
		"[Mod] InvalidOperationException: failed while ticking",
		"Texture at 'Things/A_south' failed 12 times",
		`Failed to load D:\Games\RimWorld\Mods\a.xml: oops`,
		"file C:/Users/p/Mods/b.xml line 4",
		"Tried to add pawn Jane 'Doe' to lord with lord job Foo",
		"Exception ticking Bob 'Smith': NullReferenceException",
		"address 0x7ffde1234abc in deadbeefdeadbeef00 and cafebabecafebabe",
		"hash deadbeefdeadbeefdeadbeef here",
		"nothing to replace at all",
		"",
	} {
		if got, want := Normalize(m), plain(m); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", m, got, want)
		}
	}
}
