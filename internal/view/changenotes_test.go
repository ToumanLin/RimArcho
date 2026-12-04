package view_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// A failed read's reason is translated with its data (11 §2.1): a cooldown's time stays.
func TestChangeNotesFailureTranslated(t *testing.T) {
	defer view.SetLang("en")
	e := testkit.New(t)
	view.SetLang("zh")
	n := view.BuildChangeNotes(e.App, &app.ChangeNotes{Source: "workshop", State: "Steam is limiting requests; RimArcho asks again after 15:04"})
	if strings.Contains(n.Say, "Steam is limiting") || !strings.Contains(n.Say, "15:04") {
		t.Fatalf("%q", n.Say)
	}
	n = view.BuildChangeNotes(e.App, &app.ChangeNotes{Source: "github", State: "GitHub is limiting requests; RimArcho asks again later"})
	if strings.Contains(n.Say, "is limiting requests") {
		t.Fatalf("%q", n.Say)
	}
}
