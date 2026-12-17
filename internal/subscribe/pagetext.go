package subscribe

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// A subscription's page text (16 §4.3): what its page says about the Mod, kept beside the
// record so that the details show it without going online. Text is BBCode, the format the
// details already lay out for Workshop pages; page HTML and Markdown are converted to it and
// never shown as such.

// PageTextFile is where a page subscription keeps its page's text.
const PageTextFile = ".rimarcho/page.json"

// PageText is a page's picture and the start of its description.
type PageText struct {
	// From: "loverslab" (the file page's About This File), "page" (another page's
	// description), "readme" (a repository's README).
	From   string    `json:"from"`
	Image  string    `json:"image,omitempty"` // an absolute http(s) URL
	Text   string    `json:"text"`            // BBCode
	ReadAt time.Time `json:"read_at,omitzero"`
}

// pageTextMax bounds the stored text: a page's description, not its whole site.
const pageTextMax = 32 << 10

// Shown is the text the details show: the page's picture first when the text lacks it.
func (p *PageText) Shown() string {
	if p.Empty() {
		return ""
	}
	if p.Image != "" && !strings.Contains(p.Text, p.Image) {
		return "[img]" + p.Image + "[/img]\n" + p.Text
	}
	return p.Text
}

// Empty reports a page text with nothing to show.
func (p *PageText) Empty() bool { return p == nil || strings.TrimSpace(p.Text) == "" && p.Image == "" }

// DescriptionOf is what a subscription's details show as its page (16 §4.3): a page
// subscription's kept page text, else (and for a Git subscription) the README in its folder.
func DescriptionOf(dir string, r *Record) *PageText {
	if r == nil {
		return nil
	}
	switch r.Kind {
	case "page":
		if p := ReadPageText(dir); p != nil {
			return p
		}
		return TreeReadme(dir, nil)
	case "git":
		// relative pictures as the host shows them: against the raw README of the repository
		var base *url.URL
		kind, ref := r.RefType, r.Ref
		if len(r.Installed) == 40 {
			kind, ref = "commit", r.Installed
		}
		if urls := readmeAt(r.GitURL(), kind, ref); urls != nil {
			base, _ = url.Parse(urls[0])
		}
		return TreeReadme(dir, base)
	}
	return nil
}

// ReadPageText reads dir's page text; nil when there is none.
func ReadPageText(dir string) *PageText {
	b, err := os.ReadFile(filepath.Join(dir, PageTextFile))
	if err != nil {
		return nil
	}
	var p PageText
	if json.Unmarshal(b, &p) != nil || p.Empty() {
		return nil
	}
	return &p
}

// WritePageText stores p in dir, replacing the file whole.
func WritePageText(dir string, p *PageText) error {
	if p.Empty() {
		return nil
	}
	if old := ReadPageText(dir); old != nil && old.From == p.From && old.Text == p.Text && old.Image == p.Image {
		return nil // unchanged: an update check rewrites nothing
	}
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(dir, PageTextFile), append(b, '\n'))
}

// TreeReadme is the README at the top of a Mod folder (README.md, then README.txt, any
// case): a Git subscription's tree, or a download that carries one; base makes its relative
// pictures absolute (nil drops them). Nil when there is none.
func TreeReadme(dir string, base *url.URL) *PageText {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	for _, want := range []string{"readme.md", "readme.markdown", "readme.txt", "readme"} {
		for _, e := range entries {
			if e.IsDir() || strings.ToLower(e.Name()) != want {
				continue
			}
			f, err := os.Open(filepath.Join(dir, e.Name()))
			if err != nil {
				continue
			}
			b, _ := io.ReadAll(io.LimitReader(f, 1<<20))
			f.Close()
			text := string(b)
			if strings.HasSuffix(want, ".txt") || want == "readme" {
				text = plainBBCode(text)
			} else {
				text = MarkdownBBCode(text, base)
			}
			if p := (&PageText{From: "readme", Text: clip(text), Image: firstImage(text)}); !p.Empty() {
				return p
			}
		}
	}
	return nil
}

