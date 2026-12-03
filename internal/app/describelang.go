package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"golang.org/x/net/html"

	"github.com/ToumanLin/RimArcho/internal/bbcode"
	"github.com/ToumanLin/RimArcho/internal/l10ndata"
)

// Workshop descriptions in the interface's language (16 §4.3 item 7). GetPublishedFileDetails
// answers only with the item's default text, and the localized IPublishedFileService/GetDetails
// needs a Web API key; the Workshop page with l=<Steam language> shows the author's
// translation (or the default text when there is none), as HTML.

// steamLangs maps the interface's languages (l10ndata.Locales) to Steam's language names.
var steamLangs = map[string]string{"en": "english", "zh": "schinese", "ja": "japanese", "ko": "koreana", "ru": "russian"}

// workshopPage is the public Workshop page; tests that point App.SteamAPI elsewhere get
// the page from the same server.
const workshopPage = "https://steamcommunity.com"

// workshopLangCache is the Workshop page in one language: <id>.<steam language>.json.
type workshopLangCache struct {
	ID          string `json:"id"`
	Lang        string `json:"lang"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"` // BBCode made from the page; "" when Same
	// Same: the page shows the default text, which the default cache already holds.
	Same bool `json:"same,omitempty"`
	// TimeUpdated is the default details' time_updated when the page was read: the page
	// is fresh while the default details have not changed since.
	TimeUpdated int64 `json:"time_updated"`
	Fetched     int64 `json:"fetched"`
}

func (a *App) workshopLangCachePath(id, lang string) string {
	return filepath.Join(a.cacheDir("workshop"), id+"."+lang+".json")
}

func (a *App) readWorkshopLangCache(id, lang string) (workshopLangCache, bool) {
	var c workshopLangCache
	b, err := os.ReadFile(a.workshopLangCachePath(id, lang))
	return c, err == nil && json.Unmarshal(b, &c) == nil && c.ID == id && c.Lang == lang
}

func (a *App) storeWorkshopLangCache(c *workshopLangCache) {
	if !isDigits(c.ID) {
		return
	}
	b, err := json.Marshal(c)
	if err != nil {
		return
	}
	path := a.workshopLangCachePath(c.ID, c.Lang)
	if os.MkdirAll(filepath.Dir(path), 0o755) != nil {
		return
	}
	tmp := fmt.Sprintf("%s.%d.tmp", path, os.Getpid())
	if os.WriteFile(tmp, b, 0o644) != nil || os.Rename(tmp, path) != nil {
		os.Remove(tmp)
	}
}

// localizeWorkshop replaces d.Workshop (the default text c) with the Workshop page's
// translation into the interface's language, when the default text is in another language
// and the page has one. The page is read on the same terms as the details (fetch, workshop.fetch,
// refresh); a failure keeps the default text and says why in d.WorkshopLangState.
func (a *App) localizeWorkshop(d *Description, c workshopCache, fetch, refresh bool) {
	ui := l10ndata.ResolveLang(a.Store.Meta("cfg:ui.lang"))
	lang := steamLangs[ui]
	if lang == "" || c.Result != 1 {
		return
	}
	if got := textLang(c.Title + "\n" + c.Description); got == "" || got == ui {
		return // already in the interface's language, or no words to translate
	}
	lc, ok := a.readWorkshopLangCache(c.ID, lang)
	fresh := ok && !refresh && lc.TimeUpdated >= c.TimeUpdated
	if !fresh && fetch && a.WorkshopFetch() {
		nl, err := a.fetchWorkshopPage(c, lang)
		if err != nil {
			d.WorkshopLangState = err.Error()
		} else {
			lc, ok = *nl, true
			a.storeWorkshopLangCache(nl)
		}
	}
	if ok && !lc.Same && strings.TrimSpace(lc.Description) != "" {
		d.Workshop, d.WorkshopLang = lc.Description, lang
	}
}

func (a *App) workshopPageURL(id, lang string) string {
	base := workshopPage
	if a.SteamAPI != "" {
		if u, err := url.Parse(a.SteamAPI); err == nil && u.Host != "" {
			base = steamOrigin(u)
		}
	}
	return base + "/sharedfiles/filedetails/?id=" + id + "&l=" + lang
}

