package analyze

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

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
