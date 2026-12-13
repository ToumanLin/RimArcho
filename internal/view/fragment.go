package view

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Fragment is interface text that continues a line after ": ", "; " or "(" (GitHub #78):
// labels start with a capital, so a joined second piece lowers its first letter. A first
// word that is a name keeps its capital: one with a capital after its first letter
// (RimWorld, DLLs), all capitals (XML, DLC), a file name (About.xml), a drive (D:\) or a
// name in fragmentNames. Text without
// case (Chinese, Japanese, Korean) is unchanged; Russian lowers like English.
func Fragment(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 || !unicode.IsUpper(r) || strings.HasPrefix(s[n:], ":") || keepsCapital(s) {
		return s
	}
	out := string(unicode.ToLower(r)) + s[n:]
	if said.on.Load() {
		if w, ok := saidAs(s); ok {
			said.mu.Lock()
			if said.m != nil {
				said.m[out] = w
			}
			said.mu.Unlock()
		}
	}
	return out
}

// clause is a sentence without its final period, to be followed by "; " (GitHub #78).
func clause(s string) string {
	return strings.TrimRight(s, ".\u3002") // and the full-width full stop
}

// fragmentNames are first words that keep their capital mid-line. Mod is here because
// Chinese and Japanese write it capitalised.
var fragmentNames = map[string]bool{
	"RimWorld": true, "RimArcho": true, "Archo": true, "Steam": true, "SteamCMD": true,
	"Workshop": true, "Core": true, "DLC": true, "Royalty": true, "Ideology": true,
	"Biotech": true, "Anomaly": true, "Odyssey": true, "Harmony": true, "Def": true,
	"Defs": true, "Mod": true, "Windows": true, "Linux": true, "macOS": true, "GitHub": true,
	"GitLab": true, "Player.log": true, "Discord": true, "Telegram": true, "I": true,
}

// keepsCapital reports whether the first word of s is a name (see Fragment).
func keepsCapital(s string) bool {
	w := s
	if i := strings.IndexFunc(w, func(r rune) bool {
		return unicode.IsSpace(r) || r == '\u00b7' || r == '\u2014' || strings.ContainsRune(",:;!?()[]/\"", r)
	}); i >= 0 {
		w = w[:i]
	}
	w = strings.TrimSuffix(strings.TrimSuffix(w, "'s"), "’s")
	w = strings.TrimRight(w, ".…")
	if fragmentNames[w] || strings.Contains(w, ".") {
		return true
	}
	letters, upper := 0, 0
	for i, r := range w {
		if !unicode.IsLetter(r) {
			continue
		}
		letters++
		if unicode.IsUpper(r) {
			upper++
			if i > 0 {
				return true // RimWorld, DLLs, XML
			}
		}
	}
	return letters > 1 && upper == letters
}
