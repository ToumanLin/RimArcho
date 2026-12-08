package app_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

func rule06w2Cluster(t *testing.T, rep *app.LogReport, sub string) *app.LogCluster {
	t.Helper()
	for _, lc := range rep.Clusters {
		if strings.Contains(lc.Key, sub) {
			return lc
		}
	}
	t.Fatalf("no cluster %q", sub)
	return nil
}

func rule06w2Has(list []string, sub string) bool {
	return slices.ContainsFunc(list, func(s string) bool { return strings.Contains(s, sub) })
}

// rule06w2Fixture: Definer defines ThingDef Rule_Lamp; Thinker patches ThinkTreeDef
// Humanlike; Changer has a patch on Rule_Lamp that applies today. Core defines Steel.
func rule06w2Fixture(t *testing.T, log func(e *testkit.Env) string) (*testkit.Env, *app.LogReport) {
	e := testkit.New(t)
	mods := filepath.Join(e.Game, "Mods")
	mod := func(dir, pkg string, files map[string]string) {
		e.WriteMod(filepath.Join(mods, dir), testkit.Mod{PackageID: pkg, Name: dir, Author: "Tester", Files: files})
	}
	mod("Definer", "tester.definer", map[string]string{"Defs/Lamp.xml": "<Defs>\n  <ThingDef>\n    <defName>Rule_Lamp</defName>\n  </ThingDef>\n</Defs>\n"})
	mod("Thinker", "tester.thinker", map[string]string{"Patches/Think.xml": "<Patch>\n  <Operation Class=\"PatchOperationAdd\">\n    <xpath>Defs/ThinkTreeDef[defName=\"Humanlike\"]/thinkRoot/subNodes</xpath>\n    <value><li Class=\"ThinkNode_Priority\"/></value>\n  </Operation>\n</Patch>\n"})
	mod("Changer", "tester.changer", map[string]string{"Patches/Ok.xml": "<Patch>\n  <Operation Class=\"PatchOperationAdd\">\n    <xpath>Defs/ThingDef[defName=\"Rule_Lamp\"]</xpath>\n    <value><description>x</description></value>\n  </Operation>\n</Patch>\n"})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.definer", "tester.thinker", "tester.changer")
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	rep, err := e.App.AnalyzeLogText(log(e))
	if err != nil {
		t.Fatal(err)
	}
	return e, rep
}

func rule06w2Roles(t *testing.T, e *testkit.Env, lc *app.LogCluster) map[string]string {
	t.Helper()
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	roles := map[string]string{}
	for _, at := range lc.Attr {
		roles[strings.ToLower(st.Ix.ByID[at.Instance].PackageID)] = at.Role
	}
	return roles
}

// 06 §2 Evidence: a `[Name]` prefix matches the Mod's About.xml name; Core and DLC never
// become sources through Def ownership; in `texture-missing`, `for def 'X'`
// makes X's definer the source; a `patch-failed` operation that no longer fails says the Mod
// or the Loadout changed since the log and its Mod stays the source; enabled patchers of
// `ThinkTreeDef/<key>` are patcher for duplicate ThinkNode save keys; a `material` error
// outside a shader gets the uiIconColor checklist and files searches.
func TestRule06EvidenceRules(t *testing.T) {
	t.Parallel()
	e, rep := rule06w2Fixture(t, func(e *testkit.Env) string {
		ok := filepath.Join(e.Game, "Mods", "Changer", "Patches", "Ok.xml")
		return "RimWorld 1.6.4633 rev1261\n" +
			"[Definer] Exception in its own setup\n\n" +
			"[Core] Exception in core setup\n\n" +
			"Could not load Texture2D at 'Odd/Place/Rule' for def 'Rule_Lamp'\n\n" +
			"Could not load Texture2D at 'Odd/Place/Steel' for def 'Steel'\n\n" +
			"[Changer] Patch operation Verse.PatchOperationAdd(Defs/ThingDef[defName=\"Rule_Lamp\"]) failed\nfile: " + ok + "\n\n" +
			"Config error in Humanlike: Two ThinkNodes have the same unique save key 1234\n\n" +
			"Exception in ResolveIcon: System.NullReferenceException: Object reference not set to an instance of an object\n" +
			"  at Verse.ThingDef.ResolveIcon () [0x00000] in <00000000000000000000000000000000>:0\n\n"
	})
	for _, c := range []struct {
		sub  string
		want map[string]string
	}{
		{"[Definer] Exception", map[string]string{"tester.definer": "source"}},
		{"Odd/Place/Rule", map[string]string{"tester.definer": "source"}},
		{"Odd/Place/Steel", map[string]string{}},
		{"[Changer] Patch operation", map[string]string{"tester.changer": "source"}},
		{"Two ThinkNodes", map[string]string{"tester.thinker": "patcher"}},
	} {
		lc := rule06w2Cluster(t, rep, c.sub)
		roles := rule06w2Roles(t, e, lc)
		for pkg, role := range roles {
			if strings.HasPrefix(pkg, "ludeon.rimworld") && role == "source" {
				t.Errorf("%s: %s is a source", c.sub, pkg)
			}
		}
		for pkg, role := range c.want {
			if roles[pkg] != role {
				t.Errorf("%s: %s is %q, want %q (%v)", c.sub, pkg, roles[pkg], role, roles)
			}
		}
	}
	if lc := rule06w2Cluster(t, rep, "[Changer] Patch operation"); !rule06w2Has(lc.Details, "changed since the log") {
		t.Errorf("patch that no longer fails: details %q lack `changed since the log`", lc.Details)
	}
	lc := rule06w2Cluster(t, rep, "ResolveIcon")
	if !rule06w2Has(lc.Checklist, "uiIconColor but no uiIconPath") ||
		!slices.Contains(lc.Next, `archo files search "uiIconColor"`) || !slices.Contains(lc.Next, `archo files search "uiIconPath"`) {
		t.Errorf("material: checklist %q next %q", lc.Checklist, lc.Next)
	}
}

