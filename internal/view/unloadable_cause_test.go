package view

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// GitHub #59: every mod.unloadable item names its own cause on Can it run (Text, Why and the
// evidence chip), the TUI and the GUI's detail line (UnloadableWhy): one sentence for five
// causes made the warning worthless. A Workshop folder only Steam's manifest calls
// unsubscribed, with no Steam client to ask, is a warning that says so, and offers ignore.
func TestUnloadableItemNamesItsCause(t *testing.T) {
	SetLang("en")
	e := testkit.New(t)
	e.AddWorkshop("4101", testkit.Mod{PackageID: "tester.switch.core", Name: "Switch Core"})
	e.AddWorkshop("4102", testkit.Mod{PackageID: "tester.other", Name: "Other"}) // keeps Steam's subscription list non-empty
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.switch.core")
	e.AddEnv(false)
	e.MustRun("scan")
	e.DropFromDetails("4101")
	e.MustRun("scan") // the synthetic game has no steam_api64.dll: Steam cannot be asked
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	var it *Need
	n := BuildNeeds(e.App, st, ps)
	for i := range n.Items {
		if n.Items[i].Kind == "mod.unloadable" {
			it = &n.Items[i]
		}
	}
	if it == nil {
		t.Fatalf("no item: %+v", n.Items)
	}
	if it.Status != StatusWarn || !strings.Contains(it.Text, "not in Steam's subscription list") || it.Title != it.Text || !strings.Contains(it.Why, "Start Steam and rescan") ||
		it.Evidence == nil || it.Evidence.Source != "Steam's workshop manifest" {
		t.Fatalf("unconfirmed residue item: %+v %+v", it, it.Evidence)
	}
	ignore := false
	for _, a := range it.Actions {
		ignore = ignore || a.Kind == ActIgnore
	}
	if !ignore {
		t.Fatalf("the warning offers no ignore: %+v", it.Actions)
	}

	// each cause has its own words
	seen := map[string]string{}
	for cause, m := range map[string]*store.Mod{
		"gone":         {Status: identity.Tombstone},
		"renamed":      {Status: identity.Live, Unloadable: "about-disabled"},
		"unsubscribed": {Status: identity.Live, Residue: true},
		"unconfirmed":  {Status: identity.Live, Residue: true, ResidueUnconfirmed: true},
	} {
		why := UnloadableWhy(nil, m)
		if why == T("the game cannot load it") {
			t.Errorf("%s: no cause in %q", cause, why)
		}
		if o, dup := seen[why]; dup {
			t.Errorf("%s and %s both say %q", cause, o, why)
		}
		seen[why] = cause
	}
}

// GitHub #59: a copy that loses to another with the same packageId names the copy the game
// loads instead.
func TestUnloadableDuplicateNamesTheWinner(t *testing.T) {
	SetLang("en")
	e := testkit.New(t)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Zed"), testkit.Mod{PackageID: "tester.dup", Name: "Late copy"})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.dup")
	e.AddEnv(false)
	e.MustRun("scan")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	var late *store.Mod
	for _, m := range st.Ix.Mods {
		if m.Name == "Late copy" {
			late = m
		}
	}
	e.WriteMod(filepath.Join(e.Game, "Mods", "Alpha"), testkit.Mod{PackageID: "tester.dup", Name: "Early copy"})
	e.MustRun("scan")
	if st, err = e.App.Loadout(); err != nil {
		t.Fatal(err)
	}
	late = st.Ix.ByID[late.ID]
	if c, w := app.UnloadableCause(st, late); c != app.CauseDuplicate || st.Ix.ByID[w] == nil || st.Ix.ByID[w].Name != "Early copy" {
		t.Fatalf("cause %q, winner %q", c, w)
	}
	if why := UnloadableWhy(st, late); why != "Early copy loads instead (same package id)" {
		t.Fatalf("why %q", why)
	}
}
