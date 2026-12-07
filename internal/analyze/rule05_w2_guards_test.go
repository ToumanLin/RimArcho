package analyze

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/harmony"
	"github.com/ToumanLin/RimArcho/internal/scan"
)

// rule05AddMod adds an enabled Mod at pos with the given dependencies and Patches.
func rule05AddMod(t *testing.T, f *fixture, id, pkg string, pos int, deps []string, ops ...string) {
	t.Helper()
	m := &Mod{Instance: id, Lineage: "L" + id, Dir: filepath.Join(t.TempDir(), id), Pkg: pkg, Name: id, Pos: pos, SnapHash: []byte(id)}
	for _, d := range deps {
		m.Decl.Dependencies = append(m.Decl.Dependencies, scan.Dependency{PackageID: d})
	}
	write(t, filepath.Join(m.Dir, "Patches", "P.xml"), patch(ops...))
	f.mods[id] = m
	f.in.Mods = append(f.in.Mods, m)
}

// 05 §4.4 "Expected targets": hard dependencies other than Harmony and Ludeon and MayRequire
// packages are the Mods a patch evidently targets (a missing name in an enabled one is
// stale-name; a hard dependency on Core alone leaves it target-missing). "Guarded": a
// succeeded operation under success=Always touches its Def only from inside a guard.
func TestRule05ExpectedTargetsAndAlwaysGuard(t *testing.T) {
	f := newFixture(t)
	missing := `<Operation Class="PatchOperationRemove"><xpath>Defs/ThingDef[defName="Gun_Cz"]/label</xpath></Operation>`
	rule05AddMod(t, f, "dep", "test.dep", 5, []string{"ludeon.rimworld", "brrainz.harmony", "test.c"}, missing)
	rule05AddMod(t, f, "core", "test.core", 6, []string{"ludeon.rimworld", "brrainz.harmony"}, missing)
	rule05AddMod(t, f, "mayreq", "test.mayreq", 7, nil,
		`<Operation Class="PatchOperationSequence"><operations><li Class="PatchOperationRemove" MayRequire="test.c"><xpath>Defs/ThingDef[defName="Gun_Cz"]/label</xpath></li></operations></Operation>`)
	rule05AddMod(t, f, "always", "test.always", 8, nil,
		`<Operation Class="PatchOperationReplace"><success>Always</success><xpath>Defs/ThingDef[defName="Gun_A"]/label</xpath><value><label>z</label></value></Operation>`,
		`<Operation Class="PatchOperationReplace"><xpath>Defs/ThingDef[defName="Gun_A"]/label</xpath><value><label>w</label></value></Operation>`)
	out, err := Run(f.in)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		inst   string
		seq    int
		result string
		reason []string
		detail string
	}{
		{"dep", 1, ResultFailed, []string{ReasonStaleName}, "similar: Gun_C"},
		{"core", 1, ResultFailed, []string{ReasonTargetMissing}, ""},
		{"mayreq", 1, ResultFailed, []string{ReasonStaleName}, "similar: Gun_C"},
		{"always", 1, ResultOK, []string{ReasonGuarded}, ""},
		{"always", 2, ResultOK, nil, ""},
	} {
		p := patchBySeq(out, c.inst, c.seq)
		if p == nil || p.Result != c.result || !slices.Equal(p.Reasons, c.reason) || !strings.Contains(p.Detail, c.detail) {
			t.Errorf("%s op %d: %+v, want %s %v %q", c.inst, c.seq, p, c.result, c.reason, c.detail)
		} else if c.inst == "dep" && strings.Contains(p.Detail, "core") {
			t.Errorf("Core named as an expected target: %q", p.Detail)
		}
	}
}