// readmeURLs are the raw addresses of a public repository's README at its default branch,
// most likely first; nil for a host RimArcho does not know.
func readmeURLs(repo string) []string {
	u, err := url.Parse(strings.TrimSuffix(strings.TrimRight(repo, "/"), ".git"))
	if err != nil || u.Scheme != "https" || u.User != nil {
		return nil
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return nil
	}
	owner, name := parts[0], parts[1]
	var base string
	switch strings.TrimPrefix(strings.ToLower(u.Host), "www.") {
	case "github.com":
		base = "https://raw.githubusercontent.com/" + owner + "/" + name + "/HEAD/"
	case "gitlab.com", "gitgud.io":
		base = "https://" + strings.ToLower(u.Host) + "/" + owner + "/" + name + "/-/raw/HEAD/"
	case "codeberg.org":
		// Gitea's API: no ref is the default branch
		base = "https://codeberg.org/api/v1/repos/" + owner + "/" + name + "/raw/"
	default:
		return nil
	}
	return []string{base + "README.md", base + "readme.md"}
}

// ReadReadme reads a public repository's README.md at its default branch: at most two GETs,
// no cookies. Its images are made absolute against the README's own address.
func ReadReadme(ctx context.Context, client *http.Client, repo string) (*PageText, error) {
	return ReadReadmeAt(ctx, client, repo, "default", "")
}

// Keep a branch and tag of the same name distinct, including in relative images.
func readmeAt(repo, kind, ref string) []string {
	urls := readmeURLs(repo)
	if ref == "" {
		return urls
	}
	if len(urls) == 0 || !strings.Contains(urls[0], "/HEAD/") || len(ref) > 255 || strings.Contains(ref, "..") || strings.Contains(ref, "//") || strings.HasPrefix(ref, "/") || strings.HasSuffix(ref, "/") {
		return nil
	}
	for _, r := range ref {
		if r <= 32 || strings.ContainsRune("\\~^:?*[#%", r) {
			return nil
		}
	}
	switch kind {
	case "branch":
		ref = "refs/heads/" + ref
	case "tag":
		ref = "refs/tags/" + ref
	case "commit":
		if len(ref) != 40 || strings.Trim(ref, "0123456789abcdefABCDEF") != "" {
			return nil
		}
	default:
		return nil
	}
	for i, s := range urls {
		pos := strings.LastIndex(s, "/HEAD/")
		if pos < 0 {
			return nil
		}
		urls[i] = s[:pos] + "/" + ref + s[pos+5:]
	}
	return urls
}

func ReadReadmeAt(ctx context.Context, client *http.Client, repo, kind, ref string) (*PageText, error) {
	urls := readmeAt(repo, kind, ref)
	if urls == nil {
		return nil, fmt.Errorf("README preview not available for %s", repo)
	}
	c := http.Client{Timeout: 20 * time.Second}
	if client != nil {
		c = *client
	}
	c.Jar = nil
	var last error
	for _, raw := range urls {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "RimArcho")
		resp, err := c.Do(req)
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if resp.StatusCode == http.StatusNotFound {
			last = fmt.Errorf("no README in %s", repo)
			continue
		}
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("README %s: HTTP %d", repo, resp.StatusCode)
		}
		base, _ := url.Parse(raw)
		p := &PageText{From: "readme", Text: clip(MarkdownBBCode(string(b), base))}
		p.Image = firstImage(p.Text)
		return p, nil
	}
	return nil, last
}

// ---- HTML ----

// pageDescription finds a page's description: LoversLab's (Invision's) About This File,
// else the page's own summary (og:description, then description). image: og:image, else the
// description's first picture.
func pageDescription(root *html.Node, base *url.URL, ogImage, summary string) (text, image string) {
	if about := aboutThisFile(root); about != nil {
		w := &bbWriter{base: base}
		w.children(about)
		text = clip(w.String())
	}
	if strings.TrimSpace(text) == "" {
		text = clip(plainBBCode(summary))
	}
	image = absoluteImage(base, ogImage)
	if image == "" {
		image = firstImage(text)
	}
	return text, image
}

