package app_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/known"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// Findings from the log corpus dataset (internal/known): undeclared prerequisites and
// known-bad combinations, computed from the enabled list.
func TestKnownFindings(t *testing.T) {
	t.Parallel()
	defer known.SetForTesting(&known.Data{
		Prereqs: []*known.Prereq{
			{Mod: "tester.user", Needs: "tester.lib", Logs: 40, Players: 30, Without: 50, Items: []string{"type Lib.Comp"}, Class: "xml-load", Example: "xml-load|Could not find a type named Lib.Comp"},
			{Mod: "tester.user", Needs: "tester.absent", Logs: 10, Players: 8, Without: 40, Items: []string{"def SoundDef Boom"}, Class: "xref-missing", Cosmetic: true,
				Fix: &known.Fix{Pairs: 4, Gone: 2, Same: 1, Changes: map[string]int{"enabled tester.absent": 2}}},
			{Mod: "tester.user", Needs: "tester.declared", Logs: 10, Players: 8, Without: 10}, // declared by the installed version: dep.* covers it
			{Mod: "tester.user", Needs: "tester.other", Logs: 10, Players: 8, Without: 10},    // enabled: nothing to say
		},
		Combos: []*known.Combo{
			{Mods: []string{"tester.user", "tester.other"}, Class: "patch-failed", Templates: []string{"patch-failed|[User] Patch operation failed"}, Logs: 30, Players: 20, With: 40, Without: 100, WithoutErr: 2},
			{Mods: []string{"tester.user", "tester.lib"}, Class: "patch-failed", Templates: []string{"patch-failed|x"}, Logs: 30, Players: 20, With: 40, Without: 100}, // lib not enabled
			{Mods: []string{"tester.other"}, Version: "2.0", Class: "exception", Templates: []string{"exception|Error in static constructor"}, Logs: 9, Players: 6, With: 10, Without: 80},
			{Mods: []string{"tester.other"}, Version: "1.0", Class: "exception", Templates: []string{"exception|old"}, Logs: 9, Players: 6, With: 10, Without: 80},             // other version
			{Mods: []string{"tester.lib"}, Version: "3.1", Class: "exception", Templates: []string{"exception|from the manifest"}, Logs: 9, Players: 6, With: 10, Without: 80}, // Manifest.xml version
			{Mods: []string{"tester.user"}, Class: "xref-missing", Templates: []string{"xref-missing|Could not resolve cross-reference: No Verse.SoundDef named … found"}, Logs: 90, Players: 60, With: 100},
		},
	})()
	e := setup(t, false)
	lib := testkit.Sample("tester.lib", "Lib")
	user := testkit.Sample("tester.user", "User")
	user.Deps = []string{"tester.declared"}
	e.WriteMod(filepath.Join(e.Game, "Mods", "Lib"), lib)
	e.WriteFile(filepath.Join(e.Game, "Mods", "Lib", "About", "Manifest.xml"), "<Manifest><identifier>Lib</identifier><version>3.1</version></Manifest>")
	e.WriteMod(filepath.Join(e.Game, "Mods", "User"), user)
	e.WriteFile(filepath.Join(e.Game, "Mods", "Other", "About", "About.xml"), `<ModMetaData><packageId>tester.other</packageId><name>Other</name>
<supportedVersions><li>1.6</li></supportedVersions><modVersion>2.0</modVersion></ModMetaData>`)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.other", "tester.user")
	scanNow(t, e)
	ps := problems(t, e)
	all := append(append([]*appProblem{}, ps.List...), ps.Ignored...)
	userTok, libTok, otherTok := finding.Inst(instOf(t, e, "pkg:tester.user")), finding.Inst(instOf(t, e, "pkg:tester.lib")), finding.Inst(instOf(t, e, "pkg:tester.other"))

	obs := map[string]*appProblem{}
	for _, p := range byCode(all, "dep.observed-missing") {
		obs[p.Key] = p
	}
	if len(obs) != 2 || obs["tester.lib"] == nil || obs["tester.absent"] == nil {
		t.Fatalf("dep.observed-missing: %v", keys(obs))
	}
	inactive := obs["tester.lib"]
	if inactive.Severity != finding.Warning || inactive.Subjects[1] != libTok || inactive.Suggestions[0] != "archo enable "+libTok ||
		!strings.Contains(inactive.Claim, "installed but not enabled") || !strings.Contains(inactive.Evidence[0].Text, "40 of 50") ||
		inactive.Evidence[0].Source != finding.Community {
		t.Fatalf("installed provider: %+v", inactive.Finding)
	}
	absent := obs["tester.absent"]
	if absent.Severity != finding.Info || absent.Subjects[1] != "pkg:tester.absent" || !strings.Contains(absent.Claim, "sounds or textures") {
		t.Fatalf("absent cosmetic provider: %+v", absent.Finding)
	}
	fixed := false
	for _, ev := range absent.Evidence {
		fixed = fixed || strings.Contains(ev.Text, "gone in 2 of 4, 2 of them after enabled pkg:tester.absent")
	}
	if !fixed {
		t.Fatalf("session evidence missing: %+v", absent.Evidence)
	}

	combos := byCode(all, "combo.known-bad")
	if len(combos) != 2 {
		t.Fatalf("combo.known-bad: %+v", combos)
	}
	for _, c := range combos {
		switch c.Subjects[0] {
		case userTok: // the pair
			if len(c.Subjects) != 2 || c.Subjects[1] != otherTok || c.Severity != finding.Warning || c.Suggestions[0] != "archo disable "+otherTok ||
				!strings.Contains(c.Claim, "75% of shared logs with both") || !strings.Contains(c.Claim, "2% without") {
				t.Fatalf("pair: %+v", c.Finding)
			}
		case otherTok: // version 2.0 matches About.xml modVersion
			if !strings.Contains(c.Claim, "version 2.0") || c.Severity != finding.Warning {
				t.Fatalf("version: %+v", c.Finding)
			}
		default:
			t.Fatalf("unexpected subject: %+v", c.Finding)
		}
	}
	ke := byCode(all, "mod.known-error")
	if len(ke) != 1 || ke[0].Severity != finding.Info || ke[0].Subjects[0] != userTok || !strings.Contains(ke[0].Claim, "90%") {
		t.Fatalf("mod.known-error: %+v", ke)
	}

	// Enabling the provider clears its finding; the pair with lib and lib's version (from
	// About/Manifest.xml) now apply.
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.lib", "tester.other", "tester.user")
	ps = problems(t, e)
	for _, p := range byCode(ps.List, "dep.observed-missing") {
		if p.Key == "tester.lib" {
			t.Fatalf("still reported after enabling: %+v", p.Finding)
		}
	}
	if n := len(byCode(ps.List, "combo.known-bad")); n != 4 {
		t.Fatalf("combo.known-bad after enabling lib: %d", n)
	}

	// The pre-launch list takes the G10 codes at warning level only.
	ws, _, err := e.App.LaunchWarnings()
	if err != nil {
		t.Fatal(err)
	}
	want := 0
	for _, p := range byCode(ps.List, "combo.known-bad") {
		if p.Severity != "info" {
			want++
		}
	}
	got := 0
	for _, w := range ws {
		for _, p := range w.Problems {
			if w.Check.Code == "combo.known-bad" {
				got++
			}
			if w.Check.NoInfo && p.Severity == "info" {
				t.Errorf("info problem in the pre-launch list: %+v", p.Finding)
			}
		}
	}
	if got != want {
		t.Errorf("combo.known-bad in the pre-launch list: %d, want %d", got, want)
	}
}

