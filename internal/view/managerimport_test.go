package view_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// The line about RimCrow's own Mod folder ends with the path: the window makes a path and
// what follows it on the line one copyable address (pre-release run of 2026-12-23: Copy gave
// the path with the rest of the Chinese sentence).
func TestCrowFolderTextEndsWithThePath(t *testing.T) {
	t.Cleanup(func() { view.SetLang("en") })
	r := &app.RimCrowReport{ModFolder: `D:\Tools\MM\mods`, ModFolderAdded: "RimCrow"}
	for _, lang := range []string{"en", "zh", "zh-TW", "ja", "ko", "ru"} {
		view.SetLang(lang)
		if got := view.CrowFolderText(r); !strings.HasSuffix(got, r.ModFolder) || lang != "en" && strings.Contains(got, "is now") {
			t.Errorf("%s: %q", lang, got)
		}
	}
}