// aboutThisFile is the element that holds a file page's description: the content after the
// heading "About This File" (Invision Community 4 and 5), else the page's first rich-text
// block. Nil when the page has neither.
func aboutThisFile(root *html.Node) *html.Node {
	var heading, rich *html.Node
	var find func(*html.Node)
	find = func(n *html.Node) {
		if heading != nil {
			return
		}
		if n.Type == html.ElementNode {
			switch n.Data {
			case "h1", "h2", "h3", "h4":
				if strings.EqualFold(collapse(nodeText(n)), "About This File") {
					heading = n
					return
				}
			case "div", "section", "article":
				cls := " " + attr(n, "class") + " "
				if rich == nil && (strings.Contains(cls, " ipsType_richText ") || strings.Contains(cls, " ipsRichText ")) {
					rich = n
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			find(c)
		}
	}
	find(root)
	if heading == nil {
		return rich
	}
	// the description is what follows the heading: its next element sibling, or the
	// heading's section when the heading is alone at the top of it
	for n := heading; n != nil && n != root; n = n.Parent {
		for s := n.NextSibling; s != nil; s = s.NextSibling {
			if s.Type == html.ElementNode && collapse(nodeText(s)) != "" {
				return s
			}
		}
	}
	return rich
}

var spaceRun = regexp.MustCompile(`\s+`)

func collapse(s string) string { return strings.TrimSpace(spaceRun.ReplaceAllString(s, " ")) }

// bbWriter turns an HTML description into BBCode: headings, paragraphs, lists, bold,
// strikes, links, pictures, quotes, code, tables and spoilers; everything else is its text.
type bbWriter struct {
	b    strings.Builder
	base *url.URL
}

func (w *bbWriter) String() string { return tidyBBCode(w.b.String()) }

func (w *bbWriter) children(n *html.Node) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		w.node(c)
	}
}

func (w *bbWriter) wrap(open, close string, n *html.Node) {
	w.b.WriteString(open)
	w.children(n)
	w.b.WriteString(close)
}

func (w *bbWriter) node(n *html.Node) {
	switch n.Type {
	case html.TextNode:
		w.b.WriteString(bbText(spaceRun.ReplaceAllString(n.Data, " ")))
		return
	case html.ElementNode:
	default:
		return
	}
	cls := " " + attr(n, "class") + " "
	switch n.Data {
	case "script", "style", "noscript", "template", "iframe", "svg", "button", "form", "input", "select", "textarea", "nav", "video", "audio", "object", "embed":
	case "br":
		w.b.WriteString("\n")
	case "hr":
		w.b.WriteString("\n[hr]\n")
	case "img":
		if u := absoluteImage(w.base, imgSource(n)); u != "" {
			w.b.WriteString("\n[img]" + u + "[/img]\n")
		}
	case "h1", "h2", "h3", "h4", "h5", "h6":
		level := min(int(n.Data[1]-'0'), 3)
		w.wrap(fmt.Sprintf("\n[h%d]", level), fmt.Sprintf("[/h%d]\n", level), n)
	case "p", "div", "section", "article", "header", "footer", "figure", "figcaption", "center", "dl", "dt", "dd":
		if strings.Contains(cls, " ipsSpoiler ") {
			w.wrap("\n[spoiler]", "[/spoiler]\n", n)
			return
		}
		if strings.Contains(cls, " ipsSpoiler_header ") {
			return // "Spoiler" toggle text
		}
		w.wrap("\n", "\n", n)
	case "ul":
		w.wrap("\n[list]", "[/list]\n", n)
	case "ol":
		w.wrap("\n[olist]", "[/olist]\n", n)
	case "li":
		w.wrap("[*]", "\n", n)
	case "b", "strong":
		w.wrap("[b]", "[/b]", n)
	case "s", "strike", "del":
		w.wrap("[strike]", "[/strike]", n)
	case "a":
		href := strings.TrimSpace(attr(n, "href"))
		u, err := w.base.Parse(href)
		if href == "" || strings.HasPrefix(href, "#") || err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			w.children(n)
			return
		}
		w.wrap("[url="+strings.ReplaceAll(u.String(), "]", "%5D")+"]", "[/url]", n)
	case "blockquote":
		w.wrap("\n[quote]", "[/quote]\n", n)
	case "pre":
		w.b.WriteString("\n[code]" + strings.ReplaceAll(nodeText(n), "[/code]", "") + "[/code]\n")
	case "table":
		w.wrap("\n[table]", "[/table]\n", n)
	case "tr":
		w.wrap("[tr]", "[/tr]", n)
	case "td", "th":
		w.wrap("[td]", "[/td]", n)
	default:
		w.children(n)
	}
}

