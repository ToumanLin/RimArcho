package view

import (
	"strings"
	"testing"
)

// The memory estimate names the figure in the system's own words (#31): Task Manager on
// Windows, Activity Monitor on macOS, resident memory (RSS) on Linux, in Can it run's RAM
// line, plan cost's summary and its note (board cmxnncner4bd8; the CLI's
// TestPlanCostWorkingSetWords). Each is translated in every interface language.
func TestRAMWordsFollowTheSystem(t *testing.T) {
	defer SetLang("en")
	want := map[string]string{"windows": "Task Manager", "darwin": "Activity Monitor", "linux": "RSS"}
	for goos, word := range want {
		for _, f := range []func(string) string{ramSummaryFormat, ramNoteText, ramHeadlineFormat} {
			key := f(goos)
			if !strings.Contains(key, word) {
				t.Errorf("%s: %q does not say %s", goos, key, word)
			}
			for other, w := range want {
				if other != goos && strings.Contains(key, w) {
					t.Errorf("%s: %q says %s", goos, key, w)
				}
			}
			for _, lang := range []string{"zh", "zh-TW", "ja", "ko", "ru"} {
				SetLang(lang)
				if T(key) == key {
					t.Errorf("%s: %q has no %s translation", goos, key, lang)
				}
			}
			SetLang("en")
		}
	}
}
