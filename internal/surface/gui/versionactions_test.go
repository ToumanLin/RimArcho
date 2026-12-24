//go:build windows || cgo

package gui

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestVersionActionTarget: only the selected instance can be replaced.
// Current may be copied, never replaced. A Steam subscription must be
// enabled for replacement; a managed copy need not be (16 §4.2).
func TestVersionActionTarget(t *testing.T) {
	e := testkit.New(t)
	e.AddWorkshop("5100", testkit.Sample("test.timeline", "Timeline"))
	e.SetManifest("5100", 81)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(true)
	e.MustRun("scan")
	keep := false
	pin, err := e.App.PinWith("ws:5100", app.PinOpts{Swap: &keep})
	if err != nil {
		t.Fatal(err)
	}
	local, err := e.App.PinWith("ws:5100", app.PinOpts{Swap: &keep, IntoMods: true})
	if err != nil {
		t.Fatal(err)
	}
	e.WriteFile(filepath.Join(pin.Copy.Dir, scan.OriginFile), `{"workshop_id":"5100","workshop_manifest":"77"}`)
	writeTimelineIndex(t, e, app.WorkshopHistoryPage{Item: "5100", Current: "99", Fetched: e.Now(), Total: 1,
		Rows: []app.WorkshopRevision{{Manifest: "99", Updated: e.Now(), Current: true}}})
	s := newAPI(e.App)
	t.Cleanup(s.Close)
	for _, id := range []string{pin.From.ID, pin.CopyMod.ID, local.CopyMod.ID} {
		p, err := s.WorkshopTimeline(id, 0, false)
		if err != nil || p.SourceID != id || p.Latest != "99" || p.Current == p.Latest || p.Steam != (id == pin.From.ID) || p.InPlan {
			t.Fatalf("timeline: %+v %v", p, err)
		}
		v := VersionTarget{Item: p.Item, Env: p.Env, Current: p.Current, SourceID: id, Plan: p.Plan, Steam: p.Steam}
		if p.CanPause {
			t.Fatalf("RimArcho does not update %s by itself: %+v", id, p)
		}
		older := p
		older.WorkshopHistoryPage.Current = "77"
		older.Fetched = p.Fetched.Add(-time.Minute)
		s.noteWorkshopLatest(&older)
		if seen := s.workshopLatest.Load(); seen == nil || seen.manifest != "99" {
			t.Fatal("late response displaced upstream latest")
		}
		if p.Current != "" {
			if err := versionSource(e.App, id, p.SourceRef, p.Current, v, false); err != nil {
				t.Fatal("copy Current", err)
			}
		}
		if err := versionSource(e.App, id, p.SourceRef, "99", v, true); (err != nil) != p.Steam {
			t.Fatalf("inactive steam=%t: %v", p.Steam, err)
		}
		for _, invalid := range []string{p.Current, "", "0", "099", "-1", "latest", "99 --switch", "18446744073709551615"} {
			if _, err := s.DownloadWorkshopVersion(id, p.SourceRef, invalid, v, true); err == nil {
				t.Fatalf("accepted %q", invalid)
			}
		}
		for _, change := range []func(*VersionTarget){
			func(x *VersionTarget) { x.Plan++ }, func(x *VersionTarget) { x.Env = "other" },
			func(x *VersionTarget) { x.SourceID = "other" }, func(x *VersionTarget) { x.Item = "5200" },
			func(x *VersionTarget) { x.Current = "88" }, func(x *VersionTarget) { x.Steam = !x.Steam },
		} {
			stale := v
			change(&stale)
			if err := versionSource(e.App, id, p.SourceRef, "99", stale, false); err == nil {
				t.Fatalf("accepted stale view %+v", stale)
			}
		}
	}
	// A SteamCMD copy whose updates run again may choose its installed version once more, to
	// pause them; not while they are paused (11 §1).
	dir := filepath.Join(e.SteamCMD, "5300")
	e.WriteMod(dir, testkit.Sample("test.again", "Again"))
	if err := subscribe.Write(dir, &subscribe.Record{Kind: "steamcmd", WorkshopID: "5300", ConnectorManifest: "77", Installed: "x", InstalledAt: e.Now()}); err != nil {
		t.Fatal(err)
	}
	e.MustRun("scan")
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	again := ix.ModAt(dir).ID
	writeTimelineIndex(t, e, app.WorkshopHistoryPage{Item: "5300", Current: "99", Fetched: e.Now(), Total: 1,
		Rows: []app.WorkshopRevision{{Manifest: "99", Updated: e.Now(), Current: true}}})
	page, err := s.WorkshopTimeline(again, 0, false)
	if err != nil || !page.CanPause || page.Current != "77" {
		t.Fatalf("SteamCMD copy: %+v %v", page, err)
	}
	target := VersionTarget{Item: page.Item, Env: page.Env, Current: page.Current, SourceID: again, Plan: page.Plan, Steam: page.Steam}
	if got, err := s.DownloadWorkshopVersion(again, page.SourceRef, "77", target, true); err != nil || got != again || !e.App.WorkshopUpdatesPaused(again) {
		t.Fatalf("choose the installed version again: %q %v", got, err)
	}
	if _, err := s.DownloadWorkshopVersion(again, page.SourceRef, "77", target, true); err == nil {
		t.Fatal("chose a version already paused")
	}
	// the open page keeps what it read: Resume on it offers the version again without a new read
	if page, err := s.WorkshopTimeline(again, 0, false); err != nil || !page.CanPause {
		t.Fatalf("read while paused: %+v %v", page, err)
	}
	// A pause follows the instance, not every copy sharing item 5100.
	id := pin.CopyMod.ID
	if err := e.App.Store.SetMeta("workshop:paused:"+id, "77"); err != nil {
		t.Fatal(err)
	}
	copies, err := s.ModCopies(id)
	if err != nil || !copies.Paused[id] || copies.Paused[pin.From.ID] {
		t.Fatalf("pause: %+v %v", copies, err)
	}
	p, err := s.WorkshopTimeline(id, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if s.ResumeWorkshopUpdates(pin.From.ID, p.SourceRef) == nil || !e.App.WorkshopUpdatesPaused(id) {
		t.Fatal("resumed wrong copy")
	}
	if err := s.ResumeWorkshopUpdates(id, p.SourceRef); err != nil || e.App.WorkshopUpdatesPaused(id) {
		t.Fatalf("resume: %v", err)
	}
}
