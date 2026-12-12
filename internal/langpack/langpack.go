// Package langpack recognises translation packs from what a Mod ships and declares
// (05 §5.8; measured 2026-12-04 on 301 hand-labelled real Mods: the Sure tier about 2% wrong
// and 96% of packs found): whether a
// Mod is a translation pack for a language, and which installed Mods it translates. It reads
// no files: the caller gives each Mod's names, the language folders and content kinds of its
// loaded folders, and its links.
package langpack

import (
	"slices"
	"strings"
	"unicode"
)

// Tier says how sure the rules are that a Mod is a translation pack for a language.
type Tier int

const (
	// None: not a pack for this language.
	None Tier = iota
	// Maybe: a language keyword in its name, a link, but Defs or a DLL too: right about
	// half the time, so the player decides (never acted on alone).
	Maybe
	// Sure: the language's folder in a loaded folder, no Defs, no DLL, and a link.
	Sure
)

func (t Tier) String() string {
	switch t {
	case Sure:
		return "sure"
	case Maybe:
		return "maybe"
	}
	return "none"
}

// Mod is what the rules read about one Mod.
type Mod struct {
	PackageID string   // lower case, no _steam
	Names     []string // About name, Workshop title
	Langs     []string // language keys (Key) of the Languages folders in its loaded folders
	Defs, DLL bool     // Defs XML or an assembly in its loaded folders
	Links     []string // packageIds it declares loading after, requiring or loading before, or Workshop-required
	// Cond are the packageIds named by the LoadFolders conditions of its loaded folders that
	// hold a language: a pack translating many Mods keeps each in a folder loaded only with
	// that Mod. They are among Links too.
	Cond []string
}

// Key is a language folder's key: its ASCII letters before any "(" or non-ASCII letter, lower
// case, so "ChineseSimplified (<native name>)", "ChineseSimplified" and "Chinese_Simplified"
// are one language, as the game's folderName and legacyFolderName are.
func Key(folder string) string {
	var b strings.Builder
	for _, r := range folder {
		if r == '(' || r > unicode.MaxASCII {
			break
		}
		if 'A' <= r && r <= 'Z' {
			r += 'a' - 'A'
		}
		if 'a' <= r && r <= 'z' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return strings.ToLower(strings.TrimSpace(folder))
	}
	return b.String()
}

// Ignored links name no Mod a pack translates: the game and its DLC. Frameworks stay: a pack
// for HugsLib links only HugsLib.
func Ignored(pkg string) bool { return strings.HasPrefix(pkg, "ludeon.rimworld") }

// Links are m's links that may name a translated Mod: lower case, without _steam, each once.
func Links(m Mod) []string {
	var out []string
	for _, p := range m.Links {
		p = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(p)), "_steam")
		if p == "" || p == m.PackageID || Ignored(p) || slices.Contains(out, p) {
			continue
		}
		out = append(out, p)
	}
	return out
}

// Classify is m's tier for the language with key lang (05 §5.8, study §7.1):
//
//	sure   Languages/<lang> in a loaded folder, no Defs, no DLL, and a link
//	maybe  a keyword for lang in a name (or a translation word and Languages/<lang>), a link,
//	       and Defs or a DLL; a name in another language's script rules it out
func Classify(m Mod, lang string) Tier {
	if len(Links(m)) == 0 {
		return None
	}
	ships := slices.Contains(m.Langs, lang)
	if lang == English {
		return classifyEnglish(m, ships)
	}
	if ships && !m.Defs && !m.DLL {
		return Sure
	}
	if !m.Defs && !m.DLL {
		return None
	}
	for _, n := range m.Names {
		if Contradicts(n, lang) {
			return None
		}
	}
	for _, n := range append(slices.Clip(m.Names), pkgWords(m.PackageID)) {
		if NamesLanguage(n, lang) || ships && namesTranslation(n) {
			return Maybe
		}
	}
	return None
}

// pkgWords is the part of a packageId that may name a language: all but its first segment,
// the author's namespace ("jp.adjacentlight" is an author called jp, not a Japanese pack;
// study §7.3). A packageId of one segment is kept whole.
func pkgWords(pkg string) string {
	if _, rest, ok := strings.Cut(pkg, "."); ok {
		return rest
	}
	return pkg
}

// English is the language key of English.
const English = "english"

// classifyEnglish: almost every Mod ships Languages/English (Defs are written in English),
// so the folder alone says nothing. A pack for an English player must also say so in a name
// (About name or packageId): a word for English, and no marker of another language's
// translation (study §9).
func classifyEnglish(m Mod, ships bool) Tier {
	for _, n := range m.Names {
		if Contradicts(n, English) {
			return None
		}
	}
	named := false
	for _, n := range append(slices.Clip(m.Names), pkgWords(m.PackageID)) {
		named = named || NamesLanguage(n, English)
	}
	switch {
	case !named:
		return None
	case ships && !m.Defs && !m.DLL:
		return Sure
	case m.Defs || m.DLL:
		return Maybe
	}
	return None
}

