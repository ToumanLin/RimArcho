package view

import (
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 16 §2.4: Can it run's sections come worst first: cannot start and handle before launch
// (counted), may cause errors and worth knowing (not counted), then the run's errors.
func TestRule1624w3fSectionsWorstFirst(t *testing.T) {
	SetLang("en")
	e := testkit.New(t)
	e.AddWorkshop("2009463077", testkit.Mod{PackageID: "brrainz.harmony", Name: "Harmony"})
	a := testkit.Sample("tester.a", "Alpha")
	a.Deps = []string{"brrainz.harmony"}
	e.AddWorkshop("1001", a)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Old"), testkit.Mod{PackageID: "tester.old", Name: "Old", Author: "Tester", Supported: []string{"1.5"}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.a", "tester.old")
	e.AddEnv(false)
	e.MustRun("scan")
	b, err := BuildBoard(e.App)
	if err != nil {
		t.Fatal(err)
	}
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	n := BuildNeeds(e.App, b.St, ps)
	seen := map[int]bool{}
	counted := 0
	for i, it := range n.Items {
		seen[it.Section] = true
		if i > 0 && it.Section < n.Items[i-1].Section {
			t.Fatalf("item %d %q (section %d) after section %d: not worst first", i, it.Text, it.Section, n.Items[i-1].Section)
		}
		if it.Dismissed {
			continue
		}
		if (it.Section == SectionErrors || it.Section == SectionHint) && it.Counted {
			t.Errorf("an item of section %d is counted: %q", it.Section, it.Text)
		}
		if it.Counted && it.Section <= SectionBefore {
			counted++
		}
	}
	if !seen[SectionStart] || !seen[SectionErrors] || !seen[SectionHint] {
		t.Fatalf("fixture: sections %v, items %+v", seen, n.Items)
	}
	if n.Count != counted {
		t.Fatalf("count %d, want the %d counted items of the first two sections", n.Count, counted)
	}
}

// 16 §2.4: items that settle themselves (an identity question the player answers, an outside
// change the player keeps, a dropped Mod's refused resubscribe) get neither ignore nor
// dismiss; the run's errors are handled on the game log, not stopped here.
func TestRule1624w3fSettlingItemsNeedNoStop(t *testing.T) {
	for _, it := range []Need{
		{Group: GroupConfirm, Status: StatusWarn, Text: "is A the same mod as B?", Actions: []Action{{Kind: ActAnswer, Key: "s"}, {Kind: ActView, Key: "v"}}},
		{Group: GroupConfirm, Status: StatusWarn, Text: "ModsConfig.xml changed outside", Actions: []Action{{Kind: ActKeepOutside, Key: "k"}}},
		{Group: GroupConfirm, Status: StatusWarn, Text: "a dropped Mod", Actions: []Action{{Kind: ActForgetRefused, Key: "f"}}},
		{Group: GroupLastRun, Status: StatusLog, Text: "Deco — 3 errors", Actions: []Action{{Kind: ActGameLog, Key: "enter"}}},
	} {
		before := len(it.Actions)
		offerChoice(&it)
		for _, a := range it.Actions[before:] {
			if a.Kind == ActIgnore || a.Kind == ActDismiss {
				t.Errorf("%q got %s", it.Text, a.Kind)
			}
		}
	}
}
