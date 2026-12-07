package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// rule04Local returns the copy of name in the game's Mods folder.
func rule04Local(t *testing.T, e *testkit.Env, name string) *store.Mod {
	t.Helper()
	for _, m := range named(t, e, name) {
		if m.Kind == source.Local {
			return m
		}
	}
	t.Fatalf("no local copy of %q", name)
	return nil
}

// 04 §3: lineage split moves the Instance into a new group marked manual, copying the
// original's alias, Mod note and tags; the copy note stays with the Instance; user rules
// stay with the original group. lineage merge marks the moved Instances manual too.
func TestRule04SplitCopiesPlayerDataAndIsManual(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	src := e.AddWorkshop("3101", testkit.Sample("tester.fam", "Family"))
	e.CopyTree(src, filepath.Join(e.Game, "Mods", "Family Copy"))
	e.WriteMod(filepath.Join(e.Game, "Mods", "Other"), testkit.Sample("tester.other", "Other"))
	scanNow(t, e)
	local := rule04Local(t, e, "Family")
	orig := local.LineageID
	ix, _ := e.App.Index()
	ref, other := ix.Ref(local.ID), ix.Ref(one(t, e, "Other").ID)
	e.MustRun("alias", ref, "Fam")
	e.MustRun("note", ref, "family note")
	e.MustRun("tag", "add", ref, "favs")
	e.MustRun("note", ref, "copy note", "--copy")
	e.MustRun("rule", "add", "after", ref, other)
	e.MustRun("lineage", "split", ref)

	ix, _ = e.App.Index()
	m := ix.ByID[local.ID]
	if m.LineageID == orig || m.LineageBasis != identity.BasisManual {
		t.Fatalf("split: lineage %s basis %q, want a new manual one", m.LineageID, m.LineageBasis)
	}
	if m.Alias != "Fam" || m.Note != "family note" || len(m.Tags) != 1 || m.Tags[0] != "favs" {
		t.Fatalf("split group player data: alias %q note %q tags %v", m.Alias, m.Note, m.Tags)
	}
	en, _ := e.App.Env()
	notes, err := e.App.Store.CopyNotes(en.GameID, m.ID)
	if err != nil || notes[m.ID] == nil || notes[m.ID].Text != "copy note" {
		t.Fatalf("copy note after split: %+v (%v)", notes[m.ID], err)
	}
	rules, err := e.App.Store.Rules(en.ID)
	if err != nil || len(rules) != 1 || rules[0].A != orig {
		t.Fatalf("rules %+v (%v), want the rule on the original group %s", rules, err, orig)
	}

	e.MustRun("lineage", "merge", ix.LRef(orig), ix.Ref(m.ID))
	ix, _ = e.App.Index()
	if m := ix.ByID[local.ID]; m.LineageID != orig || m.LineageBasis != identity.BasisManual {
		t.Fatalf("merge: lineage %s basis %q", m.LineageID, m.LineageBasis)
	}
}

