//go:build windows || cgo

package gui

import (
	"crypto/sha256"
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule16WorkshopActivity keeps old item-only events shared and separates
// new events by the full instance ID and environment, not the label (16 §4.2).
func TestRule16WorkshopActivity(t *testing.T) {
	rows := []oplog.Row{{Target: "workshop:8100", Detail: "legacy"}, {Target: "workshop:81001"}, {Target: "workshop:8100", EnvID: "other"}}
	ids := []string{"one", "one-more", "three"}
	for _, id := range ids {
		rows = append(rows, oplog.Row{Target: app.WorkshopActivityTarget("8100", id), Detail: id, EnvID: "here", Op: oplog.WorkshopCheck})
	}
	for _, id := range ids {
		got := copyEvents(rows, "here", id, map[string]bool{"8100": true})
		if len(got) != 2 || !got[0].Shared || got[0].Detail != "legacy" || got[1].Shared || got[1].Detail != id {
			t.Fatalf("%s: %+v", id, got)
		}
	}
}

// TestRule11WorkshopTimelineCopy: a shared history does not imply a shared
// installed manifest. The viewed copy, active list and remote latest remain
// distinct even in cached search results (11 §1, 16 §4.2).
func TestRule11WorkshopTimelineCopy(t *testing.T) {
	e := testkit.New(t)
	e.AddWorkshop("5100", testkit.Sample("test.timeline", "Timeline"))
	e.SetManifest("5100", 81)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "test.timeline")
	e.AddEnv(false)
	e.MustRun("scan")
	keep := false
	backup, err := e.App.PinWith("ws:5100", app.PinOpts{Swap: &keep})
	if err != nil {
		t.Fatal(err)
	}
	local, err := e.App.PinWith("ws:5100", app.PinOpts{Swap: &keep, IntoMods: true})
	if err != nil {
		t.Fatal(err)
	}
	origin := filepath.Join(backup.Copy.Dir, scan.OriginFile)
	e.WriteFile(origin, `{"workshop_id":"5100","workshop_manifest":"77"}`)
	index := app.WorkshopHistoryPage{Item: "5100", Current: "99", Fetched: e.Now(), Total: 1,
		Rows: []app.WorkshopRevision{{Manifest: "99", Updated: e.Now(), Current: true}}}
	writeTimelineIndex(t, e, index)
	api := newAPI(e.App)
	t.Cleanup(api.Close)
	check := func(p WorkshopTimelinePage, err error, current string) {
		t.Helper()
		if err != nil || p.Item != "5100" || p.Current != current || p.Active != "81" || p.ActiveRef == "" || !p.Cached || p.CurrentRow != nil {
			t.Fatalf("want current %q, active 81: %+v %v", current, p, err)
		}
		b, err := json.Marshal(p)
		var wire app.WorkshopHistoryPage
		if err != nil || json.Unmarshal(b, &wire) != nil || wire.Current != current || len(wire.Rows) != 1 || !wire.Rows[0].Current {
			t.Fatalf("copy or latest lost on wire: %s (%v)", b, err)
		}
	}
	for id, current := range map[string]string{backup.From.ID: "81", backup.CopyMod.ID: "77", local.CopyMod.ID: ""} {
		page, err := api.WorkshopTimeline(id, 0, false)
		check(page, err, current)
		if page.CopyDir != e.App.LockDir() {
			t.Fatalf("copy destination: %q", page.CopyDir)
		}
		if !slices.Contains(page.Installed, "77") || !slices.Contains(page.Installed, "81") {
			t.Fatal(page.Installed)
		}
		all, err := api.WorkshopSearchIndex(id)
		check(all, err, current)
	}
	e.WriteFile(origin, `{"workshop_id":"5100","workshop_manifest":"0"}`)
	page, err := api.WorkshopTimeline(backup.CopyMod.ID, 0, false)
	check(page, err, "")
	// Two different item histories cannot supply an origin for a plain
	// sibling. Neither one may donate a version to the viewed folder.
	e.WriteFile(origin, `{"workshop_id":"5200","workshop_manifest":"78"}`)
	if _, err := api.WorkshopTimeline(local.CopyMod.ID, 0, false); err == nil {
		t.Fatal("picked a shared origin in a mixed lineage")
	}
	e.WriteFile(scan.ACFPathFor(e.Workshop), `"AppWorkshop" {
		"appid" "294100"
		"WorkshopItemsInstalled" { "5100" { "manifest" "18446744073709551615" } }
		"WorkshopItemDetails" { "5100" { "latest_manifest" "99" } }
	}`)
	page, err = api.WorkshopTimeline(backup.From.ID, 0, false)
	if err != nil || page.Current != "" || page.Active != "" || len(page.Installed) != 0 {
		t.Fatalf("invalid manifest or latest used as evidence: %+v %v", page, err)
	}
}

