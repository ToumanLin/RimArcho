package view_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule162W2SettingsKeepOnlyToddsLocation: of texture optimisation, Settings keeps only
// where the todds encoder is (`textures.todds`); the scope and scale are the page's own
// choices (16 §2.13).
func TestRule162W2SettingsKeepOnlyToddsLocation(t *testing.T) {
	e := testkit.New(t)
	view.SetLang("en")
	var keys []string
	for _, g := range view.SettingSections(view.SettingsPage(e.App, nil)) {
		for _, it := range g.Items {
			for _, argv := range append([][]string{it.Argv}, rule162W2ActionArgv(it)...) {
				for _, a := range argv {
					if strings.HasPrefix(a, "textures.") {
						keys = append(keys, a)
					}
				}
			}
		}
	}
	if len(keys) == 0 {
		t.Fatal("Settings has no todds location row")
	}
	for _, k := range keys {
		if k != "textures.todds" {
			t.Fatalf("Settings has a texture setting besides the todds location: %q (all: %v)", k, keys)
		}
	}
}

func rule162W2ActionArgv(it view.SettingItem) [][]string {
	var out [][]string
	for _, a := range it.Actions {
		out = append(out, a.Argv)
	}
	return out
}
