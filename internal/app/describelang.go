package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"golang.org/x/net/html"

	"github.com/ToumanLin/RimArcho/internal/bbcode"
	"github.com/ToumanLin/RimArcho/internal/l10ndata"
)

// Workshop descriptions in the interface's language (16 §4.3 item 7). GetPublishedFileDetails
// answers only with the item's default text, and the localized IPublishedFileService/GetDetails
// needs a Web API key. An installed anonymous connector can request localized BBCode
// directly; otherwise the Workshop page with l=<Steam language> supplies HTML.

// steamLangs maps the interface's languages (l10ndata.Locales) to Steam's language names.
var steamLangs = map[string]string{"en": "english", "zh": "schinese", "zh-TW": "tchinese", "ja": "japanese", "ko": "koreana", "ru": "russian"}

// workshopPage is the public Workshop page; tests that point App.SteamAPI elsewhere get
// the page from the same server.
const workshopPage = "https://steamcommunity.com"

// workshopLangCache is the Workshop page in one language: <id>.<steam language>.json.
type workshopLangCache struct {
	ID          string `json:"id"`
	Lang        string `json:"lang"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"` // localized BBCode; "" when Same
	// Same: the page shows the default text, which the default cache already holds.
	Same bool `json:"same,omitempty"`
	// TimeUpdated is the default details' time_updated when the page was read: the page
	// is fresh while the default details have not changed since.
	TimeUpdated int64 `json:"time_updated"`
	Fetched     int64 `json:"fetched"`
	// Failed: the page had no description (an age gate, a sign-in or error page) or Steam
	// refused it; kept for a day so that the page is not asked for again meanwhile.
	Failed string `json:"failed,omitempty"`
}

// langFailedFor is how long a failed page read is kept (like a removed item, 16 §2.16.1 C01).
const langFailedFor = 24 * time.Hour

// TranslationNotCached is Description.WorkshopState when the default text is shown but its
// translation into the interface's language has not been read yet: the windows fetch it
// after the cursor rests, as for "not cached" (16 §4.3 item 7).
const TranslationNotCached = "translation not cached"

// pageError is a failed page read; keep says whether it is kept in the cache (langFailedFor).
type pageError struct {
	error
	keep bool
}

func (a *App) workshopLangCachePath(id, lang string) string {
	return filepath.Join(a.cacheDir("workshop"), id+"."+lang+".json")
}

func (a *App) readWorkshopLangCache(id, lang string) (workshopLangCache, bool) {
	var c workshopLangCache
	if a.Home == "" || !isDigits(id) || !validWorkshopLang(lang) {
		return c, false
	}
	b, err := os.ReadFile(a.workshopLangCachePath(id, lang))
	return c, err == nil && json.Unmarshal(b, &c) == nil && c.ID == id && c.Lang == lang && c.usable()
}

func validWorkshopLang(lang string) bool {
	for _, name := range steamLangs {
		if name == lang {
			return true
		}
	}
	return false
}

func (c workshopLangCache) usable() bool {
	return c.Same || c.Failed != "" || strings.TrimSpace(c.Description) != ""
}

