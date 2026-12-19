package app_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 13 §1.3: an uninstall is one parent row in the operation log, and its recycle-bin moves
// and unlinked links are steps under it (their batch is the parent's id).
func TestRule13UninstallRowHoldsItsMoves(t *testing.T) {
	t.Parallel()
	f := uninstallFixture(t)
	f.run(t, app.UninstallOptions{})
	rows := opRows(t, f.Env)
	var parent *oplog.Row
	for i := range rows {
		if rows[i].Op == oplog.Uninstall && rows[i].Batch == 0 {
			parent = &rows[i]
		}
	}
	if parent == nil {
		t.Fatalf("no uninstall row: %+v", rows)
	}
	moves := 0
	for _, r := range rows {
		if r.ID <= parent.ID || r.Op != oplog.Trash && r.Op != oplog.LinkRemove {
			continue
		}
		moves++
		if r.Batch != parent.ID {
			t.Errorf("%s %s is not a step of the uninstall row %d (batch %d)", r.Op, r.Target, parent.ID, r.Batch)
		}
	}
	if moves == 0 {
		t.Fatalf("the uninstall wrote no move rows: %+v", rows)
	}
}

// 13 §1.3: a Workshop unsubscribe writes one workshop.unsubscribe row per item carrying
// Steam's own result: ok when Steam said ok, failed with Steam's answer otherwise.
func TestRule13UnsubscribeRowCarriesSteamResult(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	e.AddWorkshop("7100", testkit.Sample("tester.good", "Good"))
	e.AddWorkshop("7200", testkit.Sample("tester.bad", "Bad"))
	scanNow(t, e)
	steamDLL(e)
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	e.App.SteamWorker = func(dir string, args []string) (string, error) {
		var out []string
		for _, id := range args[1:] {
			if id == "7200" {
				out = append(out, steamworks.ItemLine(7200, "failed:15", steamworks.ItemSubscribed|steamworks.ItemInstalled))
			} else {
				out = append(out, steamworks.ItemLine(7100, "ok", 0))
			}
		}
		return strings.Join(append(out, steamworks.DoneLine(args[0], len(args)-1)), "\n"), nil
	}
	refs := []string{refID(t, e, "Good", source.Workshop), refID(t, e, "Bad", source.Workshop)}
	if _, err := e.App.Workshop(steamworks.Unsubscribe, refs, false); err != nil {
		t.Logf("unsubscribe: %v", err)
	}
	got := map[string]oplog.Row{}
	for _, r := range opRows(t, e) {
		if r.Op == oplog.Unsubscribe {
			got[r.Target] = r
		}
	}
	if r, ok := got[app.WorkshopActivityTarget("7100", refs[0])]; !ok || r.Result != oplog.OK || r.Subject != "Good" {
		t.Errorf("ok row: %+v", r)
	}
	if r, ok := got[app.WorkshopActivityTarget("7200", refs[1])]; !ok || r.Result != oplog.Failed || !strings.Contains(r.Detail, "Steam: failed:15") {
		t.Errorf("failed row: %+v", r)
	}
}