// fetchWorkshopPage reads the item's Workshop page in lang through the Steam gate (11 §2.1).
func (a *App) fetchWorkshopPage(c workshopCache, lang string) (*workshopLangCache, error) {
	req, err := http.NewRequestWithContext(a.subscriptionContext(), "GET", a.workshopPageURL(c.ID, lang), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	resp, err := a.steamDo(req)
	if isSteamBusy(err) {
		return nil, err
	}
	if err != nil {
		return nil, fmt.Errorf("Steam unreachable: %v", shortErr(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("Steam answered %s", resp.Status)
	}
	title, desc, err := parseWorkshopPage(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	out := &workshopLangCache{ID: c.ID, Lang: lang, Title: title, Description: desc, TimeUpdated: c.TimeUpdated, Fetched: a.Now().Unix()}
	if startText(bbcode.Parse(desc)) == startText(bbcode.Parse(c.Description)) {
		out.Same, out.Description = true, "" // no translation: the default text keeps its own BBCode
	}
	return out, nil
}

var errNoPageDescription = errors.New("the Workshop page has no description")

// parseWorkshopPage finds the title and the description on a Workshop page and turns the
// description's HTML back into BBCode.
func parseWorkshopPage(r io.Reader) (title, desc string, err error) {
	doc, err := html.Parse(r)
	if err != nil {
		return "", "", fmt.Errorf("unexpected answer from Steam: %v", err)
	}
	var descNode *html.Node
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "div" {
			switch {
			case hasClass(n, "workshopItemTitle") && title == "":
				title = strings.TrimSpace(textOf(n))
			case hasClass(n, "workshopItemDescription") && descNode == nil:
				descNode = n
			}
		}
		for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
			walk(ch)
		}
	}
	walk(doc)
	if descNode == nil {
		return title, "", errNoPageDescription
	}
	var b strings.Builder
	toBBCode(&b, descNode)
	return title, strings.TrimSpace(b.String()), nil
}

func hasClass(n *html.Node, class string) bool {
	for _, at := range n.Attr {
		if at.Key == "class" {
			for _, c := range strings.Fields(at.Val) {
				if c == class {
					return true
				}
			}
		}
	}
	return false
}

func htmlAttr(n *html.Node, key string) string {
	for _, at := range n.Attr {
		if at.Key == key {
			return at.Val
		}
	}
	return ""
}

// textOf is the text of n, <br> as a newline (for [code], whose content is verbatim).
func textOf(n *html.Node) string {
	var b strings.Builder
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		switch {
		case n.Type == html.TextNode:
			b.WriteString(n.Data)
		case n.Type == html.ElementNode && n.Data == "br":
			b.WriteByte('\n')
		}
		for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
			walk(ch)
		}
	}
	walk(n)
	return b.String()
}

// linkTarget undoes Steam's link filter (steamcommunity.com/linkfilter/?u=<address>).
func linkTarget(href string) string {
	u, err := url.Parse(href)
	if err != nil || !strings.HasSuffix(u.Host, "steamcommunity.com") || !strings.HasPrefix(u.Path, "/linkfilter") {
		return href
	}
	for _, k := range []string{"u", "url"} {
		if v := u.Query().Get(k); v != "" {
			return v
		}
	}
	return href
}

// toBBCode writes the children of n as the BBCode Steam made them from (16 §4.3 item 5
// lists the tags RimArcho renders).
func toBBCode(b *strings.Builder, n *html.Node) {
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		nodeBBCode(b, ch)
	}
}

func nodeBBCode(b *strings.Builder, n *html.Node) {
	switch n.Type {
	case html.TextNode:
		t := strings.NewReplacer("\r", "", "\n", " ", "\t", " ").Replace(n.Data)
		if strings.Contains(t, "[") && !strings.Contains(strings.ToLower(t), "[/noparse]") {
			t = "[noparse]" + t + "[/noparse]"
		}
		b.WriteString(t)
	case html.ElementNode:
		if tag, isBlock := bbTag(n); tag != "" {
			wrapBBCode(b, n, tag, isBlock)
		} else {
			elementBBCode(b, n)
		}
	}
}