func (a *App) storeWorkshopLangCache(c *workshopLangCache) {
	if !isDigits(c.ID) || !validWorkshopLang(c.Lang) || !c.usable() || a.Home == "" {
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
	a.commitWorkshopCache(func() {
		// Different default revisions have independent flights but share
		// one translation. A failed flight must not erase usable text.
		if cur, ok := a.readWorkshopLangCache(c.ID, c.Lang); ok &&
			(cur.TimeUpdated > c.TimeUpdated || cur.TimeUpdated == c.TimeUpdated && cur.Fetched > c.Fetched || c.Failed != "" && cur.Failed == "") {
			return
		}
		_ = writeFileAtomic(path, b)
	})
}

var languageReads workshopReads[*workshopLangCache]

// localizeWorkshop replaces d.Workshop (the default text c) with the Workshop page's
// translation into the interface's language, when the default text is in another language
// and the page has one. The page is read on the same terms as the details (fetch, workshop.fetch,
// refresh); a failure keeps the default text and says why in d.WorkshopLangState. Without
// fetch, a missing translation sets d.WorkshopState to TranslationNotCached.
func (a *App) localizeWorkshop(d *Description, c workshopCache, fetch, refresh, background bool) {
	ui := l10ndata.ResolveLang(a.Store.Meta("cfg:ui.lang"))
	lang := steamLangs[ui]
	if lang == "" || c.Result != 1 {
		return
	}
	if got := textLang(c.Title + "\n" + c.Description); got == "" || got == ui || got == "zh" && ui == l10ndata.TraditionalChinese {
		return // already in the interface's language (Chinese in either script), or no words to translate
	}
	lc, ok := a.readWorkshopLangCache(c.ID, lang)
	fresh := ok && !refresh && lc.TimeUpdated >= c.TimeUpdated &&
		(lc.Failed == "" || a.Now().Sub(time.Unix(lc.Fetched, 0)) < langFailedFor)
	switch {
	case fresh || !a.WorkshopFetch():
	case !fetch:
		if d.WorkshopState == "cached" || d.WorkshopState == "fetched" {
			d.WorkshopState = TranslationNotCached
		}
	default:
		old := ok && lc.Failed == "" && !lc.Same && lc.Description != ""
		key := fmt.Sprintf("%s/%s/%d", c.ID, lang, c.TimeUpdated)
		parent := a.subscriptionContext()
		if old && !refresh {
			parent = workshopRecheck(parent)
		}
		a = a.workshopReader()
		nl, err := languageReads.one(parent, a, key, background && old && !refresh, func(ctx context.Context) (*workshopLangCache, error) {
			page, err := a.localizedPage(ctx, c, lang)
			var pe *pageError
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if err == nil {
				a.storeWorkshopLangCache(page)
			} else if !old && errors.As(err, &pe) && pe.keep {
				a.storeWorkshopLangCache(&workshopLangCache{ID: c.ID, Lang: lang, TimeUpdated: c.TimeUpdated, Fetched: a.Now().Unix(), Failed: err.Error()})
			}
			return page, err
		})
		if nl != nil && nl.usable() && (!ok || nl.TimeUpdated >= lc.TimeUpdated) {
			lc, ok = *nl, true
		} else if err != nil {
			d.WorkshopLangState = err.Error()
		}
	}
	if ok && lc.Failed == "" && !lc.Same && strings.TrimSpace(lc.Description) != "" {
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
func (a *App) fetchWorkshopPage(ctx context.Context, c workshopCache, lang string) (*workshopLangCache, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", a.workshopPageURL(c.ID, lang), nil)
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
		// A limit or a server error starts the gate's cooldown instead (11 §2.1).
		limit := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusForbidden || resp.StatusCode >= 500
		return nil, &pageError{fmt.Errorf("Steam answered %s", resp.Status), !limit}
	}
	title, desc, err := parseWorkshopPage(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, &pageError{err, errors.Is(err, errNoPageDescription)}
	}
	return a.localizedText(c, lang, title, desc), nil
}

func (a *App) localizedText(c workshopCache, lang, title, desc string) *workshopLangCache {
	out := &workshopLangCache{ID: c.ID, Lang: lang, Title: title, Description: desc, TimeUpdated: c.TimeUpdated, Fetched: a.Now().Unix()}
	if sameText(desc, c.Description) {
		out.Same, out.Description = true, "" // no translation: the default text keeps its own BBCode
	}
	return out
}

// sameText: the page's text is the default text, compared as words without images, spaces
// or punctuation, since the page's HTML does not turn back into exactly the author's BBCode.
func sameText(page, def string) bool {
	norm := func(s string) string {
		var b strings.Builder
		for _, r := range startText(bbcode.Parse(s)) {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				b.WriteRune(unicode.ToLower(r))
			}
		}
		return b.String()
	}
	return norm(page) == norm(def)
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

// isEmbed: a [previewyoutube] or similar video Steam draws itself.
func isEmbed(n *html.Node) bool {
	return strings.Contains(strings.ToLower(htmlAttr(n, "class")), "youtube")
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
		b.WriteString(strings.ReplaceAll(t, "[", "[noparse][[/noparse]")) // a "[" is text, never a tag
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
	case n.Data == "script" || n.Data == "style" || n.Data == "iframe" || hasClass(n, "bb_link_host") || isEmbed(n):
		// the host after an outside link, a video: Steam adds them, the BBCode has none
	case n.Data == "img" && hasClass(n, "emoticon"):
		if alt := htmlAttr(n, "alt"); len(alt) > 2 && strings.HasPrefix(alt, ":") && strings.HasSuffix(alt, ":") {
			b.WriteString(alt)
		}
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
// "zh", "ja", "ko", "ru", "en", "latin" (a Latin-script language other than English), or ""
// with too few letters to tell. One CJK character counts as much as a short Latin word.
func textLang(s string) string {
	if len(s) > 16000 { // the start is enough, and the details pane is waiting
		s = strings.ToValidUTF8(s[:16000], "")
	}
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
	switch {
	case best < 20:
		return ""
	case lang == "zh" && kana >= 2 && kana*50 >= han+kana: // kana, even among many kanji
		return "ja"
	case lang == "en" && !englishWords(string(plain)):
		return "latin"
	}
	return lang
}

// englishCommon are frequent English words that other Latin-script languages rarely use.
var englishCommon = map[string]bool{"the": true, "and": true, "of": true, "to": true, "is": true, "it": true,
	"you": true, "that": true, "for": true, "with": true, "this": true, "are": true, "your": true,
	"can": true, "will": true, "from": true, "if": true, "have": true, "or": true, "not": true, "be": true}

// englishWords: at least one word in fourteen is a common English word (English prose is
// about one in four; French, German or Spanish prose almost none).
func englishWords(s string) bool {
	words, common := 0, 0
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return r > 0x7f || !unicode.IsLetter(r) }) {
		words++
		if englishCommon[w] {
			common++
		}
	}
	return words > 0 && common*14 >= words
}
