package app_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 04 §1.2 (GitHub #59): a Workshop folder Steam's manifest leaves out of its subscription list
// is residue only when the Steam client agrees. The scan asks the running client: subscribed →
// no residue, and the game loads it; not subscribed → residue, and an enabled copy is an
// error. When the client cannot be asked (no Steam, no steam_api64.dll), the manifest alone
// decides, marked unconfirmed: the enabled copy is a warning that says so, with ignore.
func TestRule04SteamClientDecidesResidue(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	e.AddWorkshop("4001", testkit.Sample("tester.kept", "Kept"))
	e.AddWorkshop("4002", testkit.Sample("tester.left", "Left"))
	e.AddWorkshop("4003", testkit.Sample("tester.other", "Other")) // keeps Steam's subscription list non-empty
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.kept", "tester.left")
	scanNow(t, e)
	e.DropFromDetails("4001") // Steam keeps both as installed only; the folders stay
	e.DropFromDetails("4002")

	// no steam_api64.dll: the client cannot be asked
	scanNow(t, e)
	ps := problems(t, e)
	un := byCode(ps.List, "mod.unloadable")
	if len(un) != 2 {
		t.Fatalf("mod.unloadable: %d %+v", len(un), un)
	}
	for _, p := range un {
		if p.Severity != finding.Warning || !strings.Contains(p.Claim, "residue (unconfirmed)") {
			t.Errorf("unconfirmed residue: %s %s", p.Severity, p.Claim)
		}
	}
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	kept := st.Ix.ByID[refID(t, e, "Kept", "")]
	if c, _ := app.UnloadableCause(st, kept); c != app.CauseNotInSubscriptions || !kept.ResidueUnconfirmed {
		t.Fatalf("cause %q, unconfirmed %v", c, kept.ResidueUnconfirmed)
	}

	// the client runs: it still has 4001, not 4002
	steamDLL(e)
	var asked [][]string
	e.App.SteamWorker = func(_ string, args []string) (string, error) {
		asked = append(asked, args)
		var out []string
		for _, s := range args[1:] {
			id, _ := strconv.ParseUint(s, 10, 64)
			state := uint32(steamworks.ItemInstalled)
			if s == "4001" {
				state |= steamworks.ItemSubscribed
			}
			out = append(out, steamworks.StateLine(id, state))
		}
		return strings.Join(append(out, steamworks.DoneLine(args[0], len(args)-1)), "\n"), nil
	}
	scanNow(t, e)
	if len(asked) != 1 || asked[0][0] != steamworks.State || strings.Join(asked[0][1:], " ") != "4001 4002" {
		t.Fatalf("asked %v", asked)
	}
	un = byCode(problems(t, e).List, "mod.unloadable")
	if len(un) != 1 || un[0].Severity != finding.Error || !strings.Contains(un[0].Claim, "residue: ") || un[0].Subjects[0] != finding.Inst(refID(t, e, "Left", "")) {
		t.Fatalf("after asking Steam: %+v", un)
	}
	st, err = e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	if id := refID(t, e, "Kept", ""); st.Ix.ByID[id].Residue || !st.Reg.Loadable(id) {
		t.Fatal("Steam has 4001 subscribed, yet it is residue")
	}
	if c, _ := app.UnloadableCause(st, st.Ix.ByID[refID(t, e, "Left", "")]); c != app.CauseUnsubscribed {
		t.Fatalf("Left: %q", c)
	}

	// the answers are reused for a while: a rescan does not start the worker again
	scanNow(t, e)
	if len(asked) != 1 {
		t.Fatalf("asked again: %v", asked)
	}
}
