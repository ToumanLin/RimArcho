package view_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §5, 05 §4.4: patches that find nothing without an inactive target are one quiet item
// per Mod in "worth knowing", with a row mark, not counted; once the current game log
// shows a patch of that Mod failing, the item is a counted warning.
func TestPatchesThatFindNothingMarkTheirMod(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	mods := filepath.Join(e.Game, "Mods")
	plain := func(pkg, name string, files map[string]string) testkit.Mod {
		return testkit.Mod{PackageID: pkg, Name: name, Author: "Tester", Files: files}
	}
	e.WriteMod(filepath.Join(mods, "Lib"), plain("tester.lib", "Lib", map[string]string{
		"Defs/Lib.xml": "<Defs>\n  <ThingDef><defName>Lib_Gun</defName></ThingDef>\n</Defs>\n"}))
	stalePatch := filepath.Join(mods, "Stale", "Patches", "Stale.xml")
	e.WriteMod(filepath.Join(mods, "Stale"), plain("tester.stale", "Stale", map[string]string{
		"Patches/Stale.xml": "<Patch>\n" +
			"  <Operation Class=\"PatchOperationAdd\">\n    <xpath>Defs/ThingDef[defName=\"Lib_Gun\"]/comps</xpath>\n    <value><li>x</li></value>\n  </Operation>\n" +
			"  <Operation Class=\"PatchOperationAdd\">\n    <xpath>Defs/ThingDef[defName=\"Lib_Gone\"]</xpath>\n    <value><x/></value>\n  </Operation>\n" +
			"</Patch>\n"}))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.lib", "tester.stale")
	os.Chtimes(e.ModsConfig, e.Now().Add(-time.Hour), e.Now().Add(-time.Hour))
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	needs := func() (*view.Needs, string) {
		t.Helper()
		e.App.LazyLog, e.App.LogCacheOnly = false, false
		ps, err := e.App.Problems(false, nil)
		if err != nil {
			t.Fatal(err)
		}
		n := checkedNeeds(t, e.App, ps.State, ps)
		id := ""
		for _, m := range ps.State.Ix.Mods {
			if m.PackageID == "tester.stale" {
				id = m.ID
			}
		}
		return n, id
	}
	item := func(n *view.Needs) *view.Need {
		for i := range n.Items {
			if n.Items[i].Kind == "patch.no-match" {
				return &n.Items[i]
			}
		}
		return nil
	}
	n, id := needs()
	it := item(n)
	if it == nil {
		t.Fatalf("no item for Stale's patches: %+v", n.Items)
	}
	if !strings.Contains(it.Title, "2 patches of Stale for Lib find nothing (Lib_Gone, Lib_Gun)") || it.Counted || it.Status != view.StatusHint || it.Section != view.SectionHint {
		t.Fatalf("quiet item: %+v", *it)
	}
	if n.Status[id] != view.StatusHint || n.Count != 0 {
		t.Fatalf("row mark %d, count %d", n.Status[id], n.Count)
	}
	// the game logged one of them failing: a counted warning that says so
	e.RecordLaunch(e.Now().Add(-30 * time.Minute))
	logPath := filepath.Join(e.UserData, "Player.log")
	e.WriteFile(logPath, fmt.Sprintf("Mono path[0] = 'x'\nRimWorld 1.6.4633 rev1261\n\n"+
		"[Stale] Patch operation Verse.PatchOperationAdd(Defs/ThingDef[defName=\"Lib_Gone\"]) failed\nfile: %s\n\n", stalePatch))
	os.Chtimes(logPath, e.Now(), e.Now())
	n, _ = needs()
	it = item(n)
	if it == nil || !it.Counted || it.Status != view.StatusWarn || !strings.HasPrefix(it.Why, "it failed in the last run") {
		t.Fatalf("promoted item: %+v", it)
	}
}

// Many Mods with patches that find nothing (an old list on a new game) are one folded
// item; each row keeps its own title.
func TestPatchesThatFindNothingFoldForManyMods(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	mods := filepath.Join(e.Game, "Mods")
	pkgs := []string{"ludeon.rimworld"}
	for i := 0; i < 5; i++ {
		pkg := fmt.Sprintf("tester.old%d", i)
		e.WriteMod(filepath.Join(mods, fmt.Sprintf("Old%d", i)), testkit.Mod{PackageID: pkg, Name: fmt.Sprintf("Old %d", i), Author: "Tester", Files: map[string]string{
			"Patches/Old.xml": fmt.Sprintf("<Patch>\n  <Operation Class=\"PatchOperationAdd\">\n    <xpath>Defs/ThingDef[defName=\"Gone_%d\"]</xpath>\n    <value><x/></value>\n  </Operation>\n</Patch>\n", i)}})
		pkgs = append(pkgs, pkg)
	}
	e.WriteModsConfig("1.6.4633 rev1261", pkgs...)
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	n := checkedNeeds(t, e.App, ps.State, ps)
	var items []view.Need
	for _, it := range n.Items {
		if it.Kind == "patch.no-match" {
			items = append(items, it)
		}
	}
	if len(items) != 1 || items[0].Title != "patches of 5 Mods find nothing" || len(items[0].Mods) != 5 || items[0].Counted {
		t.Fatalf("folded item: %+v", items)
	}
	for _, id := range items[0].Mods {
		if rs := n.Reasons[id]; len(rs) != 1 || !strings.HasPrefix(rs[0].Text, "a patch of Old") || n.Status[id] != view.StatusHint {
			t.Fatalf("row %s: %+v", id, rs)
		}
	}
}

