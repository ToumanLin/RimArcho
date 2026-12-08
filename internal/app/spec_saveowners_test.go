package app

import (
	"slices"
	"testing"
)

// 12 §4.6 "Defs": the Defs the game generates at startup (DefGenerator and Biotech's
// GeneDefGenerator, 1.6) resolve by the Def they are made from. impliedPrefixes and
// impliedSuffixes are exactly these, and the longer of two overlapping affixes wins
// (Blueprint_Install_ over Blueprint_, _RoughHewn over _Rough).
func TestSpecImpliedDefs(t *testing.T) {
	t.Parallel()
	prefixes := []string{"Corpse_", "Meat_", "Blueprint_", "Blueprint_Install_", "Frame_", "Techprint_",
		"Psytrainer_", "Neurotrainer_", "Make_", "Administer_",
		"AptitudeTerrible_", "AptitudePoor_", "AptitudeStrong_", "AptitudeRemarkable_",
		"ChemicalDependency_", "AddictionImmune_", "AddictionResistant_"}
	suffixes := []string{"_Rough", "_RoughHewn", "_Smooth"}
	for _, c := range []struct {
		name       string
		want, code []string
	}{{"impliedPrefixes", prefixes, impliedPrefixes}, {"impliedSuffixes", suffixes, impliedSuffixes}} {
		for _, v := range c.code {
			if !slices.Contains(c.want, v) {
				t.Errorf("app.%s has %s, which 12 §4.6 does not name", c.name, v)
			}
		}
		for _, v := range c.want {
			if !slices.Contains(c.code, v) {
				t.Errorf("app.%s lacks %s (12 §4.6)", c.name, v)
			}
		}
	}
	for name, base := range map[string]string{
		"Blueprint_Install_Wall": "Wall", "Blueprint_Wall": "Wall", "Corpse_Human": "Human",
		"AptitudeStrong_Shooting": "Shooting", "Granite_RoughHewn": "Granite", "Granite_Rough": "Granite",
		"Granite_Smooth": "Granite", "Corpse_": "", "Wall": "",
	} {
		if got := impliedBase(name); got != base {
			t.Errorf("impliedBase(%q) = %q, want %q", name, got, base)
		}
	}
}