func writeTimelineIndex(t *testing.T, e *testkit.Env, index app.WorkshopHistoryPage) {
	t.Helper()
	data, err := json.Marshal(index)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	e.WriteFile(filepath.Join(e.Home, "cache", "workshop-history", index.Item, "index-v1.bin"), string(sum[:])+string(data))
}

// TestRule11WorkshopTimelineOffPage: only the first page supplements a missing
// copy with its newest indexed occurrence, preserving change offsets (11 §1, 16 §4.2).
func TestRule11WorkshopTimelineOffPage(t *testing.T) {
	e := testkit.New(t)
	e.AddWorkshop("5100", testkit.Sample("test.timeline", "Timeline"))
	e.SetManifest("5100", 81)
	e.AddEnv(false)
	e.MustRun("scan")
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	m, err := ix.ResolveOne("ws:5100")
	if err != nil {
		t.Fatal(err)
	}
	api := newAPI(e.App)
	t.Cleanup(api.Close)
	index := app.WorkshopHistoryPage{Item: "5100", Current: "99", Fetched: e.Now(), Total: 65, Rows: make([]app.WorkshopRevision, 65)}
	for i := range index.Rows {
		index.Rows[i].Updated = e.Now()
	}
	index.Rows[0].Manifest, index.Rows[0].Current = "99", true
	index.Rows[62].Manifest, index.Rows[62].Notes = "81", "newer"
	index.Rows[64].Manifest, index.Rows[64].Notes = "81", "older"
	writeTimelineIndex(t, e, index)
	p, err := api.WorkshopTimeline(m.ID, 0, false)
	if err != nil || p.CurrentRow == nil || p.CurrentRow.Manifest != "81" || p.CurrentRow.Notes != "newer" ||
		p.CurrentOffset != 60 || p.CurrentIndex != 2 || len(p.Rows) != 30 || p.Next != 30 || p.Total != 65 {
		t.Fatalf("first page: %+v %v", p, err)
	}
	last, err := api.WorkshopTimeline(m.ID, p.CurrentOffset, false)
	if err != nil || last.CurrentRow != nil || len(last.Rows) != 5 || last.Rows[p.CurrentIndex] != *p.CurrentRow || last.Next != 0 {
		t.Fatalf("target page: %+v %v", last, err)
	}
	all, err := api.WorkshopSearchIndex(m.ID)
	if err != nil || all.CurrentRow != nil || len(all.Rows) != 65 {
		t.Fatalf("search: %+v %v", all, err)
	}
	index.Rows[29].Manifest = "81"
	writeTimelineIndex(t, e, index)
	p, err = api.WorkshopTimeline(m.ID, 0, false)
	if err != nil || p.CurrentRow != nil || p.CurrentOffset != 0 || p.CurrentIndex != 0 {
		t.Fatalf("duplicate: %+v %v", p, err)
	}
}

// A Mod's version history is a page read: a test run that holds the list in another process
// does not block it (VM round 13: the details said for a quarter of an hour that a run was going).
func TestWorkshopTimelineWhileListHeld(t *testing.T) {
	e := testkit.New(t)
	e.AddWorkshop("5100", testkit.Sample("test.timeline", "Timeline"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "test.timeline")
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("status")
	writeTimelineIndex(t, e, app.WorkshopHistoryPage{Item: "5100", Current: "99", Fetched: e.Now(), Total: 1,
		Rows: []app.WorkshopRevision{{Manifest: "99", Updated: e.Now(), Current: true}}})
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	id := ""
	for _, m := range ix.ByID {
		if m.PackageID == "test.timeline" {
			id = m.ID
		}
	}
	api := newAPI(e.App)
	t.Cleanup(api.Close)
	lock, err := app.LockWorkspace(e.App.Home, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()
	if p, err := api.WorkshopTimeline(id, 0, false); err != nil || len(p.Rows) != 1 {
		t.Fatalf("history while the list is held: %+v %v", p, err)
	}
}
