package tui

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestSayTranslatesFailures: the status line says a failure in the interface language even
// when the caller hands it an error's own English; other lines stay as they are given.
func TestSayTranslatesFailures(t *testing.T) {
	defer SetLang(view.Lang())
	SetLang("zh")
	m := &model{}
	m.say(sayFail, "Steam not found")
	if m.status != T("Steam not found") || m.status == "Steam not found" {
		t.Errorf("a failure: %q", m.status)
	}
	m.say(sayFail, m.status)
	if m.status != T("Steam not found") {
		t.Errorf("said twice: %q", m.status)
	}
	m.say(sayOK, "Steam not found")
	if m.status != "Steam not found" {
		t.Errorf("not a failure: %q", m.status)
	}
}
