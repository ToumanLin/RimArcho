package xdoc

import (
	"encoding/xml"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

// parseQuick is Parse for the XML that Def and patch files are written in: elements with
// plain names, quoted attributes, text with the five entities and character references,
// comments, CDATA and one declaration at the start. A repeated check spent 44 % of its
// processor time in encoding/xml on files that had not changed (18 §2); this reads the same
// events in about a sixth of it. ok is false for anything else, every malformed file
// included: Parse then asks encoding/xml, which alone decides what is an error, and how it
// reads. For what it accepts, the events are encoding/xml's (FuzzParseQuick).
func parseQuick(b []byte) (evs []Event, ok bool) {
	src := string(b) // the texts of the events are parts of it; the document copies them
	if strings.IndexByte(src, '\r') >= 0 {
		// Windows line ends all at once: the lines stay as many
		if src = strings.ReplaceAll(src, "\r\n", "\n"); strings.IndexByte(src, '\r') >= 0 {
			return nil, false
		}
	}
	in := internPool.Get().(*internTable)
	defer internPool.Put(in)
	// a tag is at most two events (an empty element) and a text before it
	q := quickReader{src: src, line: 1, in: in, evs: make([]Event, 0, strings.Count(src, "<")*3/2+4)}
	if strings.HasPrefix(src, "<?xml ") {
		end := strings.Index(src, "?>")
		if end < 0 || !plainDeclaration(src[:end]) {
			return nil, false
		}
		q.pass(end + 2)
	}
	for q.i < len(src) {
		switch {
		case src[q.i] != '<':
			ok = q.chars()
		case strings.HasPrefix(src[q.i:], "</"):
			ok = q.endTag()
		case strings.HasPrefix(src[q.i:], "<!--"):
			ok = q.comment()
		case strings.HasPrefix(src[q.i:], cdataStart):
			ok = q.cdata()
		default:
			ok = q.startTag() // refuses a DOCTYPE and what else is no name
		}
		if !ok {
			return nil, false
		}
	}
	return q.evs, len(q.stack) == 0
}

const cdataStart = "<![CDATA["

// quickReader is parseQuick's place in the file. Its methods read one token each, from its
// first byte, and answer false for what parseQuick leaves to encoding/xml.
type quickReader struct {
	src  string
	i    int
	line int32 // of src[i]
	in   *internTable

	evs      []Event
	stack    []string // open elements
	text     string   // read since the last tag; a comment does not end it
	textLine int32
}

// pass moves n bytes on.
func (q *quickReader) pass(n int) {
	q.line += int32(strings.Count(q.src[q.i:q.i+n], "\n"))
	q.i += n
}

// space moves past white space and is the byte after it: 0 at the end.
func (q *quickReader) space() byte {
	for ; q.i < len(q.src); q.i++ {
		switch c := q.src[q.i]; c {
		case '\n':
			q.line++
		case ' ', '\t':
		default:
			return c
		}
	}
	return 0
}

// add is a piece of text that starts here.
func (q *quickReader) add(s string) {
	if q.text == "" {
		q.text, q.textLine = s, q.line
	} else {
		q.text += s
	}
}

// flush ends the text: a tag follows.
func (q *quickReader) flush() {
	if q.text != "" && !blank(q.text) {
		q.evs = append(q.evs, Event{Kind: EvText, Text: q.text, Line: q.textLine})
	}
	q.text = ""
}

func (q *quickReader) chars() bool {
	n := strings.IndexByte(q.src[q.i:], '<')
	if n < 0 {
		n = len(q.src) - q.i
	}
	s, good := plainText(q.src[q.i:q.i+n], true)
	if !good || len(q.stack) == 0 && !blank(s) {
		return false
	}
	if len(q.stack) > 0 {
		q.add(s)
	}
	q.pass(n)
	return true
}

func (q *quickReader) comment() bool {
	const start = "<!--"
	rest := q.src[q.i+len(start):]
	end := strings.Index(rest, "--")
	if end < 0 || !strings.HasPrefix(rest[end:], "-->") {
		return false
	}
	q.pass(len(start) + end + len("-->"))
	return true
}

func (q *quickReader) cdata() bool {
	rest := q.src[q.i+len(cdataStart):]
	end := strings.Index(rest, "]]>")
	if end <= 0 || len(q.stack) == 0 {
		return false
	}
	s, good := plainText(rest[:end], false)
	if !good {
		return false
	}
	q.add(s)
	q.pass(len(cdataStart) + end + len("]]>"))
	return true
}

func (q *quickReader) endTag() bool {
	q.i += len("</")
	n := nameEnd(q.src, q.i)
	if len(q.stack) == 0 || q.src[q.i:n] != q.stack[len(q.stack)-1] {
		return false
	}
	q.stack = q.stack[:len(q.stack)-1]
	if q.i = n; q.space() != '>' {
		return false
	}
	q.i++
	q.flush()
	q.evs = append(q.evs, Event{Kind: EvEnd})
	return true
}

func (q *quickReader) startTag() bool {
	ev := Event{Kind: EvStart, Line: q.line}
	q.i++
	n := nameEnd(q.src, q.i)
	if n == q.i {
		return false
	}
	ev.Name = q.in.str(q.src[q.i:n])
	q.i = n
	c := q.space()
	for ; c != '>' && c != '/'; c = q.space() {
		at, good := q.attr()
		if !good {
			return false
		}
		ev.Attrs = append(ev.Attrs, at)
	}
	q.i++
	if c == '/' && (q.i == len(q.src) || q.src[q.i] != '>') {
		return false
	}
	q.flush()
	q.evs = append(q.evs, ev)
	if c == '/' {
		q.i++
		q.evs = append(q.evs, Event{Kind: EvEnd})
	} else {
		q.stack = append(q.stack, ev.Name)
	}
	return true
}

func (q *quickReader) attr() (at xml.Attr, good bool) {
	n := nameEnd(q.src, q.i)
	name := q.src[q.i:n]
	q.i = n
	if name == "" || name == "xmlns" || q.space() != '=' {
		return at, false
	}
	q.i++
	quote := q.space()
	if quote != '"' && quote != '\'' {
		return at, false
	}
	q.i++
	end := strings.IndexByte(q.src[q.i:], quote)
	if end < 0 {
		return at, false
	}
	raw := q.src[q.i : q.i+end]
	v, good := plainText(raw, true)
	if !good || strings.IndexByte(raw, '<') >= 0 {
		return at, false
	}
	q.pass(end + 1)
	return xml.Attr{Name: xml.Name{Local: q.in.str(name)}, Value: q.in.str(v)}, true
}

// plainDeclaration: version 1.0 and nothing that needs a closer look. encoding/xml looks at
// the version alone, as the bytes are UTF-8 by then whatever the encoding says.
func plainDeclaration(s string) bool {
	return strings.Contains(s, ` version="1.0"`) && strings.Count(s, "version") == 1
}

// nameEnd is where the plain name starting at i ends: i when there is none, and when it is
// one encoding/xml looks at more closely (a prefix, a letter outside ASCII).
func nameEnd(s string, i int) int {
	n := i
	for n < len(s) {
		c := s[n]
		if c|0x20 >= 'a' && c|0x20 <= 'z' || c == '_' || n > i && (c >= '0' && c <= '9' || c == '.' || c == '-') {
			n++
			continue
		}
		if c == ':' || c >= utf8.RuneSelf {
			return i
		}
		break
	}
	return n
}

// blank is strings.TrimSpace(s) == "" with a quick answer for indentation and for text.
func blank(s string) bool {
	for i := range len(s) {
		switch c := s[i]; {
		case c == ' ' || c >= '\t' && c <= '\r':
		case c < utf8.RuneSelf:
			return false
		default:
			return strings.TrimSpace(s[i:]) == ""
		}
	}
	return true
}

// plainText is a text or attribute value as encoding/xml reads it: entities replaced (not
// in CDATA). good is false for what it refuses. s holds no \r.
func plainText(s string, entities bool) (_ string, good bool) {
	amp, wide, bracket := false, false, false
	for i := range len(s) {
		c := s[i]
		if c >= 0x20 && c < utf8.RuneSelf {
			amp = amp || c == '&'
			bracket = bracket || c == ']'
			continue
		}
		switch {
		case c >= utf8.RuneSelf:
			wide = true
		case c != '\n' && c != '\t':
			return "", false
		}
	}
	if wide {
		if !utf8.ValidString(s) || strings.Contains(s, "\uFFFE") || strings.Contains(s, "\uFFFF") {
			return "", false
		}
	}
	if bracket && entities && strings.Contains(s, "]]>") {
		return "", false
	}
	if amp && entities {
		return unescape(s)
	}
	return s, true
}

// unescape replaces the predefined entities and the character references.
func unescape(s string) (string, bool) {
	var b strings.Builder
	b.Grow(len(s))
	for {
		i := strings.IndexByte(s, '&')
		if i < 0 {
			b.WriteString(s)
			return b.String(), true
		}
		b.WriteString(s[:i])
		s = s[i+1:]
		end := strings.IndexByte(s, ';')
		if end < 0 {
			return "", false
		}
		switch e := s[:end]; e {
		case "lt":
			b.WriteByte('<')
		case "gt":
			b.WriteByte('>')
		case "amp":
			b.WriteByte('&')
		case "apos":
			b.WriteByte('\'')
		case "quot":
			b.WriteByte('"')
		default:
			num, ok := strings.CutPrefix(e, "#")
			if !ok {
				return "", false
			}
			base := 10
			if hex, ok := strings.CutPrefix(num, "x"); ok {
				num, base = hex, 16
			}
			n, err := strconv.ParseUint(num, base, 32)
			// only what is surely a character; the rest is encoding/xml's to judge
			if err != nil || n < 0x20 && n != '\t' && n != '\n' && n != '\r' || n >= 0xD800 && n < 0xE000 || n == 0xFFFE || n == 0xFFFF || n > utf8.MaxRune {
				return "", false
			}
			b.WriteRune(rune(n))
		}
		s = s[end+1:]
	}
}

// internTable keeps names and short attribute values between files: a few hundred of them
// make up most of a list's millions. The strings are copies, so none keeps a file alive.
type internTable struct{ m map[string]string }

const (
	internMax = 8192 // strings a table holds before it starts over
	internLen = 48   // longer values are seldom repeated
)

var internPool = sync.Pool{New: func() any { return &internTable{m: map[string]string{}} }}

func (t *internTable) str(s string) string {
	if len(s) > internLen {
		return strings.Clone(s)
	}
	if c, ok := t.m[s]; ok {
		return c
	}
	if len(t.m) >= internMax {
		clear(t.m)
	}
	c := strings.Clone(s)
	t.m[c] = c
	return c
}