// imgSource is a picture's address: Invision's lazy pictures carry it in data-src.
func imgSource(n *html.Node) string {
	for _, k := range []string{"data-src", "data-fileid-src", "src"} {
		if v := strings.TrimSpace(attr(n, k)); v != "" && !strings.HasPrefix(v, "data:") {
			if k == "src" && strings.Contains(v, "spacer.png") {
				continue
			}
			return v
		}
	}
	return ""
}

// absoluteImage is raw resolved against base, when it is an http(s) picture worth showing
// (not an emoticon or a badge); "" otherwise.
func absoluteImage(base *url.URL, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var u *url.URL
	var err error
	if base != nil {
		u, err = base.Parse(raw)
	} else {
		u, err = url.Parse(raw)
	}
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return ""
	}
	// Never persist a signed image link from a private session.
	if base != nil && LoversLabPage(base.String()) && u.RawQuery != "" {
		return ""
	}
	low := strings.ToLower(u.String())
	if strings.Contains(low, "/emoticons/") || strings.Contains(low, "shields.io") || strings.Contains(low, "/badge") || strings.Contains(low, "badgen.net") {
		return ""
	}
	return strings.ReplaceAll(u.String(), "[", "%5B")
}

var imgTag = regexp.MustCompile(`(?i)\[img\]\s*([^\[\s]+)\s*\[/img\]`)

// firstImage is the first picture of a BBCode text.
func firstImage(text string) string {
	if m := imgTag.FindStringSubmatch(text); m != nil {
		return m[1]
	}
	return ""
}

// bbText keeps a page's own brackets from reading as BBCode tags.
func bbText(s string) string {
	if !strings.Contains(s, "[") {
		return s
	}
	return "[noparse]" + strings.ReplaceAll(s, "[/noparse]", "[/ noparse]") + "[/noparse]"
}

// plainBBCode is plain text as BBCode: its lines, nothing read as tags.
func plainBBCode(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	var out []string
	for _, l := range strings.Split(s, "\n") {
		out = append(out, bbText(strings.TrimRight(l, " \t")))
	}
	return tidyBBCode(strings.Join(out, "\n"))
}

var blankRun = regexp.MustCompile(`\n[ \t]*(\n[ \t]*)+`)

// tidyBBCode trims lines and keeps at most one empty line in a row.
func tidyBBCode(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(l)
	}
	s = strings.Join(lines, "\n")
	s = blankRun.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}

// clip cuts text at pageTextMax on a line end.
func clip(s string) string {
	if len(s) <= pageTextMax {
		return s
	}
	s = s[:pageTextMax]
	if i := strings.LastIndexByte(s, '\n'); i > 0 {
		s = s[:i]
	}
	return s + "\n…"
}

// ---- Markdown ----