// NamesLanguage reports whether a Mod name carries a word for the language (study §3.1).
func NamesLanguage(name, lang string) bool {
	w, ok := words[lang]
	if !ok || Contradicts(name, lang) {
		return false
	}
	low := strings.ToLower(name)
	for _, s := range w.sub {
		if strings.Contains(low, s) {
			return true
		}
	}
	toks := tokens(low)
	for _, t := range toks {
		if slices.Contains(w.tok, t) {
			return true
		}
	}
	// "EN" says English only when the name names no other language: "en Español" is
	// Spanish for "in Spanish"
	if lang == English && slices.Contains(toks, "en") {
		for k := range words {
			if k != English && NamesLanguage(name, k) {
				return false
			}
		}
		return true
	}
	return false
}

// Without is name without the words other also has (case-insensitive): a language word in
// a Mod family's tag ("[KR] Star Wars", "Korean cuisine") is in the original's name too, so
// it says nothing about the pack's language.
func Without(name, other string) string {
	drop := map[string]bool{}
	for _, t := range tokens(strings.ToLower(other)) {
		drop[t] = true
	}
	var b strings.Builder
	low := strings.ToLower(name)
	for _, t := range strings.FieldsFunc(low, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if !drop[t] {
			b.WriteString(t)
			b.WriteByte(' ')
		}
	}
	return b.String()
}

// Contradicts reports whether a name is written for another language than lang: kana is
// Japanese, Hangul Korean, Ukrainian letters Ukrainian (a Japanese title is a mismatch for
// Chinese and a match for Japanese, study §6.1).
func Contradicts(name, lang string) bool {
	kana, hangul, uk := false, false, false
	for _, r := range name {
		switch {
		case r >= 0x3040 && r <= 0x30ff:
			kana = true
		case r >= 0xac00 && r <= 0xd7af || r >= 0x1100 && r <= 0x11ff:
			hangul = true
		case r == 0x0456 || r == 0x0457 || r == 0x0454 || r == 0x0491:
			uk = true
		}
	}
	low := strings.ToLower(name)
	switch {
	case strings.HasPrefix(lang, "chinese"):
		return kana || hangul || containsAny(low, words["japanese"].sub)
	case lang == "japanese":
		return hangul || containsAny(low, chineseOnly)
	case lang == "korean":
		return kana || containsAny(low, chineseOnly)
	case lang == "russian":
		return uk
	case lang == English:
		return containsAny(low, nativeMarks)
	}
	return false
}

func containsAny(s string, subs []string) bool {
	for _, x := range subs {
		if strings.Contains(s, x) {
			return true
		}
	}
	return false
}

// namesTranslation: a word for "translation" in some language, without saying which.
// NamesTranslation reports whether a name says translation: a translation word in any
// language, or a native marker such as a localisation suffix.
func NamesTranslation(name string) bool { return namesTranslation(name) }

func namesTranslation(name string) bool {
	low := strings.ToLower(name)
	if containsAny(low, translationSub) {
		return true
	}
	for _, t := range tokens(low) {
		if slices.Contains(translationTok, t) {
			return true
		}
	}
	return false
}

// tokens splits a lower-case name at everything but letters and digits.
func tokens(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// Languages are the language keys langpack has words for, sorted.
func Languages() []string {
	out := make([]string, 0, len(words))
	for k := range words {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// TitleNamesPack reports whether a Workshop title names a translation pack for lang (the
// translation map, study §6): a word for the language and none of another's script. For
// English the title must also say translation (a word, or the Workshop's Translation tag):
// "English" alone is in many titles that are not packs.
func TitleNamesPack(title string, tagged bool, lang string) bool {
	if !NamesLanguage(title, lang) {
		return false
	}
	if lang == English {
		// a word for English on its own ("English", "Eng", or a native word); "EN" only with a
		// translation word or the tag
		return tagged || namesTranslation(title) || strongEnglish(title)
	}
	return true
}

// strongEnglish: the name carries an English word other than "EN".
func strongEnglish(name string) bool {
	low := strings.ToLower(name)
	if containsAny(low, words[English].sub) {
		return true
	}
	return slices.ContainsFunc(tokens(low), func(t string) bool { return slices.Contains(words[English].tok, t) })
}

// SearchWord is the word added to a Mod's name in a Workshop search for its packs: the
// language's English name ("chinese", "japanese").
func SearchWord(lang string) string {
	if w := words[lang]; len(w.tok) > 0 {
		return w.tok[0]
	}
	return lang
}

// ForeignScript reports whether a name is written mostly in a script other than Latin (Han,
// kana, Hangul, Cyrillic). Too weak to say a Mod is not in English (right about half the
// time, study §9), it only lets the title search run for an English player (05 §5.8).
func ForeignScript(name string) bool {
	latin, other := 0, 0
	for _, r := range stripBrackets(name) {
		switch {
		case r < 0x250 && unicode.IsLetter(r):
			latin++
		case unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Cyrillic):
			other++
		}
	}
	return other > 0 && other*4 >= latin+2
}
