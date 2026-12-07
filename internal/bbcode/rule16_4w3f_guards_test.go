package bbcode

import "testing"

// 16 §4.3: BBCode headings h1–h3 and [b] are bold, [i] and [u] are normal text, [strike] is
// marked for the muted look, and an unknown tag is stripped (its text kept).
func TestRule164W3FSpanStyles(t *testing.T) {
	t.Parallel()
	bs := Parse("[h2]Title[/h2]\n[b]bold[/b] [i]it[/i] [u]under[/u] [strike]gone[/strike] [blink]kept[/blink]")
	if len(bs) < 2 || bs[0].Kind != Heading {
		t.Fatalf("blocks %+v", bs)
	}
	for _, s := range bs[0].Spans {
		if !s.Bold {
			t.Errorf("heading span %q is not bold", s.Text)
		}
	}
	style := map[string]Span{}
	text := ""
	for _, b := range bs[1:] {
		for _, s := range b.Spans {
			style[s.Text] = s
			text += s.Text
		}
	}
	if s, ok := style["bold"]; !ok || !s.Bold || s.Strike {
		t.Errorf("[b]: %+v", s)
	}
	if s, ok := style["gone"]; !ok || !s.Strike || s.Bold {
		t.Errorf("[strike]: %+v", s)
	}
	for _, s := range style {
		if s.Bold && s.Text != "bold" {
			t.Errorf("only [b] is bold here: %+v", s)
		}
	}
	if text != "bold it under gone kept" {
		t.Errorf("text %q: [i], [u] and unknown tags keep their text as plain", text)
	}
}
