package l10ndata

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Wording is the English format a shown interface text was made from, with its arguments, so
// the text can be said again in another language (a hidden Can it run item, 16 §2.14). Args
// are the shown arguments; Keys the ones that were a whole interface text, given as its
// English key (said again in turn), the rest names, paths and numbers as shown.
type Wording struct {
	Format string   `json:"format"`
	Args   []string `json:"args,omitempty"`
	Keys   []int    `json:"keys,omitempty"`
}

// Replayable: every verb of format is one a Wording can say again from its shown arguments
// (%s, %d, %v, %q, %w); a format with %.1f or %% is not.
func Replayable(format string) bool {
	// by hand rather than with verbRe: Tf asks for every text of Can it run
	for i := strings.IndexByte(format, '%'); i >= 0; {
		rest := format[i+1:]
		if strings.HasPrefix(rest, "[") {
			n := 1
			for n < len(rest) && rest[n] >= '0' && rest[n] <= '9' {
				n++
			}
			if n == 1 || n == len(rest) || rest[n] != ']' {
				return false
			}
			rest = rest[n+1:]
		}
		if rest == "" || strings.IndexByte("sdvqw", rest[0]) < 0 {
			return false
		}
		format = rest[1:]
		i = strings.IndexByte(format, '%')
	}
	return true
}

// verbRe is a format's verbs: %s, %d, %v, %q, %w, maybe with an explicit argument index.
var verbRe = regexp.MustCompile(`%(?:\[(\d+)\])?([sdvqw])`)

// wordingCandidate is one format as a language says it, compiled once it is tried.
type wordingCandidate struct {
	key, said string
	pieces    []string // said's text between verbs, for a quick test before the expression
	literal   int      // how much of said is not a verb: the more, the surer a match
	once      sync.Once
	re        *regexp.Regexp
	index     []int // the argument each group fills (0-based)
}

type wordingTable struct {
	exact      map[string]string // said → key, for a text with no arguments
	candidates []*wordingCandidate
}

var wordingTables sync.Map // lang → *wordingTable

func wordingTableOf(lang string) *wordingTable {
	if t, ok := wordingTables.Load(lang); ok {
		return t.(*wordingTable)
	}
	said := map[string]string{} // key → what lang says
	if lang == "en" {
		// English says the keys; every key is in the Chinese table (TestLocalesMatchChinese),
		// and a count of 1 takes its singular
		if load, ok := Locales["zh"]; ok {
			zh := load()
			for _, m := range []map[string]string{zh.Text, zh.ExtraText} {
				for k := range m {
					if !strings.HasPrefix(k, "@") {
						said[k] = k
					}
				}
			}
		}
	} else if load, ok := Locales[lang]; ok {
		lt := load()
		for _, m := range []map[string]string{lt.Text, lt.ExtraText} {
			for k, v := range m {
				if !strings.HasPrefix(k, "@") {
					said[k] = v
				}
			}
		}
	}
	t := &wordingTable{exact: map[string]string{}}
	keys := make([]string, 0, len(said))
	for k := range said {
		keys = append(keys, k)
	}
	sort.Strings(keys) // a tie goes the same way every time
	for _, k := range keys {
		v := said[k]
		if !verbRe.MatchString(v) {
			if _, ok := t.exact[v]; !ok {
				t.exact[v] = k
			}
			continue
		}
		forms := []string{v}
		if lang == "en" {
			if one := EnglishOne(k, v, ones(len(verbRe.FindAllString(v, -1)))); one != v {
				forms = append(forms, one)
			}
		}
		for _, f := range forms {
			c := &wordingCandidate{key: k, said: f, pieces: verbRe.Split(f, -1)}
			for _, p := range c.pieces {
				c.literal += len(p)
			}
			if c.literal >= 3 { // "%s: %s" and the like say nothing of their own
				t.candidates = append(t.candidates, c)
			}
		}
	}
	got, _ := wordingTables.LoadOrStore(lang, t)
	return got.(*wordingTable)
}

func ones(n int) []any {
	out := make([]any, n)
	for i := range out {
		out[i] = 1
	}
	return out
}

