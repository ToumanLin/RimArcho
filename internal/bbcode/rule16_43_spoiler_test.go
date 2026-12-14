package bbcode

import "testing"

// 16 §4.3 item 6 (#72): [spoiler] text is marked so the renderers cover it until the
// player reveals it. Spans of one spoiler share its number (from 1) even across lines and
// styles; a nested [spoiler] belongs to the outer one; text outside is 0 and never merges
// with spoiler text; [strike] inside a spoiler keeps its strike.
func TestRule16SpoilerSpans(t *testing.T) {
	t.Parallel()
	bs := Parse("open [spoiler]hid [b]den[/b] [strike]gone[/strike]\nnext line [spoiler]inner[/spoiler][/spoiler] after [spoiler]two[/spoiler]")
	got := map[string]Span{}
	for _, b := range bs {
		for _, s := range b.Spans {
			got[s.Text] = s
		}
	}
	want := map[string]int{"open ": 0, "hid ": 1, "den": 1, "gone": 1, "next line inner": 1, " after ": 0, "two": 2}
	for text, n := range want {
		s, ok := got[text]
		if !ok {
			t.Errorf("no span %q in %+v", text, bs)
			continue
		}
		if s.Spoiler != n {
			t.Errorf("span %q: Spoiler %d, want %d", text, s.Spoiler, n)
		}
	}
	if !got["den"].Bold || !got["gone"].Strike {
		t.Errorf("styles inside a spoiler: %+v %+v", got["den"], got["gone"])
	}
	if got := Plain(bs); got != "open hid den gone\nnext line inner after two\n" {
		t.Errorf("Plain keeps the text for the CLI and MCP: %q", got)
	}
}
