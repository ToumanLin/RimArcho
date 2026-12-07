package app_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// rule12w3faWorldSaves writes the saves and reads them all in full (12 §1.7 L1), then lists.
func rule12w3faWorldSaves(t *testing.T, saves map[string]testkit.SaveSpec) *app.SaveList {
	t.Helper()
	e := testkit.New(t)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	for name, s := range saves {
		e.WriteSave(name, s)
	}
	l, err := e.App.ListSaves()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.IndexSaves(l.IndexOrder(nil), nil); err != nil {
		t.Fatal(err)
	}
	if l, err = e.App.ListSaves(); err != nil {
		t.Fatal(err)
	}
	return l
}

// TestRule12W3FASettleKeepsNamesOfUnreadFolder: SettleColonyNames removes a name no colony
// answers to only in a folder that was read; a Saves folder that is missing for now (a
// drive not plugged in) keeps its names (12 §4.1).
func TestRule12W3FASettleKeepsNamesOfUnreadFolder(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	folders, err := e.App.SaveFolders()
	if err != nil || len(folders) == 0 {
		t.Fatalf("folders %v %v", folders, err)
	}
	if _, err := os.Stat(folders[0].Dir); !os.IsNotExist(err) {
		t.Fatalf("the Saves folder should be missing: %v", err)
	}
	key := env.PathKey(folders[0].Dir) + "|name:gone"
	if err := e.App.Store.SetColonyName(key, "Kept"); err != nil {
		t.Fatal(err)
	}
	l, err := e.App.ListSaves()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := e.App.SettleColonyNames(l); err != nil || n != 0 {
		t.Fatalf("settled %d, %v", n, err)
	}
	if names, _ := e.App.Store.ColonyNames(); names[key] != "Kept" {
		t.Fatalf("names after settling: %v", names)
	}
}

// TestRule12W3FARenameToSavesOwnNameClears: renaming a colony to its saves' own name
// clears the name kept for it, as an empty name does (12 §4.1).
func TestRule12W3FARenameToSavesOwnNameClears(t *testing.T) {
	t.Parallel()
	e := savesFixture(t)
	tundra := func() *app.Colony {
		t.Helper()
		l, err := e.App.ListSaves()
		if err != nil {
			t.Fatal(err)
		}
		s, err := l.Find("Tundra")
		if err != nil {
			t.Fatal(err)
		}
		return s.Colony
	}
	if err := e.App.RenameColony(tundra(), "North Base"); err != nil {
		t.Fatal(err)
	}
	if err := e.App.RenameColony(tundra(), "Tundra"); err != nil {
		t.Fatal(err)
	}
	if names, _ := e.App.Store.ColonyNames(); len(names) != 0 {
		t.Fatalf("names kept after renaming to the saves' own name: %v", names)
	}
	// A colony never renamed: its own name stores nothing either.
	if err := e.App.RenameColony(tundra(), "Tundra"); err != nil {
		t.Fatal(err)
	}
	if names, _ := e.App.Store.ColonyNames(); len(names) != 0 {
		t.Fatalf("names kept: %v", names)
	}
}

// TestRule12W3FAColonyNamedAfterNewestFaction: a world colony is named after the newest
// read save's player faction, not an older one's (12 §4.1).
func TestRule12W3FAColonyNamedAfterNewestFaction(t *testing.T) {
	t.Parallel()
	now := time.Now()
	w := testkit.SaveSpec{Mods: []string{"ludeon.rimworld"}, World: "Ennawrin", Seed: "hollow", PRV: 3}
	older, newer := w, w
	older.Faction, older.ModTime = "Old Name", now.Add(-3*time.Hour)
	newer.Faction, newer.ModTime = "New Name", now.Add(-1*time.Hour)
	// The older save lists first by file name, so only the time decides.
	l := rule12w3faWorldSaves(t, map[string]testkit.SaveSpec{"Alpha.rws": older, "Zeta.rws": newer})
	if len(l.Colonies) != 1 || l.Colonies[0].Name != "New Name" {
		for _, c := range l.Colonies {
			t.Logf("colony %q by %s, %d saves", c.Name, c.By, len(c.Saves))
		}
		t.Fatal("want one colony named after the newest save's faction")
	}
}