// 05 §4.4 folder-inactive: a patch whose target loads only in another Mod's conditional
// folder (IfModActive) names the Mod that turns it on and offers to enable it, not "only in
// another game version's files" (VM 2026-11-23: Progression: Storage, Reel Storage, VE Props).
func TestPatchTargetLoadedOnlyWithAnotherMod(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	mods := filepath.Join(e.Game, "Mods")
	plain := func(pkg, name string, files map[string]string) testkit.Mod {
		return testkit.Mod{PackageID: pkg, Name: name, Author: "Tester", Files: files}
	}
	e.WriteMod(filepath.Join(mods, "Props"), plain("tester.props", "Props", map[string]string{"Defs/P.xml": "<Defs><ThingDef><defName>Props_Lamp</defName></ThingDef></Defs>\n"}))
	e.WriteMod(filepath.Join(mods, "Reel"), plain("tester.reel", "Reel", map[string]string{
		"LoadFolders.xml":         "<loadFolders><v1.6><li>/</li><li IfModActive=\"tester.props\">Props</li></v1.6></loadFolders>\n",
		"Defs/R.xml":              "<Defs><ThingDef><defName>Reel_Barrel</defName></ThingDef></Defs>\n",
		"Props/Defs/WineRack.xml": "<Defs><ThingDef><defName>Reel_WineRack</defName></ThingDef></Defs>\n",
		"1.5/Defs/WineRack.xml":   "<Defs><ThingDef><defName>Reel_WineRack</defName></ThingDef></Defs>\n"}))
	e.WriteMod(filepath.Join(mods, "Prog"), plain("tester.prog", "Prog", map[string]string{
		"LoadFolders.xml":    "<loadFolders><v1.6><li>/</li><li IfModActive=\"tester.reel\">Reel</li></v1.6></loadFolders>\n",
		"Reel/Patches/P.xml": "<Patch>\n  <Operation Class=\"PatchOperationAdd\">\n    <xpath>Defs/ThingDef[defName=\"Reel_WineRack\"]</xpath>\n    <value><x/></value>\n  </Operation>\n</Patch>\n"}))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.reel", "tester.prog")
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range checkedNeeds(t, e.App, ps.State, ps).Items {
		if strings.Contains(it.Text, "Prog") {
			if !strings.Contains(it.Text, "part of Prog does not take effect without Props") || !strings.Contains(it.Why, "load only when Props is enabled") {
				t.Fatalf("item: %q / %q", it.Text, it.Why)
			}
			return
		}
	}
	t.Fatal("no item for Prog's patch")
}

