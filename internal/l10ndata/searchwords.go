package l10ndata

import (
	"embed"
	"strings"
	"sync"
)

// The other words a player may search a page, section or setting by (16 §3.5): one file per
// language, a line per place, "key: word, word". The keys: a page's id, "page#section", "settings/<setting or group>" (view/places.go).
//
//go:embed locale/*/search.txt
var searchFiles embed.FS

var searchWords sync.Map // language → map[string][]string

// SearchWords is a language's words by place key; none for a language without the file.
func SearchWords(lang string) map[string][]string {
	if m, ok := searchWords.Load(lang); ok {
		return m.(map[string][]string)
	}
	out := map[string][]string{}
	b, _ := searchFiles.ReadFile("locale/" + lang + "/search.txt")
	for _, line := range strings.Split(string(b), "\n") {
		key, words, ok := strings.Cut(strings.TrimSpace(line), ": ")
		if !ok {
			continue
		}
		for _, w := range strings.Split(words, ",") {
			out[key] = append(out[key], strings.TrimSpace(w))
		}
	}
	searchWords.Store(lang, out)
	return out
}
