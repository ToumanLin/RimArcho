package analyze

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/finding"
)

// rule05Op finds a patch fact of inst whose description contains xpath.
func rule05Op(t *testing.T, out *Output, inst, xpath string) *PatchFact {
	t.Helper()
	for _, p := range out.Patches {
		if p.Instance == inst && strings.Contains(p.Desc, xpath) {
			return p
		}
	}
	t.Fatalf("no operation of %s with %s", inst, xpath)
	return nil
}

// 05 §4.4: a failed operation whose Def exists but whose rest of the XPath does not is
// node-absent, and one whose XPath names no Def is unclassified. 05 §4.3 Def layer: two Mods
// defining an abstract parent with the same Name is def.abstract-collision (warning), the
// Mod that loads last first among its subjects.
func TestRule05NodeAbsentUnclassifiedAbstractCollision(t *testing.T) {
	f := newFixture(t)
	d := f.mods["modd"]
	write(t, filepath.Join(d.Dir, "1.6", "Defs", "Abs.xml"), defs(`<ThingDef Name="BaseGun" Abstract="True"><label>d</label></ThingDef>`))
	write(t, filepath.Join(d.Dir, "1.6", "Patches", "E.xml"), patch(
		`<Operation Class="PatchOperationRemove"><xpath>Defs/ThingDef[defName="Gun_A"]/nosuch/deeper</xpath></Operation>`,
		`<Operation Class="PatchOperationRemove"><xpath>Defs/*[label="nothing has this"]/x</xpath></Operation>`,
	))
	out, err := Run(f.in)
	if err != nil {
		t.Fatal(err)
	}
	if p := rule05Op(t, out, "modd", "nosuch/deeper"); p.Result != ResultFailed || !slices.Equal(p.Reasons, []string{ReasonNodeAbsent}) {
		t.Errorf("Def exists, rest absent: %s %v, want failed [node-absent]", p.Result, p.Reasons)
	}
	if p := rule05Op(t, out, "modd", "nothing has this"); p.Result != ResultFailed || !slices.Equal(p.Reasons, []string{ReasonUnclassified}) {
		t.Errorf("no Def name: %s %v, want failed [unclassified]", p.Result, p.Reasons)
	}
	ac := findingsOf(out, "def.abstract-collision")
	if len(ac) != 1 || ac[0].Key != "BaseGun" || ac[0].Severity != finding.Warning || finding.InstID(ac[0].Subjects[0]) != "modd" || len(ac[0].Subjects) != 2 {
		t.Fatalf("def.abstract-collision = %+v", ac)
	}
}
