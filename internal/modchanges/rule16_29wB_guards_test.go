package modchanges_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/modchanges"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 16 §2.9: the plan's scope includes the upstream of a locked version the plan uses, so an
// update the lock holds back is listed without switching to the whole library.
func TestRule1629WBPlanScopeIncludesLockedUpstream(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("1001", testkit.Sample("tester.alpha", "Alpha"))
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("enable", "pkg:tester.alpha")
	e.MustRun("pin", "ws:1001")
	e.Advance(time.Hour)
	e.RecordLaunch(e.Now())
	e.Advance(time.Hour)
	a := testkit.Sample("tester.alpha", "Alpha")
	a.Files["Defs/ThingDefs/alpha.xml"] = "<Defs><ThingDef><defName>alpha_Other</defName></ThingDef></Defs>\n"
	e.WriteMod(filepath.Join(e.Workshop, "1001"), a)
	e.MustRun("scan")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	p, err := modchanges.Build(e.App, st, modchanges.Opts{}, modchanges.English(time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range p.Rows {
		if r.Mod == "Alpha" && strings.Contains(r.Text, "your locked version stays behind") {
			return
		}
	}
	t.Fatalf("the locked upstream's update is not in the plan's changes: %+v", p.Rows)
}

// 16 §2.9: a launch-stopping change (here a package id change) affects launch only for a Mod
// in the current plan; the same change to a Mod the plan does not use is worth a look.
func TestRule1629WBAffectsLaunchOnlyInPlan(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("1001", testkit.Sample("tester.used", "Used"))
	e.AddWorkshop("1002", testkit.Sample("tester.unused", "Unused"))
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("enable", "pkg:tester.used")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		pkg  string
		tier int
	}{{"tester.used", modchanges.TierLaunch}, {"tester.unused", modchanges.TierWatch}} {
		id := modID(t, st, c.pkg)
		evs := []*store.Event{{InstanceID: id, Kind: identity.EvPackageIDChanged, Detail: "pkg:a → pkg:b", Before: 901, After: 902}}
		if r, _ := modchanges.ModRow(e.App, st, true, id, evs, nil); r.Tier != c.tier {
			t.Errorf("%s: tier %d, want %d (%s)", c.pkg, r.Tier, c.tier, r.Text)
		}
	}
}
