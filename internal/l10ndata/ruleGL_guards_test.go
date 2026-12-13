package l10ndata

import (
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The glossary's interface words (docs/glossary.md, 16 §7.2), checked over the locale tables.
// Non-ASCII words are written as escapes: TestSourceLanguage keeps CJK out of Go source.

// ruleGLText is every non-@ text of a language: Text and ExtraText together.
func ruleGLText(lang string) map[string]string {
	lt := Locales[lang]()
	out := map[string]string{}
	for _, m := range []map[string]string{lt.Text, lt.ExtraText} {
		for k, v := range m {
			if !strings.HasPrefix(k, "@") {
				out[k] = v
			}
		}
	}
	return out
}

func ruleGLSortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// TestRuleGLFixedUIForms: glossary, every language: the interface's fixed names (the table
// below holds each language's word). Game Config (as a label: Game config) has one fixed form per language and its
// page explains it as game version + Mod options; installed games are "Game versions"; the
// two scan verbs are rescan and check again (zh-TW: zh's words in Traditional script); the lock library is the backup library and a
// locked version a backup version; pin and unpin are backup this version / stop using this
// backup; zh follows a collection with the word for "keep up with"; the editor area says
// Disabled; Mod options use the game's own window name; the page names are Mod library,
// Diagnostics (one fixed name per language, decision 2026-12-13, #78) and Start.
func TestRuleGLFixedUIForms(t *testing.T) {
	want := []struct {
		key  string
		lang map[string]string
	}{
		{"Game Config", map[string]string{"zh": "\u6e38\u620f\u914d\u7f6e", "zh-TW": "\u904a\u6232\u914d\u7f6e", "ja": "\u30b2\u30fc\u30e0\u69cb\u6210", "ko": "\uac8c\uc784 \uad6c\uc131", "ru": "\u041a\u043e\u043d\u0444\u0438\u0433\u0443\u0440\u0430\u0446\u0438\u044f \u0438\u0433\u0440\u044b"}},
		{"Game config", map[string]string{"zh": "\u6e38\u620f\u914d\u7f6e", "zh-TW": "\u904a\u6232\u914d\u7f6e", "ja": "\u30b2\u30fc\u30e0\u69cb\u6210", "ko": "\uac8c\uc784 \uad6c\uc131", "ru": "\u041a\u043e\u043d\u0444\u0438\u0433\u0443\u0440\u0430\u0446\u0438\u044f \u0438\u0433\u0440\u044b"}},
		{"Game Configs", map[string]string{"zh": "\u6e38\u620f\u914d\u7f6e", "zh-TW": "\u904a\u6232\u914d\u7f6e", "ja": "\u30b2\u30fc\u30e0\u69cb\u6210", "ko": "\uac8c\uc784 \uad6c\uc131", "ru": "\u041a\u043e\u043d\u0444\u0438\u0433\u0443\u0440\u0430\u0446\u0438\u0438 \u0438\u0433\u0440\u044b"}},
		{"Game configs", map[string]string{"zh": "\u6e38\u620f\u914d\u7f6e", "zh-TW": "\u904a\u6232\u914d\u7f6e", "ja": "\u30b2\u30fc\u30e0\u69cb\u6210", "ko": "\uac8c\uc784 \uad6c\uc131", "ru": "\u041a\u043e\u043d\u0444\u0438\u0433\u0443\u0440\u0430\u0446\u0438\u0438 \u0438\u0433\u0440\u044b"}},
		{"game versions on this computer", map[string]string{"zh": "\u672c\u673a\u7684\u6e38\u620f\u7248\u672c", "zh-TW": "\u672c\u6a5f\u7684\u904a\u6232\u7248\u672c", "ja": "\u3053\u306ePC\u306e\u30b2\u30fc\u30e0\u30d0\u30fc\u30b8\u30e7\u30f3"}},
		{"Rescan", map[string]string{"zh": "\u91cd\u65b0\u626b\u63cf", "zh-TW": "\u91cd\u65b0\u6383\u63cf"}},
		{"Check again", map[string]string{"zh": "\u91cd\u65b0\u68c0\u67e5", "zh-TW": "\u91cd\u65b0\u6aa2\u67e5"}},
		{"backup library", map[string]string{"zh": "\u5907\u4efd\u5e93", "zh-TW": "\u5099\u4efd\u5eab", "ja": "\u30d0\u30c3\u30af\u30a2\u30c3\u30d7\u30e9\u30a4\u30d6\u30e9\u30ea", "ko": "\ubc31\uc5c5 \ub77c\uc774\ube0c\ub7ec\ub9ac", "ru": "\u0431\u0438\u0431\u043b\u0438\u043e\u0442\u0435\u043a\u0430 \u0440\u0435\u0437\u0435\u0440\u0432\u043d\u044b\u0445 \u0432\u0435\u0440\u0441\u0438\u0439"}},
		{"backup version", map[string]string{"zh": "\u5907\u4efd\u7248\u672c", "zh-TW": "\u5099\u4efd\u7248\u672c", "ja": "\u30d0\u30c3\u30af\u30a2\u30c3\u30d7\u7248", "ko": "\ubc31\uc5c5 \ubc84\uc804", "ru": "\u0440\u0435\u0437\u0435\u0440\u0432\u043d\u0430\u044f \u0432\u0435\u0440\u0441\u0438\u044f"}},
		{"Backup this version", map[string]string{"zh": "\u5907\u4efd\u8fd9\u4e2a\u7248\u672c", "zh-TW": "\u5099\u4efd\u9019\u500b\u7248\u672c", "ja": "\u3053\u306e\u30d0\u30fc\u30b8\u30e7\u30f3\u3092\u30d0\u30c3\u30af\u30a2\u30c3\u30d7"}},
		{"Stop using this backup", map[string]string{"zh": "\u4e0d\u518d\u4f7f\u7528\u8fd9\u4e2a\u5907\u4efd", "zh-TW": "\u4e0d\u518d\u4f7f\u7528\u9019\u500b\u5099\u4efd"}},
		{"Follow", map[string]string{"zh": "\u8ddf\u7740", "zh-TW": "\u8ddf\u8457"}},
		{"Stop following", map[string]string{"zh": "\u4e0d\u518d\u8ddf\u7740", "zh-TW": "\u4e0d\u518d\u8ddf\u8457"}},
		{"Follows Steam collections", map[string]string{"zh": "\u8ddf\u7740 Steam \u5408\u96c6", "zh-TW": "\u8ddf\u8457 Steam \u6536\u85cf\u96c6"}},
		{"Disabled", map[string]string{"zh": "\u672a\u542f\u7528", "zh-TW": "\u672a\u555f\u7528"}},
		{"Enabled", map[string]string{"zh": "\u5df2\u542f\u7528", "zh-TW": "\u5df2\u555f\u7528"}},
		{"Mod options", map[string]string{"zh": "Mod \u9009\u9879", "zh-TW": "Mod \u9078\u9805", "ja": "MOD\u30aa\u30d7\u30b7\u30e7\u30f3", "ko": "\ubaa8\ub4dc \uc124\uc815", "ru": "\u041d\u0430\u0441\u0442\u0440\u043e\u0439\u043a\u0438 \u043c\u043e\u0434\u043e\u0432"}},
		{"Diagnostics", map[string]string{"zh": "\u8bca\u65ad", "zh-TW": "\u8a3a\u65b7", "ja": "\u8a3a\u65ad", "ko": "\uc9c4\ub2e8", "ru": "\u0414\u0438\u0430\u0433\u043d\u043e\u0441\u0442\u0438\u043a\u0430"}},
		{"mod library", map[string]string{"zh": "Mod \u5e93", "zh-TW": "Mod \u5eab"}},
		{"Start", map[string]string{"zh": "\u542f\u52a8", "zh-TW": "\u555f\u52d5"}},
	}
	for _, w := range want {
		for lang, text := range w.lang {
			if got := ruleGLText(lang)[w.key]; got != text {
				t.Errorf("%s %q: %q, the glossary says %q", lang, w.key, got, text)
			}
		}
	}
	explain := "Game Config = game version + Mod options; RimWorld starts from it"
	if got := ruleGLText("zh")[explain]; !strings.HasPrefix(got, "\u6e38\u620f\u914d\u7f6e = \u6e38\u620f\u7248\u672c + Mod \u9009\u9879") {
		t.Errorf("zh explains Game Config as %q", got)
	}
	if got := ruleGLText(TraditionalChinese)[explain]; !strings.HasPrefix(got, "\u904a\u6232\u914d\u7f6e = \u904a\u6232\u7248\u672c + Mod \u9078\u9805") {
		t.Errorf("zh-TW explains Game Config as %q", got)
	}
}

// ruleGLJaGameSettings are two Japanese texts that say "game settings" for a Game Config,
// against the glossary's one fixed form (left for the user to decide, overview GL env#3b).
var ruleGLJaGameSettings = map[string]bool{
	"the open list or Game Config changed. Review the list and try again.":                          true,
	"only an oversized Player.log or Player-prev.log of this Game Config can be trimmed or deleted": true,
}

// TestRuleGLTermsInEveryText: glossary: a term keeps its interface form in every text that
// uses it. A text about a Game Config uses the one fixed form per language (ru never plain
// "game"); one about the backup library uses its fixed form, and moving a folder in is a
// move, never a backup; one about Mod options uses the game's own name (zh never "settings");
// a collection is never "linked" in zh; an installed game is never "base game" or
// "installation" in zh.
func TestRuleGLTermsInEveryText(t *testing.T) {
	type need struct {
		key  *regexp.Regexp
		lang string
		must *regexp.Regexp // nil: only mustNot
		not  *regexp.Regexp
		skip func(key, text string) bool
	}
	webView2 := func(_, text string) bool { return strings.Contains(text, "WebView2") } // WebView2's "environment"
	needs := []need{
		{key: regexp.MustCompile(`Game Config`), lang: "zh", must: regexp.MustCompile("\u6e38\u620f\u914d\u7f6e"), skip: webView2},
		{key: regexp.MustCompile(`Game Config`), lang: "ja", must: regexp.MustCompile("\u30b2\u30fc\u30e0\u69cb\u6210"), skip: func(k, s string) bool { return webView2(k, s) || ruleGLJaGameSettings[k] }},
		{key: regexp.MustCompile(`Game Config`), lang: "ko", must: regexp.MustCompile("\uac8c\uc784 \uad6c\uc131"), skip: webView2},
		{key: regexp.MustCompile(`Game Config`), lang: "ru", must: regexp.MustCompile("(?i)\u043a\u043e\u043d\u0444\u0438\u0433\u0443\u0440\u0430\u0446"), skip: webView2},
		{key: regexp.MustCompile(`backup library`), lang: "zh", must: regexp.MustCompile("\u5907\u4efd\u5e93")},
		{key: regexp.MustCompile(`backup library`), lang: "ja", must: regexp.MustCompile("\u30d0\u30c3\u30af\u30a2\u30c3\u30d7\u30e9\u30a4\u30d6\u30e9\u30ea")},
		{key: regexp.MustCompile(`backup library`), lang: "ko", must: regexp.MustCompile("\ubc31\uc5c5 \ub77c\uc774\ube0c\ub7ec\ub9ac")},
		{key: regexp.MustCompile(`backup library`), lang: "ru", must: regexp.MustCompile("\u0440\u0435\u0437\u0435\u0440\u0432\u043d\u044b\u0445 \u0432\u0435\u0440\u0441\u0438\u0439")},
		{key: regexp.MustCompile(`(?i)\bmov(e|es|ed|ing)\b.*backup library`), lang: "zh", must: regexp.MustCompile("\u79fb"), not: regexp.MustCompile("\u5907\u4efd\u5230")},
		{key: regexp.MustCompile(`(?i)\bMod options\b`), lang: "zh", must: regexp.MustCompile("Mod (\u7684)?\u9009\u9879"), not: regexp.MustCompile("Mod ?\u8bbe\u7f6e")},
		{key: regexp.MustCompile(`(?i)\bMod options\b`), lang: "ja", must: regexp.MustCompile("MOD ?\u30aa\u30d7\u30b7\u30e7\u30f3")},
		{key: regexp.MustCompile(`(?i)\bMod options\b`), lang: "ko", must: regexp.MustCompile("\ubaa8\ub4dc \uc124\uc815")},
		{key: regexp.MustCompile(`(?i)\bMod options\b`), lang: "ru", must: regexp.MustCompile("(?i)\u043d\u0430\u0441\u0442\u0440\u043e\\S* \u043c\u043e\u0434")},
		{key: regexp.MustCompile(`Game Config`), lang: TraditionalChinese, must: regexp.MustCompile("\u904a\u6232\u914d\u7f6e"), skip: webView2},
		{key: regexp.MustCompile(`backup library`), lang: TraditionalChinese, must: regexp.MustCompile("\u5099\u4efd\u5eab")},
		{key: regexp.MustCompile(`(?i)\bMod options\b`), lang: TraditionalChinese, must: regexp.MustCompile("Mod (\u7684)?\u9078\u9805"), not: regexp.MustCompile("Mod ?\u8a2d\u5b9a")},
		{key: regexp.MustCompile(`(?i)collection`), lang: "zh", not: regexp.MustCompile("\u5173\u8054")},
		{key: regexp.MustCompile(`(?i)\bgame (versions?|installations?|folders?)\b`), lang: "zh", not: regexp.MustCompile("\u672c\u4f53|\u5b89\u88c5")},
	}
	for _, n := range needs {
		texts := ruleGLText(n.lang)
		seen := 0
		for _, k := range ruleGLSortedKeys(texts) {
			v := texts[k]
			if !n.key.MatchString(k) || v == k || (n.skip != nil && n.skip(k, v)) {
				continue
			}
			seen++
			if n.must != nil && !n.must.MatchString(v) {
				t.Errorf("%s %q says %q: without %s", n.lang, k, v, n.must)
			}
			if n.not != nil && n.not.MatchString(v) {
				t.Errorf("%s %q says %q: uses %s", n.lang, k, v, n.not)
			}
		}
		if seen == 0 {
			t.Errorf("%s: no text matches %s", n.lang, n.key)
		}
	}
}
