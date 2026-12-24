package l10ndata

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// English counts (16 §9): an interface string with a count is written for many ("%d mods
// do not list %s"); english-one.json says what changes when the count is 1, so English reads
// "1 mod does not list 1.6" and not "1 mods do not list 1.6". Other languages have their own
// count formats (@plural). The window's Tf applies the same rules (api.js).

// OneRule: when argument A is 1, F right after its verb becomes T, and BF right before it
// becomes BT ("these %d" → "this %d").
type OneRule struct {
	A  int    `json:"a"`
	F  string `json:"f"`
	T  string `json:"t"`
	BF string `json:"bf,omitempty"`
	BT string `json:"bt,omitempty"`
}

//go:embed english-one.json
var englishOneJSON []byte

var englishOne = sync.OnceValue(func() map[string][]OneRule {
	m := map[string][]OneRule{}
	if err := json.Unmarshal(englishOneJSON, &m); err != nil {
		panic("english-one.json: " + err.Error())
	}
	return m
})

// EnglishOneRules are the rules by English key.
func EnglishOneRules() map[string][]OneRule { return englishOne() }

// EnglishOneJSON is the rules as the window reads them.
func EnglishOneJSON() string { return string(englishOneJSON) }

var countVerb = regexp.MustCompile(`%(?:\[\d+\])?[sdvq]`)

// EnglishOne is text, the English of key, with the rules of key applied for the arguments
// that are 1.
func EnglishOne(key, text string, args []any) string {
	rules := englishOne()[key]
	if len(rules) == 0 {
		return text
	}
	verbs := countVerb.FindAllStringIndex(strings.ReplaceAll(text, "%%", "\x00\x00"), -1)
	rules = append([]OneRule(nil), rules...)
	sort.Slice(rules, func(i, j int) bool { return rules[i].A > rules[j].A }) // from the end: positions stay
	for _, r := range rules {
		if r.A >= len(verbs) || r.A >= len(args) || !isOne(args[r.A]) {
			continue
		}
		start, end := verbs[r.A][0], verbs[r.A][1]
		if strings.HasPrefix(text[end:], r.F) {
			text = text[:end] + r.T + text[end+len(r.F):]
		}
		if r.BF != "" && strings.HasSuffix(text[:start], r.BF) {
			text = text[:start-len(r.BF)] + r.BT + text[start:]
		}
	}
	return text
}

// EnglishOneLine is EnglishOne for a finished English line that begins with its count: "1
// operations not simulated: …" as the command line prints a finding's stored claim.
func EnglishOneLine(s string) string {
	rest, ok := strings.CutPrefix(s, "1 ")
	if !ok {
		return s
	}
	key := "%d " + rest
	return strings.Replace(EnglishOne(key, key, []any{1}), "%d", "1", 1)
}

func isOne(v any) bool {
	switch n := v.(type) {
	case int:
		return n == 1
	case int64:
		return n == 1
	case int32:
		return n == 1
	case uint:
		return n == 1
	case uint64:
		return n == 1
	case string:
		return n == "1"
	}
	return false
}