// TestRule12W3FAColonyNamedAfterWorldWithoutFaction: a world colony whose saves name no
// player faction is named after the world (12 §4.1).
func TestRule12W3FAColonyNamedAfterWorldWithoutFaction(t *testing.T) {
	t.Parallel()
	w := testkit.SaveSpec{Mods: []string{"ludeon.rimworld"}, World: "Ennawrin", Seed: "hollow", PRV: 3,
		ModTime: time.Now().Add(-time.Hour)}
	l := rule12w3faWorldSaves(t, map[string]testkit.SaveSpec{"First.rws": w})
	if len(l.Colonies) != 1 || l.Colonies[0].By != "world" || l.Colonies[0].Name != "Ennawrin" {
		for _, c := range l.Colonies {
			t.Logf("colony %q by %s", c.Name, c.By)
		}
		t.Fatal("want one world colony named after the world")
	}
}

// rule12w3faCheck lists the saves and checks the named one.
func rule12w3faCheck(t *testing.T, e *testkit.Env, name string) *app.SaveCheck {
	t.Helper()
	l, err := e.App.ListSaves()
	if err != nil {
		t.Fatal(err)
	}
	s, err := l.Find(name)
	if err != nil {
		t.Fatal(err)
	}
	c, err := e.App.CheckSave(s)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// TestRule12W3FANotInstalledLocalModMakesList: a Mod in the save that is not installed and
// has no Workshop id cannot be subscribed to: its row's fix is Make a list (12 §4.3).
func TestRule12W3FANotInstalledLocalModMakesList(t *testing.T) {
	t.Parallel()
	e := savesFixture(t)
	e.WriteSave("Local.rws", testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "tester.alpha", "tester.beta", "local.gone"},
		ModTime: e.Now().Add(-5 * time.Minute)})
	c := rule12w3faCheck(t, e, "Local")
	for _, is := range c.Issues {
		if is.Kind != app.IssueNotInstalled {
			continue
		}
		if len(is.Mods) != 1 || is.Mods[0].PackageID != "local.gone" || is.Level != app.LevelWarning ||
			len(is.Fixes) != 1 || is.Fixes[0].Action != app.FixNewList {
			t.Fatalf("not-installed row: %+v", is)
		}
		return
	}
	t.Fatalf("no not-installed row: %+v", c.Issues)
}

// TestRule12W3FAClassMissingRowPerDefiningMod: classes the save names that nothing loaded
// defines and no Mod row explains are error rows split by the installed Mod defining them,
// the classes no installed Mod defines in a row of their own (12 §4.3).
func TestRule12W3FAClassMissingRowPerDefiningMod(t *testing.T) {
	t.Parallel()
	e := ownersFixture(t)
	e.MustRun("disable", "tester.kurin")
	e.WriteSave("Classes.rws", testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "tester.alpha"},
		Body: `<components><li Class="ModA.CompBroken" /><li Class="Gone.Thing" /></components>`, ModTime: e.Now().Add(-time.Minute)})
	if err := e.App.RunSavesIndex("", nil, nil); err != nil {
		t.Fatal(err)
	}
	got := issueKinds(checkNamed(t, e, "Classes"))
	want := []string{"error class-missing tester.kurin [ModA.CompBroken]", "error class-missing [Gone.Thing]"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("rows %q, want %q", got, want)
	}
}

// TestRule12W3FASameModsMatchKeepsOrder: rule 3 matches a save to a plan only when its
// Mods are exactly a version's, in the same order; the same Mods in another order match
// nothing (12 §4.2).
func TestRule12W3FASameModsMatchKeepsOrder(t *testing.T) {
	t.Parallel()
	e := savesFixture(t)
	e.WriteSave("Reordered.rws", testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "tester.beta", "tester.alpha"},
		ModTime: e.Now().Add(-150 * time.Minute)}) // before the fixture's launch: rule 2 does not apply
	l, err := e.App.ListSaves()
	if err != nil {
		t.Fatal(err)
	}
	if s, err := l.Find("Reordered"); err != nil || s.Match != "" {
		t.Fatalf("reordered save matched %q (%v)", s.Match, err)
	}
	if s, err := l.Find("Tundra"); err != nil || s.Match != app.MatchMods {
		t.Fatalf("same-order save matched %q (%v)", s.Match, err)
	}
}

