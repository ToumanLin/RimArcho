package view

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// GitHub #59: Can it run says "the game cannot load X" for five different reasons (a
// tombstone, About.xml renamed, an unsubscribed Workshop folder, a source the game does not
// read, a duplicate that loses), all with one sentence and one evidence line. A
// wrong-diagnosis report therefore could not say which reason RimArcho went by. The
// report's diagnosis now carries the finding's own claim, which names the reason.
func TestFeedbackDiagnosisNamesWhyUnloadable(t *testing.T) {
	SetLang("en")
	e := testkit.New(t)
	e.AddWorkshop("3000000001", testkit.Mod{PackageID: "tester.switch.core", Name: "Switch Core"})
	e.AddWorkshop("3000000002", testkit.Mod{PackageID: "tester.other", Name: "Other"})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.switch.core", "tester.other")
	e.AddEnv(false)
	e.MustRun("scan")
	// Steam's subscription list (WorkshopItemDetails) no longer has the item; its folder stays.
	e.DropFromDetails("3000000001")
	e.MustRun("scan")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	n := BuildNeeds(e.App, st, ps)
	var it *Need
	for i := range n.Items {
		if n.Items[i].Kind == "mod.unloadable" {
			it = &n.Items[i]
		}
	}
	if it == nil {
		t.Fatalf("no mod.unloadable item: %+v", n.Items)
	}
	d := FeedbackProblem{Kind: feedback.KindDiagnosis, Answers: map[string]string{"finding": it.ID}}
	text := FeedbackPreview(d.Text(), FeedbackAttachments(e.App, st, d.Options(), n))
	for _, want := range []string{"kind: mod.unloadable", "the game cannot load Switch Core", "claim: ", "residue (unconfirmed): Steam's workshop manifest does not list it"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in the diagnosis report:\n%s", want, text)
		}
	}
	// the claim names the copy by its RimArcho ID, as the mods line does, never a path
	if strings.Contains(text, filepath.Base(e.Workshop)+string(filepath.Separator)) {
		t.Errorf("the claim leaks a path:\n%s", text)
	}
}
