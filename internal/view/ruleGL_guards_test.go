package view_test

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRuleGLEnglishUIWords: glossary: English page names are lowercase (start for Launch, can
// it run, mod library); the interface says list for a plan, Game Config for an environment,
// pack for a build and backup version for a locked version, while the CLI keeps its words.
func TestRuleGLEnglishUIWords(t *testing.T) {
	view.SetLang("en")
	labels := map[string]string{}
	for _, g := range view.Nav(0, nil, nil) {
		for _, it := range g.Items {
			labels[it.ID] = it.Label
		}
	}
	for id, want := range map[string]string{view.PageHome: "Start", view.PageNeeds: "Diagnostics", view.PageLibrary: "Mod library", view.PageEnv: "Game config"} {
		if labels[id] != want {
			t.Errorf("page %s is named %q, the glossary says %q", id, labels[id], want)
		}
	}
	for in, want := range map[string]string{
		"the current plan":                 "the current list",
		"environment":                      "Game Config",
		"an unfinished build":              "an unfinished pack",
		"your locked version stays behind": "your backup version stays behind",
	} {
		if got := view.T(in); got != want {
			t.Errorf("English interface says %q for %q, the glossary says %q", got, in, want)
		}
	}
}
