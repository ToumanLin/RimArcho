package bbcode

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func TestTableImageLabel(t *testing.T) {
	const src = "[table][tr][td]A [img]https://example.invalid/p.png[/img] B[/td][/tr][/table]"
	if got := ParseWithCellImage(src, "[picture]")[0].Rows[0][0]; got != "A [picture] B" {
		t.Fatal(got)
	}
	if got := Parse(src)[0].Rows[0][0]; got != "A [image] B" {
		t.Fatal(got)
	}
}

func TestParse(t *testing.T) {
	src := "[h1]Vehicle Framework[/h1]\r\n[img]https://i.imgur.com/a.png[/img]\r\n" +
		"Adds [b]vehicles[/b] to the game.\nSecond line, [url=https://x.org/wiki]the wiki[/url].\n\n\n" +
		"[h2]Features[/h2]\n[list]\n[*] Cars\n[*] Boats [strike]planes[/strike]\n[list][*]nested[/list]\n[/list]\n" +
		"[olist][*]one[*]two[/olist]\n" +
		"[table][tr][th]Mod[/th][th]Status[/th][/tr][tr][td]CE[/td][td][b]ok[/b][/td][/tr][/table]\n" +
		"[hr][/hr][quote=someone]said this[/quote][code]x := 1\n  y[/code][noparse][b]raw[/b][/noparse][unknown]kept[/unknown]"
	got := Plain(Parse(src))
	want := `Vehicle Framework
[image: https://i.imgur.com/a.png]
Adds vehicles to the game.
Second line, the wiki.

Features
• Cars
• Boats planes
  • nested

1. one
2. two

Mod | Status
CE | ok

  said this
  x := 1
    y
[b]raw[/b]kept
`
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	bs := Parse(src)
	var bold, strike, link bool
	for _, b := range bs {
		for _, s := range b.Spans {
			bold = bold || (s.Bold && s.Text == "vehicles")
			strike = strike || (s.Strike && s.Text == "planes")
			link = link || (s.Link == "https://x.org/wiki" && s.Text == "the wiki")
		}
	}
	if !bold || !strike || !link {
		t.Fatalf("styles: bold %v strike %v link %v", bold, strike, link)
	}
	if bs[0].Kind != Heading || bs[0].Level != 1 {
		t.Fatalf("first block %+v", bs[0])
	}
}

func TestTolerant(t *testing.T) {
	for _, src := range []string{"[b]unclosed", "[/list]stray[/b]", "[img]https://a/b.png", "[table][td]x", "[url]https://bare.link[/url]", ""} {
		_ = Plain(Parse(src)) // must not panic
	}
	if got := Plain(Parse("[url]https://bare.link[/url]")); !strings.Contains(got, "https://bare.link") {
		t.Fatalf("bare url: %q", got)
	}
	if n := TextLen(Parse("[h1]Title[/h1][img]x[/img] body text")); n != len("Title")+len("body text") {
		t.Fatalf("TextLen %d", n)
	}
}

// [img=url] is a whole image (Steam's newer form): the text after it is still parsed,
// and an [img] with no [/img] takes only the rest of its line.
func TestImageArgForm(t *testing.T) {
	src := "[h1]Recommended[/h1]\nFits [url=https://a/w]Walls[/url].\n[img=https://i/1.jpeg]\n[img=https://i/2.jpeg][/img]\n" +
		"And [url=https://a/g]Graphics[/url] helps.\n[h1]Bugs[/h1]\n[img]https://i/3.png\n[b]Always[/b] attach the log."
	want := `Recommended
Fits Walls.
[image: https://i/1.jpeg]
[image: https://i/2.jpeg]
And Graphics helps.

Bugs
[image: https://i/3.png]
Always attach the log.
`
	if got := Plain(Parse(src)); got != want {
		t.Fatalf("got:\n%q\nwant:\n%q", got, want)
	}
}

// Every real description parses (RIMARCHO_WORKSHOP_CACHE: the JSON written by
// spikes/infodesc).
func TestRealDescriptions(t *testing.T) {
	path := os.Getenv("RIMARCHO_WORKSHOP_CACHE")
	if path == "" {
		t.Skip("set RIMARCHO_WORKSHOP_CACHE")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var ds []struct{ Description string }
	json.Unmarshal(b, &ds)
	t0 := time.Now()
	blocks, imgs := 0, 0
	for _, d := range ds {
		bs := Parse(d.Description)
		blocks += len(bs)
		for _, x := range bs {
			if x.Kind == Image {
				imgs++
			}
		}
		_ = Plain(bs)
	}
	t.Logf("%d descriptions, %d blocks, %d images, %v", len(ds), blocks, imgs, time.Since(t0))
}

// 16 §4.3: the game's rich text in About.xml is no text to read: colours and sizes go, bold
// stays; what only looks like a tag stays.
func TestFromRich(t *testing.T) {
	for in, want := range map[string]string{
		"<color=#ff8800>Hot</color> <size=20>big</size> <i>x</i>": "Hot big x",
		"<b>Note</b>: a < b and b > c, <Def>":                     "[b]Note[/b]: a < b and b > c, <Def>",
		"<COLOR=\"red\">r</COLOR>":                                "r",
	} {
		if got := FromRich(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