var (
	mdHeading  = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*#*\s*$`)
	mdBullet   = regexp.MustCompile(`^(\s*)[-*+]\s+(.*)$`)
	mdOrdered  = regexp.MustCompile(`^(\s*)\d{1,9}[.)]\s+(.*)$`)
	mdRule     = regexp.MustCompile(`^\s*(?:(?:-\s*){3,}|(?:\*\s*){3,}|(?:_\s*){3,})$`)
	mdSetext   = regexp.MustCompile(`^\s*(=+|-+)\s*$`)
	mdTableSep = regexp.MustCompile(`^\s*\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)*\|?\s*$`)
	// inline: an image (possibly linked), a link, bold, strike, code, HTML pictures and tags
	mdLinkedImage = regexp.MustCompile(`\[!\[([^\]]*)\]\(([^)\s]+)(?:\s+"[^"]*")?\)\]\(([^)\s]+)(?:\s+"[^"]*")?\)`)
	mdImage       = regexp.MustCompile(`!\[([^\]]*)\]\(([^)\s]+)(?:\s+"[^"]*")?\)`)
	mdLink        = regexp.MustCompile(`\[([^\]]+)\]\(([^)\s]+)(?:\s+"[^"]*")?\)`)
	mdAuto        = regexp.MustCompile(`<(https?://[^>\s]+)>`)
	mdBold        = regexp.MustCompile(`\*\*([^*]+)\*\*|__([^_]+)__`)
	mdStrike      = regexp.MustCompile(`~~([^~]+)~~`)
	mdCode        = regexp.MustCompile("`([^`]+)`")
	mdEm          = regexp.MustCompile(`(^|[^\w*])\*([^*\s][^*]*)\*|(^|[^\w_])_([^_\s][^_]*)_`)
	htmlImg       = regexp.MustCompile(`(?i)<img\b[^>]*?\bsrc\s*=\s*["']([^"']+)["'][^>]*>`)
	htmlBreak     = regexp.MustCompile(`(?i)<br\s*/?>`)
	htmlTag       = regexp.MustCompile(`(?s)<!--.*?-->|</?[a-zA-Z][^>]*>`)
	htmlBlock     = regexp.MustCompile(`(?i)^\s*</?(p|div|h[1-6]|table|tr|td|th|details|summary|center|picture|source)\b`)
)

// MarkdownBBCode turns a README's Markdown into BBCode: headings, paragraphs, lists, quotes,
// code blocks, simple tables, bold, strikes, links and pictures (made absolute against base);
// HTML is its pictures and text.
func MarkdownBBCode(src string, base *url.URL) string {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = htmlBreak.ReplaceAllString(src, "\n")
	lines := strings.Split(src, "\n")
	var out strings.Builder
	inList, inCode, inTable := "", false, false
	endList := func() {
		if inList != "" {
			out.WriteString("[/" + inList + "]\n")
			inList = ""
		}
	}
	endTable := func() {
		if inTable {
			out.WriteString("[/table]\n")
			inTable = false
		}
	}
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		trim := strings.TrimSpace(l)
		if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
			endList()
			endTable()
			if inCode {
				out.WriteString("[/code]\n")
			} else {
				out.WriteString("[code]")
			}
			inCode = !inCode
			continue
		}
		if inCode {
			out.WriteString(strings.ReplaceAll(l, "[/code]", "") + "\n")
			continue
		}
		if trim == "" {
			endList()
			endTable()
			out.WriteString("\n")
			continue
		}
		if strings.Contains(trim, "|") && i+1 < len(lines) && mdTableSep.MatchString(lines[i+1]) && !inTable {
			endList()
			out.WriteString("[table]")
			inTable = true
			out.WriteString(mdRow(trim, base))
			i++ // the separator
			continue
		}
		if inTable {
			if strings.Contains(trim, "|") {
				out.WriteString(mdRow(trim, base))
				continue
			}
			endTable()
		}
		if i+1 < len(lines) && mdSetext.MatchString(lines[i+1]) && !mdBullet.MatchString(l) && !htmlBlock.MatchString(l) && strings.TrimSpace(lines[i+1]) != "" {
			endList()
			level := 1
			if strings.HasPrefix(strings.TrimSpace(lines[i+1]), "-") {
				level = 2
			}
			fmt.Fprintf(&out, "[h%d]%s[/h%d]\n", level, mdInline(trim, base), level)
			i++
			continue
		}
		if mdRule.MatchString(l) {
			endList()
			out.WriteString("[hr]\n")
			continue
		}
		if m := mdHeading.FindStringSubmatch(trim); m != nil {
			endList()
			level := min(len(m[1]), 3)
			fmt.Fprintf(&out, "[h%d]%s[/h%d]\n", level, mdInline(m[2], base), level)
			continue
		}
		if m := mdBullet.FindStringSubmatch(l); m != nil {
			if inList != "list" {
				endList()
				out.WriteString("[list]")
				inList = "list"
			}
			out.WriteString("[*]" + mdInline(m[2], base) + "\n")
			continue
		}
		if m := mdOrdered.FindStringSubmatch(l); m != nil {
			if inList != "olist" {
				endList()
				out.WriteString("[olist]")
				inList = "olist"
			}
			out.WriteString("[*]" + mdInline(m[2], base) + "\n")
			continue
		}
		if strings.HasPrefix(trim, ">") {
			endList()
			out.WriteString("[quote]" + mdInline(strings.TrimSpace(strings.TrimLeft(trim, ">")), base) + "[/quote]\n")
			continue
		}
		if inList != "" && (strings.HasPrefix(l, "  ") || strings.HasPrefix(l, "\t")) {
			out.WriteString(mdInline(trim, base) + "\n") // a list item's continuation
			continue
		}
		endList()
		out.WriteString(mdInline(trim, base) + "\n")
	}
	endList()
	endTable()
	if inCode {
		out.WriteString("[/code]\n")
	}
	return tidyBBCode(out.String())
}

