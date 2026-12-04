package app

import (
	"regexp"
	"strconv"
	"strings"
)

// markdownBBCode turns the Markdown of a release or a changelog file into the BBCode the
// windows render (16 §4.3 item 5): headings, lists, bold, italics and links; images,
// HTML tags and code fences' markers are left out, and every other "[" is text.
func markdownBBCode(md string) string {
	md = strings.ReplaceAll(htmlTag.ReplaceAllString(strings.ReplaceAll(md, "\r\n", "\n"), ""), keptMark, "")
	var b strings.Builder
	inList := false
	endList := func() {
		if inList {
			b.WriteString("[/list]\n")
			inList = false
		}
	}
	for _, l := range strings.Split(md, "\n") {
		t := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(t, "```") || setextRule.MatchString(t) && !strings.HasPrefix(t, "-") || t == "***" || t == "___":
			continue
		case t == "":
			endList()
			b.WriteByte('\n')
		case mdHeading.MatchString(l):
			endList()
			b.WriteString("[b]" + mdInline(mdHeading.FindStringSubmatch(l)[1]) + "[/b]\n")
		case mdItem.MatchString(l):
			if !inList {
				b.WriteString("[list]\n")
				inList = true
			}
			b.WriteString("[*]" + mdInline(mdItem.ReplaceAllString(l, "")) + "\n")
		default:
			if inList && (strings.HasPrefix(l, "  ") || strings.HasPrefix(l, "\t")) {
				b.WriteString(" " + mdInline(t) + "\n") // an item's next line
				continue
			}
			endList()
			b.WriteString(mdInline(t) + "\n")
		}
	}
	endList()
	return strings.TrimSpace(multiBlank.ReplaceAllString(b.String(), "\n\n"))
}

// keptMark brackets a span mdInline set aside (a private-use character, never in text).
const keptMark = ""

var (
	htmlTag    = regexp.MustCompile(`(?i)</?(br|p|div|span|img|a|sup|sub|details|summary|kbd|b|i|em|strong|code|pre|ul|ol|li|h[1-6])\b[^>]*>`)
	mdItem     = regexp.MustCompile(`^\s*([-*+]|\d+[.)])\s+`)
	multiBlank = regexp.MustCompile(`\n{3,}`)
	mdCode     = regexp.MustCompile("`[^`]+`")
	keptRef    = regexp.MustCompile(keptMark + `[0-9]+` + keptMark)
	mdImage    = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)
	mdLink     = regexp.MustCompile(`\[([^\]]+)\]\((https?://[^)\s\[\]]+)\)`)
	mdBold     = regexp.MustCompile(`\*\*([^*]+)\*\*|__([^_]+)__`)
	mdItalic   = regexp.MustCompile(`(^|[\s(])[*_]([^*_\s][^*_]*?)[*_]([\s).,;:!?]|$)`)
)

// mdInline converts one line's spans. Code spans and links are set aside first, so that
// no emphasis applies inside them; every other "[" is text.
func mdInline(s string) string {
	s = mdImage.ReplaceAllString(s, "")
	var kept []string
	keep := func(v string) string {
		kept = append(kept, v)
		return keptMark + strconv.Itoa(len(kept)-1) + keptMark
	}
	esc := func(v string) string { return strings.ReplaceAll(v, "[", "[noparse][[/noparse]") }
	s = mdCode.ReplaceAllStringFunc(s, func(m string) string { return keep(esc(strings.Trim(m, "`"))) })
	s = mdLink.ReplaceAllStringFunc(s, func(m string) string {
		x := mdLink.FindStringSubmatch(m)
		return keep("[url=" + x[2] + "]" + esc(x[1]) + "[/url]")
	})
	s = esc(s)
	s = mdBold.ReplaceAllStringFunc(s, func(m string) string {
		x := mdBold.FindStringSubmatch(m)
		return "[b]" + x[1] + x[2] + "[/b]"
	})
	s = mdItalic.ReplaceAllString(s, "$1[i]$2[/i]$3")
	return keptRef.ReplaceAllStringFunc(s, func(m string) string {
		i, _ := strconv.Atoi(strings.Trim(m, keptMark))
		return kept[i]
	})
}
