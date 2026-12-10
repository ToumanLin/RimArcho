package view_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule16SelfUpdateHomeIsOneSentence: 16 §2.3: Start's RimArcho card for a release this
// install cannot take itself says the version and what to do in one sentence, without the
// release page's address, which Settings › about links (VM 2026-12-10 recheck-r1: the address
// split the sentence, "RimArcho 1.1.12 available;", the link, "; download …").
func TestRule16SelfUpdateHomeIsOneSentence(t *testing.T) {
	e := testkit.New(t)
	a := e.App
	a.SelfVersion = "1.1.11"
	if err := a.Store.SetMeta("self-update", `{"checked":"2026-12-10T10:47:00Z","state":"new version available","release":{"version":"1.1.12","page":"https://github.com/ToumanLin/RimArcho/releases/tag/v1.1.12"}}`); err != nil {
		t.Fatal(err)
	}
	if a.SelfUpdateInstallable() {
		t.Skip("this fixture's release is installable here: the card has no instructions")
	}
	l := view.SelfUpdateHome(a)
	if l == nil {
		t.Fatal("no card for a newer release")
	}
	if strings.Contains(l.Text, "https://") || !strings.HasPrefix(l.Text, "RimArcho 1.1.12 available; ") || strings.Count(l.Text, ";") != 1 {
		t.Errorf("card text %q", l.Text)
	}
}
