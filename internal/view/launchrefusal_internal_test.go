package view

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// A launch refused because the game folder has no game program reads in the interface
// language: the error kind goes before the reason is matched (VM V3 bug 10: "no game
// executable in …" stayed English behind "launch blocked: ").
func TestLaunchRefusalTranslated(t *testing.T) {
	e := testkit.New(t)
	defer SetLang("en")
	SetLang("zh")
	err := fmt.Errorf("%w: no game executable in %s", app.ErrLaunchBlocked, `D:\Games\RimSim`)
	o := refused(e.App, &Outcome{What: ListSort}, err)
	want := Tf("no game executable in %s", `D:\Games\RimSim`)
	if o.Text != want || strings.Contains(o.Text, "launch blocked") || strings.Contains(o.Text, "executable") {
		t.Fatalf("refusal %q, want %q", o.Text, want)
	}
}
