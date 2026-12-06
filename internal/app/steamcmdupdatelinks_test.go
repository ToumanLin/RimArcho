package app_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/deps"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// linkedSteamCMDMods writes n SteamCMD Mods, scans them and links each into the game's Mods/
// as RimArcho deploys it; it returns the subscriptions by Workshop ID and each link's path.
func linkedSteamCMDMods(t *testing.T, e *testkit.Env, n int) (map[string]app.Subscription, map[string]string) {
	t.Helper()
	for i := 1; i <= n; i++ {
		id := fmt.Sprint(9100 + i)
		e.WriteMod(filepath.Join(e.SteamCMD, id), testkit.Sample("linked.mod"+id, "Linked "+id))
	}
	scanNow(t, e)
	ss, err := e.App.Subscriptions()
	if err != nil || len(ss) != n {
		t.Fatalf("subscriptions: %d %v", len(ss), err)
	}
	subs, links := map[string]app.Subscription{}, map[string]string{}
	for _, s := range ss {
		id := s.Record.WorkshopID
		subs[id] = s
		links[id] = filepath.Join(e.Game, "Mods", "_Archo_steamcmd_"+id)
		if err := source.CreateLink(links[id], filepath.Join(e.SteamCMD, id)); err != nil {
			t.Fatal(err)
		}
	}
	e.App.FindTool = func(string) (string, bool) { return filepath.Join(e.Root, deps.SteamCMDExecutable()), true }
	return subs, links
}

func recoveries(t *testing.T, e *testkit.Env) []*app.GameLink {
	t.Helper()
	links, err := e.App.InspectGameLinks()
	if err != nil {
		t.Fatal(err)
	}
	var out []*app.GameLink
	for _, l := range links {
		if l.Code == app.CodeLinkRecovery {
			out = append(out, l)
		}
	}
	return out
}

// Updating one SteamCMD Mod detaches only its own link while SteamCMD runs. It detached the
// link of every Mod in the SteamCMD folder, and made each again afterwards: with hundreds
// of linked Mods an update of one took half a minute, and the game saw none of them
// meanwhile (GitHub #56).
func TestSteamCMDUpdateDetachesOnlyItsLinks(t *testing.T) {
	t.Parallel()
	e := setup(t, true)
	subs, links := linkedSteamCMDMods(t, e, 6)
	var during []string
	e.App.SteamCMDRun = func(exe string, args []string) (string, error) {
		ids := workshopScriptIDs(t, exe, args)
		for id, l := range links {
			if !source.IsLink(l) {
				during = append(during, id)
			}
		}
		return "Success. Downloaded item " + ids[0], nil
	}
	op, err := e.App.UpdateSubscriptions([]string{subs["9103"].Ref}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(during) != 1 || during[0] != "9103" {
		t.Fatalf("detached while SteamCMD ran: %v", during)
	}
	if got := op.Items[0].Links; got == nil || len(got.Links) != 1 {
		t.Fatalf("the update's links should be its own Mod's only: %+v", got)
	}
	for id, l := range links {
		if !source.IsLink(l) {
			t.Fatalf("link of %s not back", id)
		}
	}
	if r := recoveries(t, e); len(r) != 0 {
		t.Fatalf("pending recovery after a clean update: %v", r[0].Path)
	}
}

// A Mod whose folder is gone after an update was interrupted or failed left a link
// operation the repair could not finish: "recovery needs manual resolution" refused the
// whole repair, and every launch refused on mods.link-recovery until the ledger was edited
// by hand (GitHub #56). The repair now closes it: there is nothing left to link.
func TestSteamCMDUpdateTargetGoneIsRepairable(t *testing.T) {
	t.Parallel()
	e := setup(t, true)
	subs, links := linkedSteamCMDMods(t, e, 3)
	e.App.SteamCMDRun = func(exe string, args []string) (string, error) {
		workshopScriptIDs(t, exe, args)
		// SteamCMD downloads 9101; 9102 fails, and its folder is gone (Steam removed it, or
		// the player deleted it while the update ran)
		if err := os.RemoveAll(filepath.Join(e.SteamCMD, "9102")); err != nil {
			t.Fatal(err)
		}
		return "Success. Downloaded item 9101\nERROR! Download item 9102 failed (File Not Found).", nil
	}
	if _, err := e.App.UpdateSubscriptions([]string{subs["9101"].Ref, subs["9102"].Ref}, false); err == nil {
		t.Fatal("the failed item should fail the update")
	}
	if !source.IsLink(links["9101"]) || !source.IsLink(links["9103"]) {
		t.Fatal("the other links must be back")
	}
	pending := recoveries(t, e)
	if len(pending) != 1 || pending[0].Action != "complete recovery" {
		for _, l := range pending {
			t.Logf("pending %s: %s (%s)", l.Path, l.Action, l.Reason)
		}
		t.Fatalf("want one recovery the repair can complete, got %d", len(pending))
	}
	plan, err := e.App.PlanLinkRepair(true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.App.ApplyLinkRepair(plan); err != nil {
		t.Fatalf("repair: %v", err)
	}
	if r := recoveries(t, e); len(r) != 0 {
		t.Fatalf("recovery left after the repair: %s %s", r[0].Path, r[0].Reason)
	}
	if _, err := os.Lstat(links["9102"]); !os.IsNotExist(err) {
		t.Fatalf("nothing should be linked to the gone folder: %v", err)
	}
}

// SteamCMD's success line names the folder it downloaded into. One that is not the folder
// RimArcho asked for (force_install_dir) fails the item and says where it went: the old
// copy in the asked folder looked updated before, and the new files sat in a folder nobody
// knew of (GitHub #56).
func TestSteamCMDDownloadLandedElsewhere(t *testing.T) {
	t.Parallel()
	e := setup(t, true)
	subs, _ := linkedSteamCMDMods(t, e, 2)
	before := *subs["9101"].Record
	elsewhere := filepath.Join(e.Root, "another SteamCMD", "steamapps", "workshop", "content", "294100", "9101")
	e.App.SteamCMDRun = func(exe string, args []string) (string, error) {
		workshopScriptIDs(t, exe, args)
		e.WriteMod(elsewhere, testkit.Sample("linked.mod9101", "Linked 9101"))
		right := strings.ToLower(filepath.Join(args[1], "steamapps", "workshop", "content", "294100", "9102"))
		return "Success. Downloaded item 9101 to \"" + elsewhere + "\" (100 bytes)\nSuccess. Downloaded item 9102 to \"" + right + "\" (100 bytes)", nil
	}
	op, err := e.App.UpdateSubscriptions([]string{subs["9101"].Ref, subs["9102"].Ref}, false)
	if err == nil || !strings.Contains(err.Error(), elsewhere) {
		t.Fatalf("want the other folder named: %v", err)
	}
	for _, it := range op.Items {
		switch it.Record.WorkshopID {
		case "9101":
			if !strings.HasPrefix(it.Result, "failed: SteamCMD put it in ") || it.To != "" {
				t.Fatalf("9101: %+v", it)
			}
		case "9102":
			if it.Result != "downloaded with SteamCMD" {
				t.Fatalf("9102 landed where asked: %+v", it)
			}
		}
	}
	ss, err := e.App.Subscriptions()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range ss {
		if s.Record.WorkshopID == "9101" && s.Record.Installed != before.Installed {
			t.Fatalf("the copy that was not updated is recorded as updated: %q -> %q", before.Installed, s.Record.Installed)
		}
	}
}