// TestRule12W3FAChangesIgnoreSteamSuffix: the changes against the list compare packageIds
// without the Workshop copy's _steam suffix: a save's Mod the list has as <id>_steam is in
// the list (12 §4.3).
func TestRule12W3FAChangesIgnoreSteamSuffix(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Delta"), testkit.Sample("tester.delta_steam", "Delta"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.delta_steam")
	e.AddEnv(false)
	e.MustRun("scan")
	e.RecordLaunch(e.Now().Add(-time.Hour))
	e.WriteSave("Delta.rws", testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "tester.delta"}, ModTime: e.Now().Add(-5 * time.Minute)})
	c := rule12w3faCheck(t, e, "Delta")
	if c.Save.Plan == nil {
		t.Fatalf("the save matched no list (%q)", c.Save.Match)
	}
	for _, m := range c.Mods {
		if !m.InList {
			t.Fatalf("%s is not in the list: %+v", m.PackageID, c.Mods)
		}
	}
	if len(c.ListOnly) != 0 {
		t.Fatalf("only in the list: %+v", c.ListOnly)
	}
}

// TestRule12W3FAFixDisablesAdded: saves fix --disable-added disables the list's Mods the
// save lacks, in the same reversible edit (12 §4.4).
func TestRule12W3FAFixDisablesAdded(t *testing.T) {
	t.Parallel()
	e := savesFixture(t)
	e.WriteSave("Short.rws", testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "tester.alpha"}, ModTime: e.Now().Add(-5 * time.Minute)})
	c := rule12w3faCheck(t, e, "Short")
	if len(c.ListOnly) != 1 || c.ListOnly[0].PackageID != "tester.beta" {
		t.Fatalf("only in the list before: %+v", c.ListOnly)
	}
	r, err := e.App.FixSave(c.Save, app.SaveFixOptions{DisableAdded: true}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Disable) != 1 || r.Edit == nil {
		t.Fatalf("fix: disable %+v edit %+v", r.Disable, r.Edit)
	}
	if c := rule12w3faCheck(t, e, "Short"); len(c.ListOnly) != 0 {
		t.Fatalf("only in the list after the fix: %+v", c.ListOnly)
	}
}

// TestRule12W3FABackupFolderLocalTime: a backup's time folder is the local time,
// YYYYMMDD-HHMMSS, not UTC (12 §4.4).
func TestRule12W3FABackupFolderLocalTime(t *testing.T) {
	t.Parallel()
	e := savesFixture(t)
	e.App.Loc = time.FixedZone("Far East", 9*3600)
	s, _, err := e.App.FindSave("Tundra")
	if err != nil {
		t.Fatal(err)
	}
	r, err := e.App.BackupSaves([]*app.Save{s}, false, "")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := filepath.Base(r.Dir), e.Now().In(e.App.Loc).Format("20060102-150405"); got != want {
		t.Fatalf("time folder %s, want %s", got, want)
	}
}

// TestRule12W3FATokenCoversSizeAndTime: a preview's token binds each save's size and its
// modification time: a confirmation after either alone changed is refused (12 §4.4).
func TestRule12W3FATokenCoversSizeAndTime(t *testing.T) {
	t.Parallel()
	for _, change := range []string{"time", "size"} {
		t.Run(change, func(t *testing.T) {
			t.Parallel()
			e := savesFixture(t)
			s, _, err := e.App.FindSave("Tundra")
			if err != nil {
				t.Fatal(err)
			}
			p, err := e.App.BackupSaves([]*app.Save{s}, false, "")
			if err != nil {
				t.Fatal(err)
			}
			fi, err := os.Stat(s.Path)
			if err != nil {
				t.Fatal(err)
			}
			at := fi.ModTime()
			if change == "size" {
				b, _ := os.ReadFile(s.Path)
				e.WriteFile(s.Path, string(b)+"\n")
			} else {
				at = at.Add(-time.Minute)
			}
			if err := os.Chtimes(s.Path, at, at); err != nil {
				t.Fatal(err)
			}
			if _, err := e.App.BackupSaves([]*app.Save{s}, true, p.Token); !errors.Is(err, app.ErrPreviewChanged) {
				t.Fatalf("confirmed after the %s changed: %v", change, err)
			}
		})
	}
}