// 04 §2.5: tombstone_days in config.toml sets the retention gc uses; gc --dry-run only
// counts.
func TestRule04GCRetentionAndDryRun(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	if err := os.WriteFile(filepath.Join(e.Home, "config.toml"), []byte("tombstone_days = 10\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.Open()
	a := filepath.Join(e.Game, "Mods", "A")
	e.WriteMod(a, testkit.Sample("tester.a", "Mod A"))
	scanNow(t, e)
	e.Remove(a)
	scanNow(t, e)
	e.Advance(9 * 24 * time.Hour)
	if out := e.MustRun("gc"); !strings.Contains(out, "removed 0 tombstones") {
		t.Fatalf("gc before 10 days:\n%s", out)
	}
	e.Advance(2 * 24 * time.Hour)
	if out := e.MustRun("gc", "--dry-run"); !strings.Contains(out, "1 tombstone") {
		t.Fatalf("gc --dry-run:\n%s", out)
	}
	if len(named(t, e, "Mod A")) != 1 {
		t.Fatal("gc --dry-run removed the tombstone")
	}
	if out := e.MustRun("gc"); !strings.Contains(out, "removed 1 tombstone") || len(named(t, e, "Mod A")) != 0 {
		t.Fatalf("gc after 10 days:\n%s", out)
	}
}

// 04 §1.3: a malformed About.xml still creates an Instance (the parse error recorded) and
// the scan goes on with the other folders.
func TestRule04MalformedAboutStillAnInstance(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	bad := filepath.Join(e.Game, "Mods", "Broken")
	e.WriteFile(filepath.Join(bad, "About", "About.xml"), "<ModMetaData><name>Broken</name><packageId>tester.broken")
	e.WriteMod(filepath.Join(e.Game, "Mods", "Fine"), testkit.Sample("tester.fine", "Fine"))
	scanNow(t, e)
	one(t, e, "Fine")
	found := false
	for _, m := range allMods(t, e) {
		if m.Kind == source.Local && m.Rel == "Broken" {
			found = true
		}
	}
	if !found {
		t.Fatal("no Instance for the malformed About.xml")
	}
}

// 04 §2.3: every event of one scan carries that scan's ID and references its before and
// after snapshots.
func TestRule04EventsShareScanAndSnapshots(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	m := testkit.Sample("tester.ev", "Events")
	dir := e.AddWorkshop("4402", m)
	scanNow(t, e)
	m.Name = "Events Renamed"
	e.WriteFile(filepath.Join(dir, "About", "About.xml"), m.AboutXML())
	sid := scanNow(t, e)
	evs := eventsOf(t, e, sid)
	if len(evs) < 2 {
		t.Fatalf("%d events, want updated and renamed", len(evs))
	}
	for _, ev := range evs {
		if ev.ScanID != sid || ev.Before == 0 || ev.After == 0 || ev.Before == ev.After {
			t.Fatalf("event %+v: want scan %d and distinct before/after snapshots", ev, sid)
		}
	}
}

// 04 §3: a Lineage's primary Instance is the first by live, then Workshop-type source,
// then earliest first_seen, then ID.
func TestRule04PrimaryInstanceOrder(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	ws := e.AddWorkshop("4403", testkit.Sample("tester.prim", "Primary"))
	e.CopyTree(ws, filepath.Join(e.Game, "Mods", "Prim A"))
	e.CopyTree(ws, filepath.Join(e.Game, "Mods", "Prim C"))
	scanNow(t, e)
	e.Advance(time.Hour)
	e.CopyTree(ws, filepath.Join(e.Game, "Mods", "Prim B"))
	scanNow(t, e)
	primary := func() *store.Mod {
		t.Helper()
		ix, err := e.App.Index()
		if err != nil {
			t.Fatal(err)
		}
		ms := named(t, e, "Primary")
		return ix.ByID[ix.Lineages[ms[0].LineageID].PrimaryID]
	}
	if p := primary(); p.Kind != source.Workshop {
		t.Fatalf("primary %s, want the Workshop copy", p.Rel)
	}
	var first []string
	for _, m := range named(t, e, "Primary") {
		if m.Rel == "Prim A" || m.Rel == "Prim C" {
			first = append(first, m.ID)
		}
	}
	if len(first) != 2 {
		t.Fatalf("setup: %d first-scan copies", len(first))
	}
	e.Remove(ws)
	scanNow(t, e)
	if p := primary(); p.ID != min(first[0], first[1]) {
		t.Fatalf("primary %s (%s), want the live first-seen copy with the lower ID", p.Rel, p.ID)
	}
}

// 04 §3: RimArcho never writes marker files into Workshop folders; a locked version gets
// its .rimarcho/origin.json in the copy.
func TestRule04NoMarkerInWorkshop(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("4404", testkit.Sample("tester.marker", "Marker"))
	e.AddEnv(false)
	scanNow(t, e)
	e.MustRun("pin", "ws:4404")
	if err := filepath.WalkDir(e.Workshop, func(p string, d os.DirEntry, err error) error {
		if err == nil && strings.EqualFold(d.Name(), ".rimarcho") {
			t.Errorf("marker folder in the Workshop folder: %s", p)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// 04 §2.4: answering same is refused once the candidate has been matched back (R1 or R2)
// and is live again; the two Instances stay apart.
func TestRule04SameRefusedWhenCandidateIsBack(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	dir := filepath.Join(e.Game, "Mods", "Gone")
	e.WriteMod(dir, testkit.Sample("tester.gone", "Gone"))
	scanNow(t, e)
	orig := one(t, e, "Gone")
	e.Move(dir, filepath.Join(e.Root, "Aside"))
	scanNow(t, e)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Elsewhere"), testkit.Sample("tester.renamed", "Gone"))
	scanNow(t, e)
	qs, _ := e.App.Store.Questions(mustEnv(t, e), false)
	if len(qs) != 1 || qs[0].CandidateID != orig.ID {
		t.Fatalf("questions = %+v", qs)
	}
	e.Move(filepath.Join(e.Root, "Aside"), dir) // R1 matches the tombstone back
	scanNow(t, e)
	if err := e.App.Store.ResolveSame(qs[0], e.Now()); err == nil || !strings.Contains(err.Error(), "live again") {
		t.Fatalf("same after the candidate came back: %v", err)
	}
	if ms := named(t, e, "Gone"); len(ms) != 2 {
		t.Fatalf("%d Instances named Gone, want 2", len(ms))
	}
}

// 04 §1.1: scan output gives per source the folder, Mod, residue, about-disabled, without
// About.xml and alias counts, and "no ACF" for a Workshop folder without one.
func TestRule04ScanOutputCounts(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	e.AddWorkshop("4501", testkit.Sample("tester.sub", "Sub"))
	e.AddWorkshop("4502", testkit.Sample("tester.res", "Res"))
	e.Unsubscribe("4502")
	dis := e.AddWorkshop("4503", testkit.Sample("tester.dis", "Dis"))
	e.Move(filepath.Join(dis, "About", "About.xml"), filepath.Join(dis, "About", "About.xml.disabled"))
	e.MkdirAll(filepath.Join(e.Workshop, "4504", "Textures"))
	out := e.MustRun("scan")
	for _, w := range []string{"3 mods (4 folders, 1 residue, 1 about-disabled, 1 without About.xml)"} {
		if !strings.Contains(out, w) {
			t.Fatalf("scan output lacks %q:\n%s", w, out)
		}
	}
	e.Remove(scan.ACFPathFor(e.Workshop))
	if out := e.MustRun("scan"); !strings.Contains(out, "no ACF") {
		t.Fatalf("scan output without an ACF:\n%s", out)
	}
}
