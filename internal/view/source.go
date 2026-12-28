package view

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/l10ndata"
)

// Text kept in a record outlives the language it was written in: a background task's result,
// a failed item's reason and what it worked on are shown again after the player switched
// languages (16 §2.16; VM round 12-03 V2: Chinese and Korean results in the English window).
// Source finds the interface string and the arguments a text was made from in the current
// language, so the record keeps those and Render writes them in the language of the moment.
// A text that is no interface string (a path, Steam's or the system's own words) is kept as
// it is; parts joined with "; " are found one by one.

// sourceFormat is one string with arguments. Its expression is compiled when a text has all
// its fixed parts: compiled ahead, the thousands of them took 12 MB in every window that
// had run a task (18 §2).
type sourceFormat struct {
	key   string
	lits  []string // the fixed parts, before, between and after the arguments
	count []bool   // the arguments that are numbers
	re    *regexp.Regexp
	order []int // the argument each group fills (a translation may reorder them)
	fixed int   // its literal length: the longest match wins
}

type sourceTable struct {
	exact   map[string]string
	formats []sourceFormat
}

var (
	sourceMu     sync.Mutex
	sourceTables = map[string]*sourceTable{}
	verbRe       = regexp.MustCompile(`%(?:\[(\d+)\])?[sdvq]`)
)

// sourceFor builds (once per language) the reverse of the current language's table.
func sourceFor() *sourceTable {
	lang := Lang()
	sourceMu.Lock()
	defer sourceMu.Unlock()
	if t := sourceTables[lang]; t != nil {
		return t
	}
	t := &sourceTable{exact: map[string]string{}}
	keys := catalogKeys()
	for _, k := range keys {
		text := T(k)
		if strings.HasPrefix(k, "@") || text == "" {
			continue
		}
		if !verbRe.MatchString(k) {
			if _, ok := t.exact[text]; !ok {
				t.exact[text] = k
			}
			continue
		}
		for _, v := range countForms(lang, k, text) {
			if f, ok := formatFor(k, v); ok {
				t.formats = append(t.formats, f)
			}
		}
	}
	sort.SliceStable(t.formats, func(i, j int) bool { return t.formats[i].fixed > t.formats[j].fixed })
	sourceTables[lang] = t
	return t
}

