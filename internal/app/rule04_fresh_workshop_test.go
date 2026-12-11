package app_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/steamworks"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule04FreshWorkshopFolderIsNotResidue: a Workshop folder Steam's manifest
// (appworkshop_294100.acf) does not list, but newer than the manifest, is a subscription Steam
// has not written down yet as likely as a leftover, so it is not residue until Steam says so
// (04 §1.2). It is asked of the Steam client within the same limits as any folder in doubt;
// with no answer given since the folder arrived, RimArcho cannot tell yet and the game may
// load it (the row is not dimmed). An answer of "not subscribed" given after the folder
// arrived makes it residue; one from before says nothing about it. A folder older than the
// manifest that the manifest does not list stays residue, and once Steam rewrites the
// manifest it decides again. 1.1.11 player report: freshly subscribed Mods were dimmed and
// could not be enabled, and resubscribing changed nothing.
func TestRule04FreshWorkshopFolderIsNotResidue(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	e.AddWorkshop("5001", testkit.Sample("tester.other", "Other")) // keeps the manifest non-empty
	e.WriteMod(filepath.Join(e.Workshop, "5002"), testkit.Sample("tester.left", "Left"))
	e.WriteMod(filepath.Join(e.Workshop, "5003"), testkit.Sample("tester.fresh", "Fresh"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	acf := filepath.Join(e.Steam, "steamapps", "workshop", "appworkshop_294100.acf")
	base := time.Now().Add(-time.Hour).Truncate(time.Second)
	times := func(manifest time.Time) {
		t.Helper()
		for p, at := range map[string]time.Time{
			acf: manifest, filepath.Join(e.Workshop, "5002"): base.Add(-time.Hour), filepath.Join(e.Workshop, "5003"): base.Add(time.Minute),
		} {
			if err := os.Chtimes(p, at, at); err != nil {
				t.Fatal(err)
			}
		}
	}
	residue := func(name string) bool {
		t.Helper()
		st, err := e.App.Loadout()
		if err != nil {
			t.Fatal(err)
		}
		id := refID(t, e, name, "")
		return st.Ix.ByID[id].Residue
	}

	// the manifest is older than Fresh's folder and newer than Left's; Steam cannot be asked
	times(base)
	scanNow(t, e)
	if !residue("Left") {
		t.Error("a folder older than the manifest that it does not list is no longer residue")
	}
	if residue("Fresh") {
		t.Error("a folder newer than the manifest is residue before Steam says so")
	}

	// Steam runs: it is asked about Fresh, not about Left; its answer decides
	steamDLL(e)
	sub := true
	var asked []string
	e.App.SteamWorker = func(_ string, args []string) (string, error) {
		asked = append(asked, strings.Join(args[1:], " "))
		var out []string
		for _, s := range args[1:] {
			id, _ := strconv.ParseUint(s, 10, 64)
			state := uint32(steamworks.ItemInstalled)
			if sub {
				state |= steamworks.ItemSubscribed
			}
			out = append(out, steamworks.StateLine(id, state))
		}
		return strings.Join(append(out, steamworks.DoneLine(args[0], len(args)-1)), "\n"), nil
	}
	scanNow(t, e)
	if strings.Join(asked, "|") != "5003" || residue("Fresh") || !residue("Left") {
		t.Fatalf("asked %q; Fresh residue %v, Left residue %v", asked, residue("Fresh"), residue("Left"))
	}

	// a stored "not subscribed" from before the folder arrived says nothing; one after does
	sub = false
	e.App.Now = func() time.Time { return time.Now().Add(time.Hour) } // the stored answer is stale: ask again
	scanNow(t, e)
	if !residue("Fresh") {
		t.Error("Steam says Fresh is not subscribed, yet it is not residue")
	}

	// Steam rewrites the manifest with Fresh subscribed: no residue, nothing to ask
	e.App.Now = time.Now
	e.App.SteamWorker = nil
	e.Subscribe("5003")
	times(base.Add(2 * time.Hour))
	scanNow(t, e)
	if residue("Fresh") || !residue("Left") {
		t.Errorf("after the rewrite: Fresh %v, Left %v", residue("Fresh"), residue("Left"))
	}
	// …or without it, now newer than the folder: the manifest decides, residue
	e.Unsubscribe("5003")
	times(base.Add(2 * time.Hour))
	scanNow(t, e)
	if !residue("Fresh") {
		t.Error("a manifest rewritten after the folder arrived and without it: not residue")
	}
}
