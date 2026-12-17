package subscribe

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/bbcode"
)

// invisionPage is a synthetic LoversLab (Invision Community) file page: a header with menus,
// the About This File heading and its rich text, comments after it.
const invisionPage = `<html><head><meta property="og:title" content="Example Hotel">
<meta property="og:image" content="/uploads/monthly_2026_12/cover.png">
<meta property="og:description" content="Short summary">
<script type="application/ld+json">{"@type":"SoftwareApplication","name":"Example Hotel","softwareVersion":"5.1.1","dateModified":"2026-12-14T09:45:00+0000"}</script></head>
<body><nav><a href="/">Home</a></nav>
<section class="ipsBox"><h2 class="ipsType_sectionHead">About This File</h2>
<div class="ipsType_richText ipsContained" data-controller="core.front.core.lightboxedImages">
<h2>Example Hotel</h2><p>Turn your colony into a hotel. <strong>Bill</strong> guests [automatically].</p>
<p><img src="//www.loverslab.com/applications/core/interface/js/spacer.png" data-src="https://www.loverslab.com/uploads/guide.png" alt=""></p>
<ul><li>Rooms</li><li>Food</li></ul><p><a href="https://www.loverslab.com/files/file/1-dep/">Needs this</a></p>
<script>alert(1)</script><div class="ipsSpoiler"><div class="ipsSpoiler_header"><span>Spoiler</span></div><div class="ipsSpoiler_contents"><p>Secret</p></div></div>
<img src="https://www.loverslab.com/uploads/emoticons/smile.png"></div></section>
<div class="comments ipsType_richText"><p>First comment</p></div></body></html>`

// TestRule16PageTextAboutThisFile: a LoversLab file page's text is its About This File
// section, made BBCode: headings, bold, lists, links and lazy pictures absolute, spoilers
// kept covered; its menus, scripts, emoticons and comments left out, its own brackets kept as
// text; the picture is og:image. The add a subscription card and the details show only these
// blocks, never the page's HTML (16 §2.9, 16 §4.3).
func TestRule16PageTextAboutThisFile(t *testing.T) {
	page := "https://www.loverslab.com/files/file/51965-example-hotel/"
	p, err := parsePageInfo([]byte(invisionPage), page)
	if err != nil {
		t.Fatal(err)
	}
	if p.Image != "https://www.loverslab.com/uploads/monthly_2026_12/cover.png" {
		t.Errorf("image: %q", p.Image)
	}
	for _, want := range []string{"[h2]Example Hotel[/h2]", "[b]Bill[/b]", "[noparse] guests [automatically].[/noparse]", "[img]https://www.loverslab.com/uploads/guide.png[/img]", "[list][*]Rooms", "[url=https://www.loverslab.com/files/file/1-dep/]Needs this[/url]", "[spoiler]"} {
		if !strings.Contains(p.Text, want) {
			t.Errorf("text lacks %q:\n%s", want, p.Text)
		}
	}
	for _, not := range []string{"Home", "alert", "smile.png", "First comment", "spacer.png", "<", "Short summary"} {
		if strings.Contains(p.Text, not) {
			t.Errorf("text has %q:\n%s", not, p.Text)
		}
	}
	bs := bbcode.Parse(p.Text)
	var all strings.Builder
	for _, b := range bs {
		all.WriteString(b.Text() + "\n")
	}
	if !strings.Contains(all.String(), "Bill guests [automatically].") {
		t.Errorf("laid out:\n%s", all.String())
	}
	if pt := p.PageText(page, p.DateModified); pt == nil || pt.From != "loverslab" {
		t.Errorf("page text: %+v", pt)
	}

	// another page: its summary, its picture
	q, err := parsePageInfo([]byte(`<meta property="og:title" content="X"><meta property="og:updated_time" content="2026-01-02"><meta name="description" content="A [b]plain[/b] summary">`), "https://example.org/mod")
	if err != nil {
		t.Fatal(err)
	}
	if q.Text != "[noparse]A [b]plain[/b] summary[/noparse]" || q.Image != "" || q.PageText("https://example.org/mod", q.DateModified).From != "page" {
		t.Errorf("summary page: %+v", q)
	}
	// nothing to say: no page text
	q, _ = parsePageInfo([]byte(`<meta property="og:title" content="X"><meta property="og:updated_time" content="2026-01-02">`), "https://example.org/mod")
	if q.PageText("https://example.org/mod", q.DateModified) != nil {
		t.Errorf("empty page text: %+v", q)
	}
}