func mdRow(line string, base *url.URL) string {
	line = strings.Trim(strings.TrimSpace(line), "|")
	var b strings.Builder
	b.WriteString("[tr]")
	for _, c := range strings.Split(line, "|") {
		b.WriteString("[td]" + mdInline(strings.TrimSpace(c), base) + "[/td]")
	}
	b.WriteString("[/tr]")
	return b.String()
}

// mdInline converts one line's inline Markdown. Pictures go on lines of their own; the text
// between them keeps its own brackets out of BBCode.
func mdInline(s string, base *url.URL) string {
	var pieces []string
	keep := func(bb string) string {
		pieces = append(pieces, bb)
		return fmt.Sprintf("\x00%d\x00", len(pieces)-1)
	}
	link := func(raw string) string {
		var u *url.URL
		var err error
		if base != nil {
			u, err = base.Parse(raw)
		} else {
			u, err = url.Parse(raw)
		}
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			return ""
		}
		return strings.ReplaceAll(u.String(), "]", "%5D")
	}
	image := func(raw string) string {
		if u := absoluteImage(base, raw); u != "" {
			return keep("\n[img]" + u + "[/img]\n")
		}
		return ""
	}
	s = mdLinkedImage.ReplaceAllStringFunc(s, func(m string) string { return image(mdLinkedImage.FindStringSubmatch(m)[2]) })
	s = mdImage.ReplaceAllStringFunc(s, func(m string) string { return image(mdImage.FindStringSubmatch(m)[2]) })
	s = htmlImg.ReplaceAllStringFunc(s, func(m string) string { return image(html.UnescapeString(htmlImg.FindStringSubmatch(m)[1])) })
	s = mdCode.ReplaceAllStringFunc(s, func(m string) string { return keep(bbText(mdCode.FindStringSubmatch(m)[1])) })
	s = mdLink.ReplaceAllStringFunc(s, func(m string) string {
		g := mdLink.FindStringSubmatch(m)
		if u := link(g[2]); u != "" {
			return keep("[url="+u+"]") + g[1] + keep("[/url]")
		}
		return g[1]
	})
	s = mdAuto.ReplaceAllStringFunc(s, func(m string) string {
		u := mdAuto.FindStringSubmatch(m)[1]
		return keep("[url="+link(u)+"]") + u + keep("[/url]")
	})
	s = htmlTag.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = mdBold.ReplaceAllStringFunc(s, func(m string) string {
		g := mdBold.FindStringSubmatch(m)
		return keep("[b]") + g[1] + g[2] + keep("[/b]")
	})
	s = mdStrike.ReplaceAllStringFunc(s, func(m string) string {
		return keep("[strike]") + mdStrike.FindStringSubmatch(m)[1] + keep("[/strike]")
	})
	s = mdEm.ReplaceAllString(s, "$1$2$3$4") // no italics (16 §7)
	// the text between the kept pieces is text
	var b strings.Builder
	for i, part := range strings.Split(s, "\x00") {
		if i%2 == 1 { // keep wrote "\x00N\x00": every other part is a piece's number
			var n int
			if _, err := fmt.Sscanf(part, "%d", &n); err == nil && n < len(pieces) {
				b.WriteString(pieces[n])
			}
			continue
		}
		b.WriteString(bbText(part))
	}
	return b.String()
}