func (c *wordingCandidate) compile() {
	c.once.Do(func() {
		var b strings.Builder
		b.WriteString("^")
		last, next := 0, 0
		for _, m := range verbRe.FindAllStringSubmatchIndex(c.said, -1) {
			b.WriteString(regexp.QuoteMeta(c.said[last:m[0]]))
			i := next
			if m[2] >= 0 {
				n, _ := strconv.Atoi(c.said[m[2]:m[3]])
				i = n - 1
			}
			next = i + 1
			c.index = append(c.index, i)
			switch c.said[m[4]:m[5]] {
			case "d":
				b.WriteString(`(-?\d+)`)
			case "q":
				b.WriteString(`("(?:[^"\\]|\\.)*")`)
			default:
				b.WriteString(`(.+?)`)
			}
			last = m[1]
		}
		b.WriteString(regexp.QuoteMeta(c.said[last:]))
		b.WriteString("$")
		c.re = regexp.MustCompile("(?s)" + b.String())
	})
}

// mayMatch: text has the candidate's fixed parts in order, without the expression.
func (c *wordingCandidate) mayMatch(text string) bool {
	if !strings.HasPrefix(text, c.pieces[0]) || !strings.HasSuffix(text, c.pieces[len(c.pieces)-1]) {
		return false
	}
	rest := text[len(c.pieces[0]):]
	for _, p := range c.pieces[1 : len(c.pieces)-1] {
		i := strings.Index(rest, p)
		if i < 0 {
			return false
		}
		rest = rest[i+len(p):]
	}
	return true
}

// WordingOf finds the English format text was made from in lang (Tf(format, args...) or
// T(format)). ok is false when no format of lang makes it: the text is then kept as it was
// shown.
func WordingOf(lang, text string) (Wording, bool) {
	w, n := wordingOf(lang, text)
	return w, n > 0
}

// WordingIn is WordingOf for a text in one of langs, not known which: the format that
// explains most of the text wins ("Default %s" in English matches far more than it says).
func WordingIn(langs []string, text string) (Wording, bool) {
	var best Wording
	most := 0
	for _, l := range langs {
		if w, n := wordingOf(l, text); n > most {
			best, most = w, n
		}
	}
	return best, most > 0
}

// wordingOf is WordingOf with how much of text the format says itself (0: no format).
func wordingOf(lang, text string) (Wording, int) {
	if text == "" {
		return Wording{}, 0
	}
	t := wordingTableOf(lang)
	if k, ok := t.exact[text]; ok {
		return Wording{Format: k}, len(text)
	}
	var best *wordingCandidate
	var bestArgs []string
	var bestKeys []int
	for _, c := range t.candidates {
		if best != nil && c.literal <= best.literal || !c.mayMatch(text) {
			continue
		}
		c.compile()
		m := c.re.FindStringSubmatch(text)
		if m == nil {
			continue
		}
		n := 0
		for _, i := range c.index {
			n = max(n, i+1)
		}
		args := make([]string, n)
		var keys []int
		for g, i := range c.index {
			v := m[g+1]
			// a whole interface text inside: its English key, said again in turn (in English
			// a name such as "default" cannot be told from a key: kept as shown)
			if k, ok := t.exact[v]; ok && lang != "en" {
				v = k
				keys = append(keys, i)
			}
			args[i] = v
		}
		best, bestArgs, bestKeys = c, args, keys
	}
	if best == nil {
		return Wording{}, 0
	}
	return Wording{Format: best.key, Args: bestArgs, Keys: bestKeys}, best.literal
}

// FormatArgs are args for format: a %d argument as a number (so English takes its singular).
func FormatArgs(format string, args []string) []any {
	out := make([]any, len(args))
	for i, v := range args {
		out[i] = v
	}
	next := 0
	for _, m := range verbRe.FindAllStringSubmatch(format, -1) {
		i := next
		if m[1] != "" {
			n, _ := strconv.Atoi(m[1])
			i = n - 1
		}
		next = i + 1
		if m[2] == "d" && i >= 0 && i < len(out) {
			if n, err := strconv.Atoi(args[i]); err == nil {
				out[i] = n
			}
		}
	}
	return out
}

// English is w said in English, as the CLI says it.
func (w Wording) English() string {
	if len(w.Args) == 0 {
		return w.Format
	}
	args := FormatArgs(w.Format, w.Args)
	return fmt.Sprintf(EnglishOne(w.Format, w.Format, args), args...)
}
