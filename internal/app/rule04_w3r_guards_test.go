package app_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 04 §2.1 R1: the relative path compares case-insensitively; a folder renamed only in case
// is the same Instance, with no event.
func TestRule04CaseOnlyRenameIsTheSameInstance(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	dir := filepath.Join(e.Game, "Mods", "CaseMod")
	e.WriteMod(dir, testkit.Sample("tester.case", "Case Mod"))
	scanNow(t, e)
	id := refID(t, e, "Case Mod", source.Local)
	if err := os.Rename(dir, filepath.Join(e.Game, "Mods", "casemod")); err != nil {
		t.Fatal(err)
	}
	sid := scanNow(t, e)
	wantKinds(t, eventsOf(t, e, sid), map[string]int{})
	if refID(t, e, "Case Mod", source.Local) != id {
		t.Fatal("the renamed folder got a new Instance")
	}
}

// 04 §1.2: residue (an unsubscribed Workshop folder) and an about-disabled Mod cannot join a
// list: enabling either is refused.
func TestRule04ResidueAndAboutDisabledCannotBeEnabled(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	e.AddWorkshop("2001", testkit.Sample("tester.sub", "Subscribed"))
	e.WriteMod(filepath.Join(e.Workshop, "2002"), testkit.Sample("tester.left", "Left Behind"))
	hidden := filepath.Join(e.Game, "Mods", "Hidden")
	e.WriteMod(hidden, testkit.Sample("tester.hidden", "Hidden One"))
	if err := os.Rename(filepath.Join(hidden, "About", "About.xml"), filepath.Join(hidden, "About", "About.xml.disabled")); err != nil {
		t.Fatal(err)
	}
	scanNow(t, e)
	for _, ref := range []string{"pkg:tester.left", "pkg:tester.hidden"} {
		if out, code := e.Run("enable", ref); code == 0 {
			t.Fatalf("enable %s succeeded:\n%s", ref, out)
		}
	}
}