// bbTag is the BBCode tag an element shows, and whether it starts a line of its own.
func bbTag(n *html.Node) (tag string, block bool) {
	for _, h := range []string{"h1", "h2", "h3"} {
		if n.Data == h || hasClass(n, "bb_"+h) {
			return h, true
		}
	}
	switch {
	case n.Data == "b" || n.Data == "strong":
		return "b", false
	case n.Data == "i" || n.Data == "em":
		return "i", false
	case n.Data == "u":
		return "u", false
	case n.Data == "s" || n.Data == "strike" || n.Data == "del" || hasClass(n, "bb_strike"):
		return "strike", false
	case hasClass(n, "bb_spoiler"):
		return "spoiler", false
	case n.Data == "ul":
		return "list", true
	case n.Data == "ol":
		return "olist", true
	case n.Data == "blockquote" || hasClass(n, "bb_blockquote"):
		return "quote", true
	case n.Data == "table" || hasClass(n, "bb_table"):
		return "table", true
	case n.Data == "tr" || hasClass(n, "bb_table_tr"):
		return "tr", false
	case n.Data == "th" || hasClass(n, "bb_table_th"):
		return "th", false
	case n.Data == "td" || hasClass(n, "bb_table_td"):
		return "td", false
	}
	return "", false
}

func wrapBBCode(b *strings.Builder, n *html.Node, tag string, block bool) {
	if block {
		newLine(b)
	}
	b.WriteString("[" + tag + "]")
	toBBCode(b, n)
	b.WriteString("[/" + tag + "]")
	if block {
		b.WriteByte('\n')
	}
}

// newLine ends the current line unless it is empty.
func newLine(b *strings.Builder) {
	if s := b.String(); s != "" && !strings.HasSuffix(s, "\n") {
		b.WriteByte('\n')
	}
}

// elementBBCode writes the elements that are not a plain tag around their content.
func elementBBCode(b *strings.Builder, n *html.Node) {
	switch {
	case n.Data == "script" || n.Data == "style":
	case n.Data == "br":
		b.WriteByte('\n')
	case n.Data == "a":
		href := linkTarget(htmlAttr(n, "href"))
		if href == "" || strings.ContainsAny(href, "[]") {
			toBBCode(b, n)
			return
		}
		b.WriteString("[url=" + href + "]")
		toBBCode(b, n)
		b.WriteString("[/url]")
	case n.Data == "img":
		if src := htmlAttr(n, "src"); src != "" && !strings.ContainsAny(src, "[]") {
			b.WriteString("[img]" + src + "[/img]")
		}
	case n.Data == "li":
		newLine(b)
		b.WriteString("[*]")
		toBBCode(b, n)
	case n.Data == "pre" || n.Data == "code" || hasClass(n, "bb_code"):
		if t := textOf(n); !strings.Contains(strings.ToLower(t), "[/code]") {
			newLine(b)
			b.WriteString("[code]" + t + "[/code]\n")
		}
	case n.Data == "hr":
		newLine(b)
		b.WriteString("[hr][/hr]\n")
	case n.Data == "p" || n.Data == "div":
		newLine(b)
		toBBCode(b, n)
		newLine(b)
	default:
		toBBCode(b, n)
	}
}

// textLang guesses the interface language a description is written in from its letters:
// "zh", "ja", "ko", "ru", "en", or "" with too few letters to tell. One CJK character
// counts as much as a short Latin word.
func textLang(s string) string {
	plain := []rune(startText(bbcode.Parse(s)))
	if len(plain) > 4000 {
		plain = plain[:4000]
	}
	var latin, cyr, hangul, kana, han int
	for _, r := range plain {
		switch {
		case unicode.Is(unicode.Han, r):
			han++
		case unicode.In(r, unicode.Hiragana, unicode.Katakana):
			kana++
		case unicode.Is(unicode.Hangul, r):
			hangul++
		case unicode.Is(unicode.Cyrillic, r):
			cyr++
		case r < 0x250 && unicode.IsLetter(r):
			latin++
		}
	}
	best, lang := 0, ""
	for _, x := range []struct {
		n    int
		lang string
	}{{latin, "en"}, {cyr, "ru"}, {hangul * 3, "ko"}, {(han + kana) * 3, "zh"}} {
		if x.n > best {
			best, lang = x.n, x.lang
		}
	}
	if lang == "zh" && kana*4 >= han {
		lang = "ja"
	}
	if best < 20 {
		return ""
	}
	return lang
}
