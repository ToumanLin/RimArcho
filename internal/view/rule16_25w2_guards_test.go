package view_test

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.5 "Rows", "Disabled order": new Mods stay first in Disabled in every order (A-Z, last
// updated, files modified, added); "added" puts the latest first-found Mod first among the
// rest; Archo Monitor is never new (RimArcho installs it).
func TestRule1625W2DisabledNewFirstEveryOrder(t *testing.T) {
	e := libEnv(t)
	e.Advance(time.Hour)
	e.AddWorkshop("5701", testkit.Sample("tester.mid", "Zz Mid"))
	e.MustRun("scan")
	e.Advance(8 * 24 * time.Hour) // Zz Mid is no longer new, but the latest found of the rest
	e.AddWorkshop("5702", testkit.Sample("tester.fresh", "Yy Fresh"))
	e.WriteMod(filepath.Join(e.Game, "Mods", "ArchoMonitor"), testkit.Sample("toumanlin.archomonitor", "Archo Monitor"))
	e.MustRun("scan")
	for _, by := range view.DisabledSorts {
		if err := e.App.Store.SetMeta(view.DisabledSortKey, by); err != nil {
			t.Fatal(err)
		}
		bd, err := view.BuildBoard(e.App)
		if err != nil {
			t.Fatal(err)
		}
		col := bd.Cols[view.Inactive]
		if len(col) < 3 || col[0].Name != "Yy Fresh" || !col[0].New {
			t.Fatalf("order %q: the new Mod is not first: %+v", by, rule1625w2Names(col))
		}
		for _, it := range col {
			if it.Name == "Archo Monitor" && it.New {
				t.Fatalf("order %q: Archo Monitor is new", by)
			}
		}
		if by == "added" && col[1].Name != "Zz Mid" {
			t.Fatalf("added: the latest found of the rest is not next: %v", rule1625w2Names(col))
		}
		if by == "name" && col[1].Name == "Zz Mid" {
			t.Fatalf("name: Zz Mid is second: %v", rule1625w2Names(col))
		}
	}
}

func rule1625w2Names(col []view.Item) []string {
	var out []string
	for _, it := range col {
		out = append(out, it.Name)
	}
	return out
}

// 16 §2.5 "Sorting rules": the other Mod's candidates are at most 6 distinct Mods, never the
// rule's own Mod, enabled Mods first.
func TestRule1625W2RuleCandidates(t *testing.T) {
	view.SetLang("en")
	e := testkit.New(t)
	var active []string
	for i := 1; i <= 9; i++ {
		pkg := fmt.Sprintf("tester.cand%d", i)
		e.AddWorkshop(fmt.Sprint(7100+i), testkit.Sample(pkg, fmt.Sprintf("Cand %d", i)))
		if i >= 7 {
			active = append(active, pkg)
		}
	}
	e.WriteModsConfig("1.6.4633 rev1261", append([]string{"ludeon.rimworld"}, active...)...)
	e.AddEnv(false)
	e.MustRun("scan")
	c, err := view.RuleCandidates(e.App, "cand", "pkg:tester.cand8")
	if err != nil {
		t.Fatal(err)
	}
	if len(c) != 6 {
		t.Fatalf("%d candidates, want 6: %+v", len(c), c)
	}
	seen := map[string]bool{}
	for i, m := range c {
		if m.Name == "Cand 8" || seen[m.Name] {
			t.Fatalf("own or repeated Mod offered: %+v", c)
		}
		seen[m.Name] = true
		if (i < 2) != (m.Pos > 0) {
			t.Fatalf("enabled Mods are not first: %+v", c)
		}
	}
}