// TestRule12W3FANoListQuickFixMakesList: a save that matches no list gets Make a list as
// its quick fix (12 §4.3).
func TestRule12W3FANoListQuickFixMakesList(t *testing.T) {
	t.Parallel()
	e := savesFixture(t)
	e.WriteSave("Stray.rws", testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "tester.alpha"},
		ModTime: e.Now().Add(-150 * time.Minute)}) // before the fixture's launch, Mods of no version
	c := rule12w3faCheck(t, e, "Stray")
	if c.Save.Match != "" || !c.Has(app.IssueNoList) {
		t.Fatalf("match %q issues %+v", c.Save.Match, c.Issues)
	}
	if c.Quick == nil || c.Quick.Action != app.FixNewList {
		t.Fatalf("quick fix %+v", c.Quick)
	}
}

// TestRule12W3FAMissingDLCCopiesEvenIgnored: a pack launched without DLC it needs copies
// its newest save at the start even when the player ignored the pack's warnings: missing
// DLC always counts (12 §4.4).
func TestRule12W3FAMissingDLCCopiesEvenIgnored(t *testing.T) {
	t.Parallel()
	e := packEnv(t)
	e.MustRun("disable", "pkg:gone.mod")
	e.MustRun("pack", "build", "dlcpack")
	p, err := e.App.ReadPack("dlcpack")
	if err != nil {
		t.Fatal(err)
	}
	p.Entries = append(p.Entries, app.PackEntry{PackageID: "ludeon.rimworld.biotech", Name: "Biotech", Official: true})
	b, _ := json.Marshal(p)
	dir := filepath.Join(e.App.PacksDir(), "dlcpack")
	e.WriteFile(filepath.Join(dir, "pack.json"), string(b))
	e.WriteFile(filepath.Join(dir, "userdata", "Saves", "Colony.rws"), "<savegame/>")
	e.MustRun("config", "set", "saves.launch_copy", "off")
	e.MustRun("pack", "ignore", "dlcpack")
	e.MustRun("pack", "launch", "dlcpack")
	if !rule12Copied(e) {
		t.Fatal("the pack's save was not copied")
	}
}

// rule12w3fbOwnersPlus is ownersFixture with two more enabled Mods: Teahouse, which also
// defines KurinTea, and Kurin Plus, which also defines Kurin_Race.
func rule12w3fbOwnersPlus(t *testing.T) *testkit.Env {
	e := ownersFixture(t)
	e.AddWorkshop("3000000011", testkit.Mod{PackageID: "tester.teahouse", Name: "Teahouse", Files: map[string]string{
		"Defs/Tea.xml": "<Defs><ThingDef><defName>KurinTea</defName></ThingDef></Defs>\n"}})
	e.AddWorkshop("3000000012", testkit.Mod{PackageID: "tester.kurinplus", Name: "Kurin Plus", Files: map[string]string{
		"Defs/Race.xml": "<Defs><ThingDef><defName>Kurin_Race</defName></ThingDef></Defs>\n"}})
	e.MustRun("scan")
	e.MustRun("enable", "pkg:tester.teahouse", "pkg:tester.kurinplus")
	e.MustRun("analyze")
	return e
}

func rule12w3fbOwnsOf(c *app.SaveCheck, pkg string) *app.SaveOwned {
	for _, is := range c.Issues {
		for _, m := range is.Mods {
			if m.PackageID == pkg {
				return is.Owns
			}
		}
	}
	return nil
}

// 12 §4.6: a missing Mod owns only what nothing the list loads provides: a Def another
// loaded Mod also defines is not the missing Mod's.
func TestRule12W3FBOwnsNothingTheListProvides(t *testing.T) {
	t.Parallel()
	e := rule12w3fbOwnersPlus(t)
	spec := testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "tester.alpha", "tester.kurin", "tester.teahouse"}, Faction: "New Arrivals", Body: kurinBody}
	writeOwnersSave(t, e, "Foxes.rws", spec)
	if err := e.App.RunSavesIndex("", nil, nil); err != nil {
		t.Fatal(err)
	}
	e.MustRun("disable", "tester.kurin")
	e.RecordLaunch(e.Now().Add(-30 * time.Minute))
	o := rule12w3fbOwnsOf(checkNamed(t, e, "Foxes"), "tester.kurin")
	if o == nil || len(o.Factions) == 0 {
		t.Fatalf("disabled Kurin owns %+v", o)
	}
	for _, d := range o.Defs {
		if slices.Contains(d.Names, "KurinTea") {
			t.Fatalf("Kurin owns KurinTea, which the loaded Teahouse provides: %+v", o.Defs)
		}
	}
}

