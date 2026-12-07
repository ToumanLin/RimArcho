package view_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/modchanges"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// #57: an author who edits only the Workshop page moves Steam's time_updated, not the
// content manifest. The rescan records the new time on the same snapshot, and the update
// check reads the manifest, so the copy never waits for an update Steam will not download.
func TestWorkshopPageEditIsNoUpdate(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("1001", testkit.Sample("tester.pageedit", "Page edit"))
	t0 := e.Now().Unix()
	e.SetTimeUpdated("1001", t0)
	e.AddEnv(false)
	e.MustRun("scan")
	mod := func() *store.Mod {
		t.Helper()
		ix, err := e.App.Index()
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range ix.Mods {
			if m.WorkshopID() == "1001" {
				return m
			}
		}
		t.Fatal("workshop copy missing")
		return nil
	}
	before := mod()
	if before.ACFTimeUpdated != t0 || before.ACFManifest == "" {
		t.Fatalf("first scan: time %d manifest %q", before.ACFTimeUpdated, before.ACFManifest)
	}

	// The page edit: Steam rewrites the ACF with a later time, same manifest.
	e.Advance(24 * time.Hour)
	t1 := e.Now().Unix()
	e.SetTimeUpdated("1001", t1)
	e.MustRun("scan")
	after := mod()
	if after.SnapID != before.SnapID || after.ACFTimeUpdated != t1 {
		t.Fatalf("rescan: snapshot %d → %d, time %d (want same snapshot, time %d)", before.SnapID, after.SnapID, after.ACFTimeUpdated, t1)
	}
	if n := e.App.Store.UpdatesSince(after.ID, time.Unix(0, 0)); n != 0 {
		t.Fatalf("page edit recorded as %d updates", n)
	}

	// Steam's details: the page edited again since, same manifest; then a real update.
	latest, manifest := t1+3600, `"`+after.ACFManifest+`"`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"response":{"publishedfiledetails":[{"publishedfileid":"1001","result":1,"time_updated":%d,"hcontent_file":%s}]}}`, latest, manifest)
	}))
	defer server.Close()
	e.App.SteamAPI = server.URL
	pending := func() int {
		t.Helper()
		if err := e.App.CheckSubscriptionSource(app.LibWorkshop); err != nil {
			t.Fatal(err)
		}
		st, err := e.App.Loadout()
		if err != nil {
			t.Fatal(err)
		}
		p, err := view.BuildSubscriptions(e.App, st, modchanges.Opts{})
		if err != nil {
			t.Fatal(err)
		}
		return len(p.Pending)
	}
	if n := pending(); n != 0 {
		t.Fatalf("same manifest, newer page: %d pending", n)
	}
	manifest = after.ACFManifest // some answers carry the ID as a bare number
	if n := pending(); n != 0 {
		t.Fatalf("same manifest as a number: %d pending", n)
	}
	manifest = `"1234567890123456789"`
	if n := pending(); n != 1 {
		t.Fatalf("new manifest: %d pending, want 1", n)
	}
	// A check saved before manifests were kept, or an answer without one: the times decide.
	manifest = `""`
	if n := pending(); n != 1 {
		t.Fatalf("no manifest, newer time: %d pending, want 1", n)
	}
	latest = t1
	if n := pending(); n != 0 {
		t.Fatalf("no manifest, same time: %d pending", n)
	}
}