// TestRule16ReadmeMarkdown: a README's Markdown becomes BBCode: headings, lists, quotes, code,
// tables, bold, links, pictures (Markdown and HTML) made absolute against the README; badges
// and HTML tags dropped, no italics (16 §4.3, 16 §7).
func TestRule16ReadmeMarkdown(t *testing.T) {
	base, _ := url.Parse("https://raw.githubusercontent.com/Example/colony/HEAD/README.md")
	md := "# Colony Tweaks\n[![build](https://img.shields.io/badge/x.svg)](https://ci)\n\n" +
		"<p align=\"center\"><img src=\"About/Preview.png\" width=\"300\"></p>\n\n" +
		"Makes *colonies* **better**. See [the wiki](https://example.org/wiki) or <https://example.org>.\n" +
		"Year 2024 and `[code]` stay text.\n\n" +
		"Features\n--------\n- one\n- two\n  continued\n\n1. first\n2. second\n\n> quoted\n\n" +
		"```\nlet x = 1\n```\n\n| A | B |\n|---|---|\n| 1 | 2 |\n\n![shot](img/shot.png)\n"
	got := MarkdownBBCode(md, base)
	for _, want := range []string{
		"[h1]Colony Tweaks[/h1]",
		"[img]https://raw.githubusercontent.com/Example/colony/HEAD/About/Preview.png[/img]",
		"Makes colonies [b]better[/b].",
		"[url=https://example.org/wiki]the wiki[/url]",
		"[url=https://example.org]https://example.org[/url]",
		"Year 2024 and [noparse][code][/noparse] stay text.",
		"[h2]Features[/h2]", "[list][*]one\n[*]two\ncontinued\n[/list]", "[olist][*]first", "[quote]quoted[/quote]",
		"[code]let x = 1\n[/code]", "[table][tr][td]A[/td][td]B[/td][/tr][tr][td]1[/td]",
		"[img]https://raw.githubusercontent.com/Example/colony/HEAD/img/shot.png[/img]",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("lacks %q:\n%s", want, got)
		}
	}
	for _, not := range []string{"shields.io", "<p", "*colonies*", "width="} {
		if strings.Contains(got, not) {
			t.Errorf("has %q:\n%s", not, got)
		}
	}
	if firstImage(got) != "https://raw.githubusercontent.com/Example/colony/HEAD/About/Preview.png" {
		t.Errorf("first image: %q", firstImage(got))
	}
}

// rewrite sends every request to srv, keeping its path: a known Git host in a test.
type rewrite struct{ srv *httptest.Server }

func (r rewrite) RoundTrip(req *http.Request) (*http.Response, error) {
	u, _ := url.Parse(r.srv.URL)
	req = req.Clone(req.Context())
	req.Header.Set("X-Host", req.URL.Host)
	req.URL.Scheme, req.URL.Host = u.Scheme, u.Host
	return r.srv.Client().Transport.RoundTrip(req)
}

// TestRule16ReadmePreview: the add a subscription card reads a repository's README.md at its
// default branch from the host's raw address (GitHub, GitLab and gitgud.io, Codeberg), at
// most two GETs and no cookies; unknown hosts are not read (16 §2.9).
func TestRule16ReadmePreview(t *testing.T) {
	var asked []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.Header.Get("X-Host")+r.URL.Path)
		if r.Header.Get("Cookie") != "" {
			t.Errorf("cookie sent")
		}
		if r.URL.Path == "/Example/colony/HEAD/readme.md" {
			fmt.Fprint(w, "# Hi\n![p](shot.png)\ntext")
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	client := &http.Client{Transport: rewrite{srv}}
	p, err := ReadReadme(context.Background(), client, "https://github.com/Example/colony.git")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(asked, ",") != "raw.githubusercontent.com/Example/colony/HEAD/README.md,raw.githubusercontent.com/Example/colony/HEAD/readme.md" {
		t.Errorf("asked: %v", asked)
	}
	if p.From != "readme" || p.Image != "https://raw.githubusercontent.com/Example/colony/HEAD/shot.png" || !strings.Contains(p.Text, "[h1]Hi[/h1]") {
		t.Errorf("readme: %+v", p)
	}
	for repo, want := range map[string]string{
		"https://gitgud.io/Example/colony":    "https://gitgud.io/Example/colony/-/raw/HEAD/README.md",
		"https://gitlab.com/Example/colony":   "https://gitlab.com/Example/colony/-/raw/HEAD/README.md",
		"https://codeberg.org/Example/colony": "https://codeberg.org/api/v1/repos/Example/colony/raw/README.md",
	} {
		if got := readmeURLs(repo); len(got) != 2 || got[0] != want {
			t.Errorf("%s: %v", repo, got)
		}
	}
	asked = nil
	if _, err := ReadReadme(context.Background(), client, "https://example.org/Example/colony"); err == nil || len(asked) != 0 {
		t.Errorf("unknown host read: %v %v", err, asked)
	}
	asked = nil
	if _, err := ReadReadme(context.Background(), client, "https://gitlab.com/Example/none"); err == nil || len(asked) != 2 {
		t.Errorf("no README: %v %v", err, asked)
	}
}