// 12 §4.6: of several Mods with rows defining a Def, the last in the save's order owns it.
func TestRule12W3FBLastDefinerInSaveOrderOwns(t *testing.T) {
	t.Parallel()
	e := rule12w3fbOwnersPlus(t)
	spec := testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "tester.alpha", "tester.kurinplus", "tester.kurin"}, Faction: "New Arrivals", Body: kurinBody}
	writeOwnersSave(t, e, "Foxes.rws", spec)
	if err := e.App.RunSavesIndex("", nil, nil); err != nil {
		t.Fatal(err)
	}
	e.MustRun("disable", "tester.kurin", "tester.kurinplus")
	e.RecordLaunch(e.Now().Add(-30 * time.Minute))
	c := checkNamed(t, e, "Foxes")
	last, first := rule12w3fbOwnsOf(c, "tester.kurin"), rule12w3fbOwnsOf(c, "tester.kurinplus")
	if last == nil || len(last.Colonists) != 1 || last.Colonists[0].Race != "Kurin_Race" {
		t.Fatalf("Kurin, last in the save's order, owns %+v", last)
	}
	if first != nil && len(first.Colonists) > 0 {
		t.Fatalf("Kurin Plus, earlier in the save's order, owns colonists %+v", first.Colonists)
	}
}

// 12 §4.6: several Mods without facts each get, inferred, all of what nothing installed
// provides and say it may be the others', also when the save names no unknown class.
func TestRule12W3FBInferredDefsSharedAmongModsWithoutFacts(t *testing.T) {
	t.Parallel()
	e := ownersFixture(t)
	e.WriteSave("Hats.rws", testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "tester.alpha", "tester.zorr", "tester.yip"}, SteamIDs: []string{"", "3000000002", "3000000008", ""},
		Faction: "New Arrivals", Body: `<maps><li><uniqueID>0</uniqueID><things>
<thing Class="ThingWithComps"><def>ZorrHat</def><id>ZorrHat1</id></thing>
</things></li></maps>`})
	if err := e.App.RunSavesIndex("", []string{"Hats"}, nil); err != nil {
		t.Fatal(err)
	}
	c := checkNamed(t, e, "Hats")
	for _, pkg := range []string{"tester.zorr", "tester.yip"} {
		o := rule12w3fbOwnsOf(c, pkg)
		if o == nil || !o.Inferred || o.Among != 1 || len(o.Defs) != 1 || !slices.Contains(o.Defs[0].Names, "ZorrHat") {
			t.Fatalf("%s owns %+v", pkg, o)
		}
	}
}

