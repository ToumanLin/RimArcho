package view_test

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// A paused copy's update says so in the interface's language: the task read
// half Chinese, half "updates paused" (pre-release run of 2026-12-23).
func TestPausedUpdateIsTranslated(t *testing.T) {
	defer view.SetLang("en")
	for _, lang := range []string{"zh", "zh-TW", "ja", "ko", "ru"} {
		view.SetLang(lang)
		if got := view.Humanize(nil, app.UpdatesPausedText); got == app.UpdatesPausedText || got != view.T(app.UpdatesPausedText) {
			t.Errorf("%s: %q", lang, got)
		}
	}
}
