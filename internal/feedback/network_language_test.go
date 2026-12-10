package feedback

import "testing"

// TestRule17NetworkLanguageGroup guards the two diagnostic language buckets (17 §2.2).
func TestRule17NetworkLanguageGroup(t *testing.T) {
	for locale, want := range map[string]string{
		"zh-CN": "zh-Hans", "zh-Hans-SG": "zh-Hans", "zh_TW.UTF-8": "other",
		"ko-KR": "other", "en-US": "other", "": "other",
	} {
		if got := networkLanguageGroup(locale); got != want {
			t.Errorf("%q: got %q, want %q", locale, got, want)
		}
	}
}
