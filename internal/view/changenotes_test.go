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

// Every reason a read fails is in the player's language; only its data (a status, a host,
// an error) stays as written.
func TestChangeNotesFailuresHaveNoEnglishFrame(t *testing.T) {
	defer view.SetLang("en")
	e := testkit.New(t)
	view.SetLang("zh")
	for state, data := range map[string]string{
		"Steam answered 404 Not Found":                                "404 Not Found",
		"Steam unreachable: synthetic host is offline":                "synthetic host is offline",
		"the Workshop page has no change notes":                       "",
		"unexpected answer from Steam: EOF":                           "EOF",
		"unexpected answer from GitHub: EOF":                          "EOF",
		"api.github.com answered 500 Internal Server Error":           "500 Internal Server Error",
		"gitlab.com unreachable: synthetic host is offline":           "synthetic host is offline",
		"Steam is limiting requests; RimArcho asks again after 15:04": "15:04",
		"GitHub is limiting requests; RimArcho asks again later":      "",
	} {
		n := view.BuildChangeNotes(e.App, &app.ChangeNotes{Source: "workshop", State: state})
		frame := strings.Replace(n.Say, data, "", 1)
		for _, w := range []string{"could not", "answered", "unreachable", "unexpected", "limiting", "change notes", "asks again"} {
			if strings.Contains(frame, w) {
				t.Errorf("%q: %q", state, n.Say)
			}
		}
		if data != "" && !strings.Contains(n.Say, data) {
			t.Errorf("%q lost its data: %q", state, n.Say)
		}
	}
}
