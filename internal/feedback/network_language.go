package feedback

import "github.com/ToumanLin/RimArcho/internal/l10ndata"

// NetworkLanguageGroup shares only a two-value system-language bucket, not the locale.
func NetworkLanguageGroup() string { return networkLanguageGroup(l10ndata.SystemLanguage()) }

func networkLanguageGroup(locale string) string {
	if PingSysLang(locale) == "zh-Hans" {
		return "zh-Hans"
	}
	return "other"
}