// 05 §5.1: a Def's stored content keeps at most 256 nodes and 512 bytes per value; past a
// bound the classification is marked incomplete.
func TestRule05DefContentBounds(t *testing.T) {
	f := newFixture(t)
	rule05AddMod(t, f, "big", "test.big", 5, nil)
	lis := strings.Repeat(`<li><verbClass>Verb_Shoot</verbClass></li>`, 300)
	write(t, filepath.Join(f.mods["big"].Dir, "Defs", "Big.xml"), defs(
		`<ThingDef><defName>R05_Many</defName><verbs>`+lis+`</verbs></ThingDef>`+
			`<ThingDef><defName>R05_Long</defName><thingClass>`+strings.Repeat("x", 513)+`</thingClass></ThingDef>`+
			`<ThingDef><defName>R05_Edge</defName><thingClass>`+strings.Repeat("y", 512)+`</thingClass><verbs>`+strings.Repeat(`<li/>`, 200)+`</verbs></ThingDef>`))
	out, err := Run(f.in)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]*DefContent{}
	for _, d := range out.NewDefs["big"] {
		got[d.DefName] = d.Content
	}
	for name, want := range map[string]bool{"R05_Many": true, "R05_Long": true, "R05_Edge": false} {
		if c := got[name]; c == nil || c.Incomplete != want {
			t.Errorf("%s: content %+v, want incomplete %v", name, c, want)
		}
	}
	if c := got["R05_Long"]; c != nil && len(c.Fields) > 0 && len(c.Fields[0].Value) != 512 {
		t.Errorf("a long value kept %d bytes, want 512", len(c.Fields[0].Value))
	}
}

// 05 §5.2: an expression's result is kept until the document changes: two operations that
// evaluate the same XPath with nothing changed between them cost one evaluation.
func TestRule05MemoUntilDocumentChanges(t *testing.T) {
	f := newFixture(t)
	miss := `<Operation Class="PatchOperationRemove"><xpath>Defs/ThingDef[defName="R05_Nowhere"]/label</xpath></Operation>`
	rule05AddMod(t, f, "memo", "test.memo", 5, nil, miss, miss)
	out, err := Run(f.in)
	if err != nil {
		t.Fatal(err)
	}
	if out.Stats.ReusedEvals == 0 {
		t.Errorf("the same XPath on an unchanged document was evaluated again: %+v", out.Stats)
	}
}

// 05 §5.3: a DLL that breaks the reader is an error of that DLL (AssemblyFacts.Err), not a
// finding.
func TestRule05BrokenDLLIsNoFinding(t *testing.T) {
	f := newFixture(t)
	write(t, filepath.Join(f.mods["modc"].Dir, "Assemblies", "Broken.dll"), "MZ this is not a .NET assembly")
	out, err := Run(f.in)
	if err != nil {
		t.Fatal(err)
	}
	var broken *AssemblyFacts
	for _, a := range out.Assemblies {
		if strings.HasSuffix(a.File, "Broken.dll") {
			broken = a
		}
	}
	if broken == nil || broken.Err == "" {
		t.Fatalf("the broken DLL has no error: %+v", broken)
	}
	for _, fd := range out.Findings {
		if strings.Contains(fd.Claim+fd.Key, "Broken") {
			t.Errorf("a finding about the broken DLL: %+v", fd)
		}
	}
}

// 05 §4.3 asm.duplicate-name: copies of one DLL file name in several enabled Mods are a
// warning when a later copy has types the loaded (first) copy lacks; info when they differ
// but the loaded copy has every type; no finding for identical type sets, for skipped
// libraries, or when the only extra types are System. / Microsoft. ones (info then).
func TestRule05AsmDuplicateNameLevels(t *testing.T) {
	t.Parallel()
	mods := []*Mod{{Instance: "a", Pos: 1}, {Instance: "b", Pos: 2}, {Instance: "off", Pos: 0}}
	asm := func(inst, file string, skipped bool, types ...string) *AssemblyFacts {
		return &AssemblyFacts{Instance: inst, File: file, Skipped: skipped, Assembly: &harmony.Assembly{Types: types}}
	}
	run := func(asms ...*AssemblyFacts) []*Finding { return asmDuplicates(mods, asms) }
	if fs := run(asm("b", "Assemblies/X.dll", false, "X.A", "X.B"), asm("a", "Assemblies/X.dll", false, "X.A")); len(fs) != 1 || fs[0].Severity != finding.Warning || finding.InstID(fs[0].Subjects[0]) != "a" {
		t.Errorf("a later copy with more types: %+v, want one warning on the first in load order", fs)
	}
	if fs := run(asm("a", "Assemblies/X.dll", false, "X.A", "X.B"), asm("b", "Assemblies/x.dll", false, "X.A")); len(fs) != 1 || fs[0].Severity != finding.Info {
		t.Errorf("a later copy with fewer types: %+v, want info", fs)
	}
	if fs := run(asm("a", "Assemblies/X.dll", false, "X.A"), asm("b", "Assemblies/X.dll", false, "X.A", "System.Runtime.CompilerServices.RefSafetyRulesAttribute", "Microsoft.CodeAnalysis.EmbeddedAttribute")); len(fs) != 1 || fs[0].Severity != finding.Info {
		t.Errorf("extra System./Microsoft. types only: %+v, want info", fs)
	}
	for name, asms := range map[string][]*AssemblyFacts{
		"identical":      {asm("a", "Assemblies/L.dll", false, "L.A"), asm("b", "Assemblies/L.dll", false, "L.A")},
		"skipped":        {asm("a", "Assemblies/0Harmony.dll", true, "H.A"), asm("b", "Assemblies/0Harmony.dll", true, "H.A", "H.B")},
		"disabled":       {asm("a", "Assemblies/X.dll", false, "X.A"), asm("off", "Assemblies/X.dll", false, "X.A", "X.B")},
		"one Mod, twice": {asm("a", "1.6/Assemblies/X.dll", false, "X.A"), asm("a", "Assemblies/X.dll", false, "X.A", "X.B")},
	} {
		if fs := run(asms...); len(fs) != 0 {
			t.Errorf("%s: %+v, want no finding", name, fs)
		}
	}
}

