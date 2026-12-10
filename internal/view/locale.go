package view

import (
	"slices"

	"github.com/ToumanLin/RimArcho/internal/l10ndata"
)

type localeTable = l10ndata.LocaleTable

var locales = l10ndata.Locales

func localeExtra(lang, key string) string { return l10ndata.Extra(lang, key) }

// localeFormat is the current locale's supplemental format (dates, counts); English has none.
func localeFormat(key string) (string, bool) {
	if lang := Lang(); lang != "en" {
		if format := localeExtra(lang, key); format != key {
			return format, true
		}
	}
	return "", false
}

// languageChoices: follow system, the two Chinese scripts, English, then the other bundled
// locales by code.
func languageChoices() []string {
	lead := []string{"auto", "zh", l10ndata.TraditionalChinese, "en"}
	choices := append([]string(nil), lead...)
	for _, code := range l10ndata.LanguageCodes() {
		if !slices.Contains(lead, code) {
			choices = append(choices, code)
		}
	}
	return choices
}

func languageLabels() []string {
	labels := []string{T("follow system")}
	for _, code := range languageChoices()[1:] {
		if code == "en" {
			labels = append(labels, "English")
		} else {
			labels = append(labels, l10ndata.LanguageName(code))
		}
	}
	return labels
}