// 06 §3 and §9 B3: a hot-path stack (Pawn.Tick) with Harmony lines of three Mods makes all
// three patcher and none source, and adds the tick-crash checklist, `harmony --target` and
// the `AllComps.Remove(` / `AllComps.Add(` source searches. 06 §2: a Harmony owner no
// installed Mod matches says `no installed mod matches`.
func TestRule06HotPathAndUnknownOwner(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	log := e.HarmonyLogFixture()
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	log += "Exception in Rule06.Owner: System.Exception: x\n" +
		"  at (wrapper dynamic-method) Verse.Pawn.Verse.Pawn.Kill_Patch1(Verse.Pawn)\n" +
		"    - PREFIX nobody.unknown.owner: Void Nobody.Patch:Prefix()\n\n"
	rep, err := e.App.AnalyzeLogText(log)
	if err != nil {
		t.Fatal(err)
	}
	lc := rule06w2Cluster(t, rep, "Exception ticking")
	roles := rule06w2Roles(t, e, lc)
	for _, pkg := range []string{"tester.moda", "tester.modb", "tester.modc"} {
		if roles[pkg] != "patcher" {
			t.Errorf("%s is %q, want patcher (%v)", pkg, roles[pkg], roles)
		}
	}
	for pkg, role := range roles {
		if role == "source" {
			t.Errorf("%s is a source", pkg)
		}
	}
	if !rule06w2Has(lc.Checklist, "ThingWithComps.Tick caches comps.Count") {
		t.Errorf("no tick-crash checklist: %q", lc.Checklist)
	}
	for _, n := range []string{"archo harmony --target Verse.Pawn.Tick", `archo source search "AllComps.Remove(" --active`, `archo source search "AllComps.Add(" --active`} {
		if !rule06w2Has(lc.Next, n) {
			t.Errorf("next %q lacks %q", lc.Next, n)
		}
	}
	found := false
	for _, lc := range rep.Clusters {
		found = found || rule06w2Has(lc.Details, `harmony owner "nobody.unknown.owner"`) && rule06w2Has(lc.Details, "no installed mod matches")
	}
	if !found {
		t.Error("no cluster says the unknown Harmony owner matches no installed mod")
	}
}

// 06 §4.1: trimming an oversized Player.log keeps its modification time (attribution
// compares it with recorded launches) and writes one omission marker.
func TestRule06TrimKeepsWriteTime(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(false)
	e.MustRun("scan")
	path := filepath.Join(e.UserData, "Player.log")
	e.WriteFile(path, "RimWorld 1.6.4633 rev1261\n\n"+strings.Repeat("filler line of the log\n", 4096))
	if err := os.Truncate(path, app.LogSizeLimit+(64<<20)); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("\nException at the end\n")
	f.Close()
	old := e.Now().Add(-3 * time.Hour).Truncate(time.Second)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	p, err := e.App.PreviewLogCleanup(path, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.App.ApplyLogCleanup(path, p.Token, true); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !fi.ModTime().Equal(old) {
		t.Errorf("trimmed log mtime %v, want %v", fi.ModTime(), old)
	}
	b, _ := os.ReadFile(path)
	if strings.Count(string(b), "bytes omitted") != 1 || !strings.HasSuffix(string(b), "Exception at the end\n") {
		t.Errorf("trimmed log has %d markers or lost its tail", strings.Count(string(b), "bytes omitted"))
	}
}
