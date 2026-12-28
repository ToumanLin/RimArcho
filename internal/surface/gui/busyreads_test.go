//go:build windows || cgo

package gui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// A Mod's versions, activity and details stay readable while a test run in another process
// holds the launch lock: they answered "busy: … this call needs the launch lock" or "no list"
// after five seconds (pre-release run of 2026-12-23).
func TestDetailReadsDuringTestRun(t *testing.T) {
	e := testkit.New(t)
	e.AddWorkshop("5100", testkit.Sample("test.timeline", "Timeline"))
	e.SetManifest("5100", 81)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "test.timeline")
	e.AddEnv(false)
	e.MustRun("scan")
	st, err := e.App.Loadout() // the list is stored
	if err != nil {
		t.Fatal(err)
	}
	id := ""
	for _, m := range st.Ix.ByID {
		if m.PackageID == "test.timeline" {
			id = m.ID
		}
	}
	writeTimelineIndex(t, e, app.WorkshopHistoryPage{Item: "5100", Current: "99", Fetched: e.Now(), Total: 1,
		Rows: []app.WorkshopRevision{{Manifest: "99", Updated: e.Now(), Current: true}}})
	api := newAPI(e.App)
	t.Cleanup(api.Close)
	// The record alone refuses every call that needs the lock while its process lives.
	b, _ := json.Marshal(app.LockHolder{Task: "a test run of plan:Colony", PID: os.Getppid(), Started: time.Now(), Until: time.Now().Add(time.Hour)})
	if err := os.WriteFile(filepath.Join(e.Home, "busy.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	if r, err := api.detachedReader(); err != nil {
		t.Fatal(err)
	} else {
		if _, err := r.Loadout(); err == nil {
			t.Error("the record does not hold the lock; this test checks nothing")
		}
		r.Close()
	}
	if p, err := api.WorkshopTimeline(id, 0, false); err != nil || p.Item != "5100" {
		t.Errorf("versions: %+v %v", p, err)
	}
	if _, err := api.Changes(false, id); err != nil {
		t.Errorf("activity: %v", err)
	}
	if r, err := api.Rules(); err != nil || len(r.Kinds) == 0 { // the editor's Load-order rules card
		t.Errorf("rules: %+v %v", r, err)
	}
	for _, c := range [][]string{{"group", "list"}, {"group", "topics", "--dry-run"}, {"list", "--active"}, {"rule", "list"}, {"status"}, {"loadout", "diff"}} {
		if out, code := e.Run(c...); code != 0 {
			t.Errorf("archo %v: %s", c, out)
		}
	}
	if _, err := api.Sections(id); err != nil {
		t.Errorf("details: %v", err)
	}
}
