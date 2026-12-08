package app_test

import (
	"slices"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// rule12ZorrSave writes Zorr.rws: the owners fixture's Mods and tester.zorr (never
// installed), with a Zorr hat (a Def nothing installed defines) and body; it returns what
// Zorr's row says Zorr owns.
func rule12ZorrSave(t *testing.T, e *testkit.Env, body string) (*app.SaveOwned, string) {
	t.Helper()
	writeOwnersSave(t, e, "Zorr.rws", testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "tester.alpha", "tester.kurin", "tester.zorr"},
		Names: []string{"Core", "Alpha", "Kurin", "Zorr"}, SteamIDs: []string{"", "3000000002", "3000000005", "3000000008"}, Faction: "New Arrivals",
		Body: `<maps><li><uniqueID>0</uniqueID><things><thing Class="ThingWithComps"><def>ZorrHat</def><id>ZorrHat1</id></thing></things></li></maps>` + body})
	if err := e.App.RunSavesIndex("", []string{"Zorr"}, nil); err != nil {
		t.Fatal(err)
	}
	c := checkNamed(t, e, "Zorr")
	for _, is := range c.Issues {
		if is.Kind == app.IssueClassMissing {
			t.Fatalf("a class was concluded missing: %v", issueKinds(c))
		}
	}
	for _, is := range c.Issues {
		if len(is.Mods) == 1 && is.Mods[0].PackageID == "tester.zorr" {
			return is.Owns, is.Level
		}
	}
	t.Fatalf("no zorr row: %v", issueKinds(c))
	return nil, ""
}

// 12 §4.6: a Mod without facts given, inferred, only Defs nothing installed provides stays a
// warning; only colonists, factions or classes make its row an error.
func TestRule12DefsOnlyInferredStaysWarning(t *testing.T) {
	t.Parallel()
	e := ownersFixture(t)
	o, level := rule12ZorrSave(t, e, "")
	if level != app.LevelWarning || !o.Inferred || len(o.Defs) != 1 || !slices.Contains(o.Defs[0].Names, "ZorrHat") {
		t.Fatalf("zorr row %s owns %+v", level, o)
	}
}

// 12 §4.6 "Unchecked": with the game's types not indexed, or a listed save Mod without a DLL
// view, a class found nowhere is not concluded (no class-missing row, not inferred to the
// Mod without facts) and the row says classes were not checked; a listed save Mod without a
// Def view also skips Defs (nothing inferred): with nothing checked the row has no
// consequence.
func TestRule12UncheckedSkipsConclusions(t *testing.T) {
	t.Parallel()
	const kurin = `(SELECT i.id FROM instance i JOIN snapshot s ON s.id=i.current_snapshot_id WHERE s.package_id='tester.kurin')`
	const alpha = `(SELECT i.id FROM instance i JOIN snapshot s ON s.id=i.current_snapshot_id WHERE s.package_id='tester.alpha')`
	for _, c := range []struct {
		name, sql     string
		defs, classes bool // unchecked
	}{
		{"game types not indexed", `DELETE FROM game_assembly`, false, true},
		{"no DLL view", `UPDATE content_state SET dll_set_id=NULL WHERE instance_id IN ` + kurin, false, true},
		{"no Def or DLL view", `DELETE FROM content_state WHERE instance_id IN ` + alpha, true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := ownersFixture(t)
			res, err := e.App.Store.DB.Exec(c.sql)
			if err != nil {
				t.Fatal(err)
			}
			if n, _ := res.RowsAffected(); n == 0 {
				t.Fatal("the fixture changed: nothing removed")
			}
			o, _ := rule12ZorrSave(t, e, `<components><li Class="ZorrWorld" /></components>`)
			if o == nil && c.defs && c.classes {
				return // nothing checked and nothing known: no consequence, as before the full read
			}
			if o == nil {
				t.Fatal("zorr row without what it owns")
			}
			if o.ClassesUnchecked != c.classes || o.DefsUnchecked != c.defs || slices.Contains(o.Classes, "ZorrWorld") {
				t.Fatalf("zorr owns %+v", o)
			}
			if c.defs && len(o.Defs) != 0 {
				t.Fatalf("Defs inferred without a Def view: %+v", o.Defs)
			}
		})
	}
}