// TestRule16PageTextKept: a page subscription keeps its page's text beside its record and
// shows it, else the README its files carry; a Git subscription shows the README of its tree;
// a rewrite with the same text leaves the file alone (16 §4.3).
func TestRule16PageTextKept(t *testing.T) {
	dir := t.TempDir()
	page := &Record{Kind: "page", URL: "https://www.loverslab.com/files/file/1-x/"}
	if DescriptionOf(dir, page) != nil || DescriptionOf(dir, nil) != nil {
		t.Fatal("description of an empty folder")
	}
	if err := os.WriteFile(filepath.Join(dir, "ReadMe.TXT"), []byte("Plain [text]\r\nline two"), 0o644); err != nil {
		t.Fatal(err)
	}
	if p := DescriptionOf(dir, page); p == nil || p.From != "readme" || p.Text != "[noparse]Plain [text][/noparse]\nline two" {
		t.Fatalf("readme fallback: %+v", p)
	}
	kept := &PageText{From: "loverslab", Image: "https://x/cover.png", Text: "About"}
	if err := WritePageText(dir, kept); err != nil {
		t.Fatal(err)
	}
	if p := DescriptionOf(dir, page); p == nil || p.From != "loverslab" || p.Shown() != "[img]https://x/cover.png[/img]\nAbout" {
		t.Fatalf("kept: %+v", p)
	}
	st, _ := os.Stat(filepath.Join(dir, PageTextFile))
	if err := WritePageText(dir, &PageText{From: "loverslab", Image: "https://x/cover.png", Text: "About"}); err != nil {
		t.Fatal(err)
	}
	if st2, _ := os.Stat(filepath.Join(dir, PageTextFile)); !st2.ModTime().Equal(st.ModTime()) {
		t.Error("unchanged text rewritten")
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Tree\n![p](About/Preview.png)"), 0o644); err != nil {
		t.Fatal(err)
	}
	if p := DescriptionOf(dir, &Record{Kind: "git", Repo: "https://github.com/Example/tree"}); p == nil || !strings.HasPrefix(p.Text, "[h1]Tree[/h1]\n") || p.Image != "https://raw.githubusercontent.com/Example/tree/HEAD/About/Preview.png" || !strings.Contains(p.Text, "[img]"+p.Image+"[/img]") {
		t.Fatalf("git readme: %+v", p)
	}
	if p := DescriptionOf(dir, &Record{Kind: "git", Repo: `C:\repos\tree`}); p == nil || p.Text != "[h1]Tree[/h1]" {
		t.Fatalf("local git readme: %+v", p)
	}
	if DescriptionOf(dir, &Record{Kind: "steamcmd"}) != nil {
		t.Fatal("steamcmd has a page")
	}
}

// TestRule16PreviewRevision: raw paths separate tag, branch and full commit,
// including the base of relative images. Reject traversal (16 §2.9).
func TestRule16PreviewRevision(t *testing.T) {
	repo := "https://github.com/E/c"
	sha := strings.Repeat("a", 40)
	for _, c := range []struct{ kind, ref, expected string }{{"branch", "foo/bar", "refs/heads/foo/bar"}, {"tag", "foo/bar", "refs/tags/foo/bar"}, {"commit", sha, sha}} {
		urls := readmeAt(repo, c.kind, c.ref)
		if len(urls) != 2 || urls[0] != "https://raw.githubusercontent.com/E/c/"+c.expected+"/README.md" {
			t.Fatal(urls)
		}
	}
	if readmeAt(repo, "branch", "../x") != nil || readmeAt(repo, "commit", "bad") != nil {
		t.Fatal("invalid ref")
	}
}