// catalogKeys: every interface string (the Chinese table is the reference, 16 §9), sorted.
func catalogKeys() []string {
	zh := l10ndata.Locales["zh"]()
	keys := make([]string, 0, len(zh.Text)+len(zh.ExtraText))
	for k := range zh.Text {
		keys = append(keys, k)
	}
	for k := range zh.ExtraText {
		if _, ok := zh.Text[k]; !ok {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return keys
}

// countForms is text and, in English, the forms its counts of 1 take (l10ndata.EnglishOne:
// "Retry %d items" is also written "retry %d item"), each count alone and together.
func countForms(lang, key, text string) []string {
	forms := []string{text}
	rules := l10ndata.EnglishOneRules()[key]
	if lang != "en" || len(rules) == 0 {
		return forms
	}
	n := len(verbRe.FindAllString(text, -1))
	counts := map[int]bool{}
	for _, r := range rules {
		if r.A < n {
			counts[r.A] = true
		}
	}
	idx := make([]int, 0, len(counts))
	for a := range counts {
		idx = append(idx, a)
	}
	sort.Ints(idx)
	if len(idx) > 4 {
		idx = idx[:4]
	}
	seen := map[string]bool{text: true}
	for mask := 1; mask < 1<<len(idx); mask++ {
		args := make([]any, n)
		for i := range args {
			args[i] = 2
		}
		for b, a := range idx {
			if mask&(1<<b) != 0 {
				args[a] = 1
			}
		}
		if v := l10ndata.EnglishOne(key, text, args); !seen[v] {
			seen[v] = true
			forms = append(forms, v)
		}
	}
	return forms
}

func formatFor(key, text string) (sourceFormat, bool) {
	f := sourceFormat{key: key}
	last, next := 0, 0
	for _, m := range verbRe.FindAllStringSubmatchIndex(text, -1) {
		lit := text[last:m[0]]
		f.fixed += len(lit)
		f.lits = append(f.lits, lit)
		f.count = append(f.count, strings.HasSuffix(text[m[0]:m[1]], "d"))
		arg := next
		if m[2] >= 0 {
			n, _ := strconv.Atoi(text[m[2]:m[3]])
			arg = n - 1
		}
		next = arg + 1
		f.order = append(f.order, arg)
		last = m[1]
	}
	f.fixed += len(text) - last
	if last == 0 || f.fixed < 3 { // "%s" alone, "%s: %s": anything matches
		return f, false
	}
	f.lits = append(f.lits, text[last:])
	return f, true
}

// find is FindStringSubmatch of the format's expression. sourceMu is held.
func (f *sourceFormat) find(s string) []string {
	n := len(f.lits) - 1
	if !strings.HasPrefix(s, f.lits[0]) || !strings.HasSuffix(s, f.lits[n]) {
		return nil
	}
	for _, l := range f.lits[1:n] {
		if !strings.Contains(s, l) {
			return nil
		}
	}
	if f.re == nil {
		var b strings.Builder
		b.WriteString("^" + regexp.QuoteMeta(f.lits[0]))
		for i, l := range f.lits[1:] {
			if f.count[i] {
				b.WriteString(`(\d[\d,]*)`) // a count is a number: "retry 1 item" is no "Retry %d"
			} else {
				b.WriteString("(.+?)")
			}
			b.WriteString(regexp.QuoteMeta(l))
		}
		f.re = regexp.MustCompile(b.String() + "$")
	}
	return f.re.FindStringSubmatch(s)
}

// match is the format s was made from, and its arguments in the format's order; nil when none.
func (t *sourceTable) match(s string) (*sourceFormat, []string) {
	sourceMu.Lock()
	defer sourceMu.Unlock()
	for i := range t.formats {
		if m := t.formats[i].find(s); m != nil {
			return &t.formats[i], m[1:]
		}
	}
	return nil, nil
}

// Source is text as the interface strings it was made from (app.TaskText), or nil when it
// is not one, in whole or in its "; " parts.
func Source(s string) []app.TaskText {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	if m, ok := sourceOne(s); ok {
		return []app.TaskText{m}
	}
	sep := T("; ")
	if !strings.Contains(s, sep) {
		return nil
	}
	var out []app.TaskText
	found := false
	for _, part := range strings.Split(s, sep) {
		m, ok := sourceOne(part)
		if !ok {
			m = app.TaskText{Raw: part}
		}
		found = found || ok
		out = append(out, m)
	}
	if !found {
		return nil
	}
	return out
}

func sourceOne(s string) (app.TaskText, bool) {
	t := sourceFor()
	if k, ok := t.exact[s]; ok {
		return app.TaskText{Key: k}, true
	}
	if f, m := t.match(s); f != nil {
		args := make([]string, len(f.order))
		for i, a := range f.order {
			if a >= 0 && a < len(args) {
				args[a] = sourceArg(m[i])
			}
		}
		return app.TaskText{Key: f.key, Args: args}, true
	}
	return app.TaskText{}, false
}

// sourceArg: an argument that is itself a whole interface string ("1 Workshop item") is kept
// as its key; names, paths and numbers as they are.
func sourceArg(v string) string {
	if k, ok := sourceFor().exact[v]; ok && strings.Contains(k, " ") {
		return k
	}
	return v
}

// Render writes text kept by Source in the current language; raw is the text as it was
// written, for a record that has none or whose arguments do not fit their key (a record of
// an older version): never a %!d.
func Render(msgs []app.TaskText, raw string) string {
	if len(msgs) == 0 {
		return raw
	}
	parts := make([]string, len(msgs))
	for i, m := range msgs {
		switch {
		case m.Key == "":
			parts[i] = m.Raw
		case len(m.Args) == 0 && !verbRe.MatchString(m.Key):
			parts[i] = T(m.Key)
		default:
			ints := map[int]bool{}
			next := 0
			for _, v := range verbRe.FindAllStringSubmatch(m.Key, -1) {
				i := next
				if v[1] != "" {
					n, _ := strconv.Atoi(v[1])
					i = n - 1
				}
				next = i + 1
				ints[i] = strings.HasSuffix(v[0], "d")
			}
			args := make([]any, len(m.Args))
			for j, a := range m.Args {
				n, err := strconv.Atoi(strings.ReplaceAll(a, ",", ""))
				switch {
				case ints[j] && err != nil:
					return raw
				case ints[j]:
					args[j] = n
				case strings.Contains(a, " "):
					args[j] = T(a) // "1 Workshop item"
				default:
					args[j] = a
				}
			}
			parts[i] = Tf(m.Key, args...)
		}
		if i > 0 && m.Key != "" && !strings.HasPrefix(m.Key, "%") {
			parts[i] = Fragment(parts[i]) // mid-line after "; " (GitHub #78)
		}
	}
	return strings.Join(parts, T("; "))
}