// rule05Facts lists a run's Def facts and patch results, for comparing two runs.
func rule05Facts(out *Output) (defs, patches []string) {
	for inst, fs := range out.NewDefs {
		for _, d := range fs {
			defs = append(defs, fmt.Sprintf("%s %s %s %s", inst, d.Type, d.DefName, d.File))
		}
	}
	for _, p := range out.Patches {
		patches = append(patches, fmt.Sprintf("%s %s %s %v", p.Instance, p.Desc, p.Result, p.Reasons))
	}
	slices.Sort(defs)
	slices.Sort(patches)
	return defs, patches
}

// 05 §3 "Layers": a failure in a higher layer leaves the lower layers' results, and a Harmony
// failure affects only its own facts: a Patch file that cannot be parsed and a DLL that cannot
// be read leave every Def fact and every other operation's result as a run without them gives.
func TestRule05LayerFailureIsolation(t *testing.T) {
	clean := newFixture(t)
	want, err := Run(clean.in)
	if err != nil {
		t.Fatal(err)
	}
	wantDefs, wantPatches := rule05Facts(want)

	f := newFixture(t)
	d := f.mods["modd"]
	write(t, filepath.Join(d.Dir, "Patches", "Zbroken.xml"), `<?xml version="1.0"?><Patch><Operation Class="PatchOperationAdd"><xpath>Defs</`)
	write(t, filepath.Join(d.Dir, "Assemblies", "Broken.dll"), "MZ this is not a .NET assembly")
	got, err := Run(f.in)
	if err != nil {
		t.Fatalf("a broken file failed the run: %v", err)
	}
	if got.Stats.ParseErrors == 0 || got.Stats.AssemblyErrors == 0 {
		t.Fatalf("the broken files were not read: parse errors %d, assembly errors %d", got.Stats.ParseErrors, got.Stats.AssemblyErrors)
	}
	gotDefs, gotPatches := rule05Facts(got)
	if len(wantDefs) == 0 || len(wantPatches) == 0 {
		t.Fatal("the fixture has no Def facts or operations")
	}
	if !slices.Equal(gotDefs, wantDefs) {
		t.Errorf("Def facts changed:\n%v\nwant\n%v", gotDefs, wantDefs)
	}
	if !slices.Equal(gotPatches, wantPatches) {
		t.Errorf("operation results changed:\n%v\nwant\n%v", gotPatches, wantPatches)
	}
}

// 05 §1 "Effective-content key": the key and the Def set key end with the analyzer version and
// the Def content version (DefKeySuffix), so a change to the stored content fields alone gives
// new keys and never rewrites a stored set.
func TestRule05ContentKeysCarryContentVersion(t *testing.T) {
	f := newFixture(t)
	out, err := Run(f.in)
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("|a%d|c%d", Version, DefContentVersion)
	if DefKeySuffix() != want {
		t.Errorf("DefKeySuffix() = %q, want %q", DefKeySuffix(), want)
	}
	for inst, cs := range out.Content {
		if !strings.HasSuffix(cs.Key, want) || !strings.HasSuffix(cs.DefKey, want) {
			t.Errorf("%s: key %q, Def key %q do not end with %q", inst, cs.Key, cs.DefKey, want)
		}
	}
}