// 12 §4.7: a Mod installed but without content facts for the game version is unchecked,
// not safe.
func TestRule12W3FBNeedsNoContentFactsUnchecked(t *testing.T) {
	t.Parallel()
	e := ownersFixture(t)
	e.AddWorkshop("3000000013", testkit.Mod{PackageID: "tester.late", Name: "Late", Files: map[string]string{
		"Defs/L.xml": "<Defs><HairDef><defName>LateBob</defName></HairDef></Defs>\n"}})
	e.MustRun("scan") // installed after the analysis: no content facts
	mods := []string{"ludeon.rimworld", "tester.alpha", "tester.late"}
	writeOwnersSave(t, e, "Late.rws", testkit.SaveSpec{Mods: mods, Faction: "Colony"})
	s, _, err := e.App.FindSave("Late")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.App.SaveFacts(s, true); err != nil {
		t.Fatal(err)
	}
	c, err := e.App.SaveContent(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range c.Needs {
		if n.PackageID == "tester.late" {
			if n.Verdict != app.NeedUnchecked || n.Why != app.NeedWhyNoDefs {
				t.Fatalf("Late without content facts: %+v", n)
			}
			return
		}
	}
	t.Fatalf("no verdict for Late: %+v", c.Needs)
}

// 12 §4.6: OwnedDefs keeps at most OwnedDefNames Def names, the most used first.
func TestRule12W3FBOwnedDefNamesBounded(t *testing.T) {
	t.Parallel()
	e := ownersFixture(t)
	var b strings.Builder
	b.WriteString("<maps><li><uniqueID>0</uniqueID><things>\n")
	for i := range app.OwnedDefNames + 20 {
		fmt.Fprintf(&b, "<thing Class=\"ThingWithComps\"><def>ZorrHat%03d</def><id>ZorrHat%d</id></thing>\n", i, i)
	}
	b.WriteString("<thing Class=\"ThingWithComps\"><def>ZorrHat119</def><id>ZorrHatX</id></thing>\n</things></li></maps>")
	e.WriteSave("Hats.rws", testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "tester.alpha", "tester.zorr"}, SteamIDs: []string{"", "3000000002", "3000000008"},
		Faction: "New Arrivals", Body: b.String()})
	if err := e.App.RunSavesIndex("", []string{"Hats"}, nil); err != nil {
		t.Fatal(err)
	}
	o := rule12w3fbOwnsOf(checkNamed(t, e, "Hats"), "tester.zorr")
	if o == nil || len(o.Defs) != 1 || o.Defs[0].Defs != app.OwnedDefNames+20 {
		t.Fatalf("zorr owns %+v", o)
	}
	if n := len(o.Defs[0].Names); n != app.OwnedDefNames || o.Defs[0].Names[0] != "ZorrHat119" {
		t.Fatalf("%d Def names kept (want %d), first %q (want the most used)", n, app.OwnedDefNames, o.Defs[0].Names[0])
	}
}

// 12 §1.7: the full read is cached by path, size, mtime and parser version; a file
// rewritten to the same size with a new mtime is read again, not served from the cache.
func TestRule12W3FSaveCacheKeyedByMtime(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	mods := []string{"ludeon.rimworld"}
	e.WriteModsConfig("1.6.4633 rev1261", mods...)
	e.AddEnv(false)
	e.MustRun("scan")
	path := e.WriteSave("Fort.rws", testkit.SaveSpec{Mods: mods, World: "Alpha"})
	world := func() string {
		t.Helper()
		s, _, err := e.App.FindSave("Fort")
		if err != nil {
			t.Fatal(err)
		}
		f, err := e.App.SaveFacts(s, true)
		if err != nil || f == nil {
			t.Fatalf("facts %v, %v", f, err)
		}
		return f.World.Name
	}
	if w := world(); w != "Alpha" {
		t.Fatalf("world %q", w)
	}
	e.WriteFile(path, string(testkit.SaveBytes(testkit.SaveSpec{Mods: mods, World: "Gamma"})))
	at := e.Now().Add(-3 * time.Minute)
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
	if w := world(); w != "Gamma" {
		t.Fatalf("same size, new mtime: cached world %q served", w)
	}
}

// 12 §4.4: in one backup, a second file of the same name from another folder goes into a
// subfolder named after its game when no pack owns the folder, numbered when that is taken.
func TestRule12W3FBackupSubfolderNamedAfterGame(t *testing.T) {
	t.Parallel()
	e := savesFixture(t)
	s, _, err := e.App.FindSave("Tundra")
	if err != nil {
		t.Fatal(err)
	}
	copyIn := func(ref string) *app.Save {
		t.Helper()
		c := *s
		dir := t.TempDir()
		c.Path, c.Ref = filepath.Join(dir, c.File), ref
		c.Folder = &app.SaveFolder{Dir: dir, Envs: []*env.Environment{{Name: "Second Game"}}}
		if err := os.WriteFile(c.Path, []byte("<savegame/>"), 0o644); err != nil {
			t.Fatal(err)
		}
		return &c
	}
	r, err := e.App.BackupSaves([]*app.Save{s, copyIn("sv:000101"), copyIn("sv:000102")}, true, "")
	if err != nil || len(r.Errs) != 0 {
		t.Fatalf("backup %+v %v", r, err)
	}
	for _, f := range []string{s.File, filepath.Join("Second Game", s.File), filepath.Join("Second Game 2", s.File)} {
		if _, err := os.Stat(filepath.Join(r.Dir, f)); err != nil {
			t.Errorf("backup lacks %s: %v", f, err)
		}
	}
}
