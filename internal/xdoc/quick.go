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
	evs = make([]Event, 0, strings.Count(src, "<")*3/2+4)
	var stack []string
	var text string // read since the last tag; a comment does not end it
	var textLine, line int32 = 0, 1
	i := 0
	if strings.HasPrefix(src, "<?xml ") {
		end := strings.Index(src, "?>")
		if end < 0 || !plainDeclaration(src[:end]) {
			return nil, false
		}
		line += int32(strings.Count(src[:end], "\n"))
		i = end + 2
	}
	flush := func() {
		if text != "" && !blank(text) {
			evs = append(evs, Event{Kind: EvText, Text: text, Line: textLine})
		}
		text = ""
	}
	for i < len(src) {
		at := line // where this token starts
		if src[i] != '<' {
			end := strings.IndexByte(src[i:], '<')
			if end < 0 {
				end = len(src)
			} else {
				end += i
			}
			s, good := plainText(src[i:end], true)
			if !good || len(stack) == 0 && !blank(s) {
				return nil, false
			}
			line += int32(strings.Count(src[i:end], "\n"))
			i = end
			if len(stack) > 0 {
				if text == "" {
					text, textLine = s, at
				} else {
					text += s
				}
			}
			continue
		}
		i++
		if i == len(src) {
			return nil, false
		}
		switch src[i] {
		case '/':
			n := nameEnd(src, i+1)
			if len(stack) == 0 || src[i+1:n] != stack[len(stack)-1] {
				return nil, false
			}
			stack = stack[:len(stack)-1]
			i = skipSpace(src, n, &line)
			if i == len(src) || src[i] != '>' {
				return nil, false
			}
			i++
			flush()
			evs = append(evs, Event{Kind: EvEnd})
		case '!':
			rest := src[i:]
			switch {
			case strings.HasPrefix(rest, "!--"):
				end := strings.Index(rest[3:], "--")
				if end < 0 || !strings.HasPrefix(rest[3+end:], "-->") {
					return nil, false
				}
				end += 6
				line += int32(strings.Count(rest[:end], "\n"))
				i += end
			case strings.HasPrefix(rest, "![CDATA["):
				end := strings.Index(rest, "]]>")
				if end <= len("![CDATA[") || len(stack) == 0 {
					return nil, false
				}
				s, good := plainText(rest[len("![CDATA["):end], false)
				if !good {
					return nil, false
				}
				line += int32(strings.Count(rest[:end], "\n"))
				i += end + 3
				if text == "" {
					text, textLine = s, at
				} else {
					text += s
				}
			default:
				return nil, false // a DOCTYPE
			}
		default:
			n := nameEnd(src, i)
			if n == i {
				return nil, false
			}
			ev := Event{Kind: EvStart, Name: in.str(src[i:n]), Line: at}
			i = n
			empty := false
			for {
				i = skipSpace(src, i, &line)
				if i == len(src) {
					return nil, false
				}
				if src[i] == '>' {
					i++
					break
				}
				if src[i] == '/' {
					if i++; i == len(src) || src[i] != '>' {
						return nil, false
					}
					i++
					empty = true
					break
				}
				n := nameEnd(src, i)
				if n == i {
					return nil, false
				}
				name := src[i:n]
				i = skipSpace(src, n, &line)
				if i == len(src) || src[i] != '=' || name == "xmlns" {
					return nil, false
				}
				i = skipSpace(src, i+1, &line)
				if i == len(src) || src[i] != '"' && src[i] != '\'' {
					return nil, false
				}
				end := strings.IndexByte(src[i+1:], src[i])
				if end < 0 {
					return nil, false
				}
				raw := src[i+1 : i+1+end]
				v, good := plainText(raw, true)
				if !good || strings.IndexByte(raw, '<') >= 0 {
					return nil, false
				}
				line += int32(strings.Count(raw, "\n"))
				i += end + 2
				ev.Attrs = append(ev.Attrs, xml.Attr{Name: xml.Name{Local: in.str(name)}, Value: in.str(v)})
			}
			flush()
			evs = append(evs, ev)
			if empty {
				evs = append(evs, Event{Kind: EvEnd})
			} else {
				stack = append(stack, ev.Name)
			}
		}
	}
	return evs, len(stack) == 0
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

func skipSpace(s string, i int, line *int32) int {
	for ; i < len(s); i++ {
		switch s[i] {
		case '\n':
			*line++
		case ' ', '\t':
		default:
			return i
		}
	}
	return i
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
