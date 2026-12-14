package view

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// TestRule162W2SaveVerdictUnchecked: the quick-fix bar's verdict drops "loads, but" (a
// warning reads "Content will be lost") and says when the Mods' assemblies, or their Defs
// and assemblies, could not be checked (16 §2.11 "Can it load?", 12 §4.6).
func TestRule162W2SaveVerdictUnchecked(t *testing.T) {
	t.Parallel()
	missing := func(o *app.SaveOwned) *app.SaveCheck {
		return &app.SaveCheck{Save: &app.Save{}, Level: app.LevelWarning,
			Issues: []app.SaveIssue{{Kind: app.IssueNotInstalled, Level: app.LevelWarning, Owns: o}}}
	}
	cases := []struct {
		name string
		c    *app.SaveCheck
		want string
	}{
		{"checked", missing(&app.SaveOwned{}), "Content will be lost"},
		{"classes", missing(&app.SaveOwned{ClassesUnchecked: true}), "Content will be lost · assemblies not analysed yet"},
		{"defs", missing(&app.SaveOwned{DefsUnchecked: true, ClassesUnchecked: true}), "Content will be lost · Defs and assemblies not analysed yet"},
		{"gone", &app.SaveCheck{Save: &app.Save{}, Level: app.LevelWarning, GoneOwns: &app.SaveOwned{ClassesUnchecked: true}}, "Content will be lost · assemblies not analysed yet"},
	}
	for _, c := range cases {
		if got := verdictText(c.c, unchecked(c.c)); got != c.want {
			t.Errorf("%s: verdict %q, want %q", c.name, got, c.want)
		}
	}
}
