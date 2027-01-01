package view

import (
	"net/url"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/deps"
	"github.com/ToumanLin/RimArcho/internal/imgtext"
)

// ImageText is a description image's text for the window (16 §4.3).
type ImageText struct {
	URL   string         `json:"url"`
	State string         `json:"state"`
	W     int            `json:"w"`
	H     int            `json:"h"`
	Lines []imgtext.Line `json:"lines"`
	Text  string         `json:"text"`
	Again bool           `json:"again"` // read from a smaller copy: reading again can do better
	Parts int            `json:"parts"` // pages the web translation of all of it takes
}

// ImageTextOf prepares one result.
func ImageTextOf(t app.ImageText) ImageText {
	text := t.Text()
	return ImageText{URL: t.URL, State: t.State, W: t.W, H: t.H, Lines: t.Lines, Text: text, Again: t.Scaled, Parts: len(TranslateParts(text))}
}

// ImageTexts is what the window knows of a description's images before anything is read.
type ImageTexts struct {
	Ready     bool        `json:"ready"`     // the reader is installed
	Available bool        `json:"available"` // this system has one
	Texts     []ImageText `json:"texts"`     // read before
	Offer     []string    `json:"offer"`     // the download's confirmation
}

// BuildImageTexts reads only this computer's cache.
func BuildImageTexts(a *app.App, urls []string) ImageTexts {
	p := ImageTexts{Ready: a.ImageTextReady(), Available: a.ImageTextAvailable()}
	for _, t := range a.KeptImageTexts(urls) {
		p.Texts = append(p.Texts, ImageTextOf(t))
	}
	if !p.Ready && p.Available {
		o := a.OfferImageText()
		p.Offer = []string{
			Tf("Download once: %s", SizeText(o.Bytes)),
			T("Images are read on this computer and never uploaded."),
			"",
			T("From") + ": " + strings.Join(imageTextSources, ", "),
			"→ " + a.Deps().Status(deps.ImageText).Dir,
		}
	}
	return p
}

// imageTextSources names where the files come from: the models' publisher on either site,
// Microsoft's runtime on PyPI or a mirror of it.
var imageTextSources = []string{"Hugging Face / ModelScope", "PyPI"}

// Limits of Bing Translator's page, measured 2026-12-31: it shows a longer text in full but
// translates only its first 1,000 characters, and refuses an address over 4,096.
const (
	translateChars = 1000
	translateURL   = 4000
)

const translatePage = "https://www.bing.com/translator?"

// TranslateParts cuts text into pieces the page translates in full: between paragraphs
// where it can, else after a sentence, else at a space. Nothing is left out.
func TranslateParts(text string) []string {
	rest := strings.TrimSpace(text)
	var out []string
	for rest != "" {
		end := translateFit(rest)
		if end < len(rest) {
			end = cutAt(rest[:end])
		}
		if p := strings.TrimSpace(rest[:end]); p != "" {
			out = append(out, p)
		}
		rest = strings.TrimSpace(rest[end:])
	}
	return out
}

// translateFit is how many bytes of s fit one page.
func translateFit(s string) int {
	chars, size := 0, len(translatePage)+len("to=zh-Hans&text=")
	for i, r := range s {
		chars += max(1, utf16.RuneLen(r)) // the page counts as JavaScript does
		size += len(url.PathEscape(string(r)))
		if chars > translateChars || size > translateURL {
			return i
		}
	}
	return len(s)
}

func cutAt(s string) int {
	if i := strings.LastIndexByte(s, '\n'); i > len(s)/4 {
		return i + 1
	}
	best, space := 0, 0
	for i, r := range s {
		end := i + utf8.RuneLen(r)
		switch {
		case r == 0x3002 || r == 0xff01 || r == 0xff1f: // the full-width . ! ?
			best = end
		case strings.ContainsRune(".!?", r) && (end == len(s) || s[end] == ' ' || s[end] == '\n'):
			best = end
		case unicode.IsSpace(r):
			space = end
		}
	}
	if best > len(s)/4 {
		return best
	}
	if space > 0 {
		return space
	}
	return len(s)
}

// TranslateURL is the page with part filled in, into the interface's language. In the
// English interface a text in another script goes to English; one in Latin letters (most
// are English already) leaves the language to the page, which keeps the player's last one.
func TranslateURL(part, lang string) string {
	to := map[string]string{"zh": "zh-Hans", "zh-TW": "zh-Hant", "ja": "ja", "ko": "ko", "ru": "ru"}[lang]
	if to == "" && otherScript(part) {
		to = "en"
	}
	// %20, not +: the page shows a plus sign
	q := "text=" + strings.ReplaceAll(url.QueryEscape(part), "+", "%20")
	if to != "" {
		q = "to=" + to + "&" + q
	}
	return translatePage + q
}

func otherScript(s string) bool {
	latin, other := 0, 0
	for _, r := range s {
		if unicode.Is(unicode.Latin, r) {
			latin++
		} else if unicode.IsLetter(r) {
			other++
		}
	}
	return other > latin
}

// TranslateSaid is the status line after part n (from 0) of parts opened; "" for the only one.
func TranslateSaid(n, parts int) string {
	if parts < 2 {
		return ""
	}
	if n+1 == parts {
		return Tf("Opened part %d of %d, the last", n+1, parts)
	}
	return Tf("Opened part %d of %d. Click again for the next", n+1, parts)
}