// Issue #39: a pair whose only error is a missing SoundDef (the game uses a default sound)
// was listed as "often fail together". Cosmetic is every error of the entry, not its first,
// and only something missing: a failed patch that names a SoundDef is not cosmetic.
func TestCosmeticCombos(t *testing.T) { // not parallel: it replaces the dataset
	sound := "xref-missing|Could not resolve cross-reference: No Verse.SoundDef named … found to give to Verse.Tool … (using undefined sound instead)"
	texture := "texture-missing|Could not load Texture2D at '…' in any active mod or in base resources."
	patch := "patch-failed|[User] Patch operation Verse.PatchOperationReplace(/Defs/SoundDef[defName=…]) failed"
	pair := func(with string, tpl ...string) *known.Combo {
		class, _, _ := strings.Cut(tpl[0], "|")
		return &known.Combo{Mods: []string{"tester.user", with}, Class: class, Templates: tpl, Logs: 30, Players: 20, With: 40, Without: 100, WithoutErr: 2}
	}
	defer known.SetForTesting(&known.Data{Combos: []*known.Combo{
		pair("tester.sound", sound), pair("tester.texture", texture), pair("tester.both", texture, sound),
		pair("tester.mixed", sound, sound, patch), pair("tester.patch", patch),
		{Mods: []string{"tester.user"}, Version: "2.0", Class: "xref-missing", Templates: []string{sound}, Logs: 9, Players: 6, With: 10, Without: 80},
	}})()
	e := setup(t, false)
	active := []string{"ludeon.rimworld"}
	for _, n := range []string{"user", "sound", "texture", "both", "mixed", "patch"} {
		e.WriteFile(filepath.Join(e.Game, "Mods", n, "About", "About.xml"), "<ModMetaData><packageId>tester."+n+"</packageId><name>"+n+
			"</name><supportedVersions><li>1.6</li></supportedVersions><modVersion>2.0</modVersion></ModMetaData>")
		active = append(active, "tester."+n)
	}
	e.WriteModsConfig("1.6.4633 rev1261", active...)
	scanNow(t, e)
	want := map[string]string{"tester.sound": "a sound (SoundDef) that", "tester.texture": "a texture that", "tester.both": "a sound (SoundDef) or texture that",
		"v2.0": "a sound (SoundDef) that", "tester.mixed": "", "tester.patch": ""}
	combos := byCode(problems(t, e).List, "combo.known-bad")
	if len(combos) != len(want) {
		t.Fatalf("%d combinations, want %d", len(combos), len(want))
	}
	for _, p := range combos {
		key, _, _ := strings.Cut(p.Key, "|")
		missing := want[key]
		if app.IsCosmetic(p.Finding) != (missing != "") || (p.Severity == finding.Info) != (missing != "") {
			t.Errorf("%s: cosmetic %v, %s", key, app.IsCosmetic(p.Finding), p.Severity)
		}
		disables := strings.Contains(strings.Join(p.Suggestions, " "), "disable")
		if missing != "" && (!strings.Contains(p.Claim, missing) || strings.Contains(p.Claim, "show an error") || disables) || missing == "" && !disables {
			t.Errorf("%s: %s %v", key, p.Claim, p.Suggestions)
		}
	}
	// technical information: not among the warnings, listed at every level
	if out := e.MustRun("problems", "--no-analyze", "--min-severity", "warning"); strings.Contains(out, "(SoundDef)") || !strings.Contains(out, "combo.known-bad") {
		t.Errorf("problems:\n%s", out)
	}
	if out := e.MustRun("problems", "--no-analyze", "--all", "--min-severity", "info"); !strings.Contains(out, "(SoundDef) that") || !strings.Contains(out, "the game uses a default sound instead") {
		t.Errorf("problems --all --min-severity info:\n%s", out)
	}
}

type appProblem = app.Problem

func keys(m map[string]*appProblem) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}
