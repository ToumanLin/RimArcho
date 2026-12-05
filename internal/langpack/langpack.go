// Package langpack recognises translation packs from what a Mod ships and declares
// (05 §5.8; measured in docs/research/2026-12-04_translation-pack-detection.md): whether a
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
	Links     []string // packageIds it declares loading after or requiring, or Workshop-required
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
	for _, n := range append(slices.Clip(m.Names), m.PackageID) {
		if NamesLanguage(n, lang) || ships && namesTranslation(n) {
			return Maybe
		}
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
	for _, t := range tokens(low) {
		if slices.Contains(w.tok, t) {
			return true
		}
	}
	return false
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
		return kana
	case lang == "russian":
		return uk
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