// A patch for a Mod that is not installed is harmless: its item names the Def it aims at
// and stays quiet when the game log shows it failing, saying the red error is this.
func TestHarmlessPatchStaysQuietWhenLogged(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	mods := filepath.Join(e.Game, "Mods")
	patch := filepath.Join(mods, "Compat", "Patches", "C.xml")
	e.WriteMod(filepath.Join(mods, "Compat"), testkit.Mod{PackageID: "tester.compat", Name: "Compat", Author: "Tester", Files: map[string]string{
		"Patches/C.xml": `<Patch>
  <Operation Class="PatchOperationAdd">
    <xpath>Defs/ThingDef[defName="Other_Shelf"]</xpath>
    <value><x/></value>
  </Operation>
</Patch>
`}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.compat")
	os.Chtimes(e.ModsConfig, e.Now().Add(-time.Hour), e.Now().Add(-time.Hour))
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	e.RecordLaunch(e.Now().Add(-30 * time.Minute))
	logPath := filepath.Join(e.UserData, "Player.log")
	e.WriteFile(logPath, fmt.Sprintf(`Mono path[0] = 'x'
RimWorld 1.6.4633 rev1261

[Compat] Patch operation Verse.PatchOperationAdd(Defs/ThingDef[defName="Other_Shelf"]) failed
file: %s

`, patch))
	os.Chtimes(logPath, e.Now(), e.Now())
	e.App.LazyLog, e.App.LogCacheOnly = false, false
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	n := checkedNeeds(t, e.App, ps.State, ps)
	for _, it := range n.Items {
		if it.Kind != "patch.no-match" {
			continue
		}
		if it.Title != "a patch of Compat finds nothing (Other_Shelf)" || it.Counted || it.Status != view.StatusHint ||
			!strings.HasSuffix(it.Why, "the red error in the last run is this") {
			t.Fatalf("harmless item: %+v", it)
		}
		return
	}
	t.Fatalf("no patch item: %+v", n.Items)
}

// Issue 48: a patch inside PatchOperationFindMod whose target Mod is active, in the Mod's
// 1.6/ folder, matches nothing, and the game logs it failing (BamStructure's
// IdeologyPatch.xml, the same on 1.6 and 1.7: the Mod's own bug). The counted warning says
// the game skips this change and loads the rest of the Mod and offers I, which ignores it until the Mod changes;
// the ignore holds after the next analysis.
func TestLoggedPatchFailureCanBeIgnored(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	mods := filepath.Join(e.Game, "Mods")
	e.WriteMod(filepath.Join(mods, "Lib"), testkit.Mod{PackageID: "tester.lib", Name: "Lib", Author: "Tester", Files: map[string]string{
		"Defs/Lib.xml": "<Defs>\n  <ThingDef><defName>Lib_Station</defName></ThingDef>\n</Defs>\n"}})
	patch := filepath.Join(mods, "Deco", "1.6", "Patches", "LibPatch.xml")
	e.WriteMod(filepath.Join(mods, "Deco"), testkit.Mod{PackageID: "tester.deco", Name: "Deco", Author: "Tester", Files: map[string]string{
		"1.6/Defs/Deco.xml": "<Defs>\n  <ThingDef><defName>Deco_Lamp</defName></ThingDef>\n</Defs>\n",
		"1.6/Patches/LibPatch.xml": "<Patch>\n  <Operation Class=\"PatchOperationFindMod\">\n    <mods><li>Lib</li></mods>\n    <match Class=\"PatchOperationAdd\">\n" +
			"      <xpath>Defs/ThingDef[defName=\"Lib_Station\"]/comps/li[@Class=\"CompProperties_Styling\"]/styles</xpath>\n      <value><li>Deco_Lamp</li></value>\n    </match>\n  </Operation>\n</Patch>\n"}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.lib", "tester.deco")
	os.Chtimes(e.ModsConfig, e.Now().Add(-time.Hour), e.Now().Add(-time.Hour))
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	e.RecordLaunch(e.Now().Add(-30 * time.Minute))
	logPath := filepath.Join(e.UserData, "Player.log")
	e.WriteFile(logPath, fmt.Sprintf("Mono path[0] = 'x'\nRimWorld 1.6.4633 rev1261\n\n"+
		"[Deco] Patch operation Verse.PatchOperationFindMod(Lib) failed\nfile: %s\n\n", patch))
	os.Chtimes(logPath, e.Now(), e.Now())
	needs := func() *view.Needs {
		t.Helper()
		e.App.LazyLog, e.App.LogCacheOnly = false, false
		ps, err := e.App.Problems(false, nil)
		if err != nil {
			t.Fatal(err)
		}
		return checkedNeeds(t, e.App, ps.State, ps)
	}
	item := func(n *view.Needs) *view.Need {
		for i := range n.Items {
			if n.Items[i].Kind == "patch.no-match" {
				return &n.Items[i]
			}
		}
		return nil
	}
	n := needs()
	it := item(n)
	if it == nil || !it.Counted || it.Status != view.StatusWarn || !strings.HasPrefix(it.Why, "it failed in the last run") ||
		!strings.Contains(it.Why, "the game skips this change and loads the rest of the Mod") {
		t.Fatalf("logged item: %+v", it)
	}
	var ignore *view.Action
	for i := range it.Actions {
		if it.Actions[i].Kind == view.ActIgnore {
			ignore = &it.Actions[i]
		}
	}
	if ignore == nil || ignore.Key != "I" || len(ignore.Refs) != 1 {
		t.Fatalf("no ignore action: %+v", it.Actions)
	}
	if _, err := view.Do(e.App, *ignore, 0); err != nil {
		t.Fatal(err)
	}
	if it := item(needs()); it != nil {
		t.Fatalf("ignored item still shown: %+v", *it)
	}
	// the next check: the ignore holds while the Mod is unchanged
	if _, err := e.App.Analyze(nil); err != nil {
		t.Fatal(err)
	}
	if it := item(needs()); it != nil {
		t.Fatalf("ignore lost after the next analysis: %+v", *it)
	}
}
