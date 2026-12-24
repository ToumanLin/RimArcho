package view_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/autotag"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestAutoTagWhyTranslated: every reason of a suggested tag has its words in every interface
// language (pre-release run of 2026-12-23: "a topic of its Workshop page" stood in English
// on a Chinese page). app.AutoTagWhy names them through a function, which the check of T and
// Tf keys does not see.
func TestAutoTagWhyTranslated(t *testing.T) {
	defer view.SetLang("en")
	view.SetLang("en")
	reasons := []autotag.Why{{From: "defs", N: 2, Kinds: []string{"ThingDef"}}, {From: "code", Kinds: []string{"Pawn"}}, {From: "patches", N: 2, Kinds: []string{"ThingDef"}},
		{From: "files", Kinds: []string{"Languages"}}, {From: "files"}, {From: "ember"}, {From: "requires", N: 3}}
	key := func(w autotag.Why) string { return w.From + strings.Join(w.Kinds, ",") }
	en := map[string]string{}
	for _, w := range reasons {
		en[key(w)] = app.AutoTagWhy(w, view.Tf)
	}
	for _, lang := range []string{"zh", "zh-TW", "ja", "ko", "ru"} {
		view.SetLang(lang)
		for _, w := range reasons {
			if got := app.AutoTagWhy(w, view.Tf); got == "" || got == en[key(w)] {
				if w.From == "defs" {
					continue // "2 Defs: ThingDef" may read the same
				}
				t.Errorf("%s: the reason %q is not translated: %q", lang, w.From, got)
			}
		}
	}
}
