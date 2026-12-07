package analyze

import "testing"

// TestRule17W3AOperationDescriptions: 17 §6: a failed operation is described as the game's
// ToString prints it: PatchOperationAdd(xpath), Sequence(count=N, lastFailedOperation=…),
// FindMod(names), attribute operations (xpath)(attribute).
func TestRule17W3AOperationDescriptions(t *testing.T) {
	add := &Op{Class: "PatchOperationAdd", Known: true, XPath: `Defs/ThingDef[defName="X"]`}
	other := &Op{Class: "PatchOperationRemove", Known: true, XPath: "Defs/Y"}
	for _, c := range []struct {
		op   *Op
		want string
	}{
		{add, `Verse.PatchOperationAdd(Defs/ThingDef[defName="X"])`},
		{&Op{Class: "PatchOperationSequence", Known: true, ops: []*Op{other, add}}, "Verse.PatchOperationSequence(count=2)"},
		{&Op{Class: "PatchOperationSequence", Known: true, ops: []*Op{other, add}, lastFailed: add},
			`Verse.PatchOperationSequence(count=2, lastFailedOperation=Verse.PatchOperationAdd(Defs/ThingDef[defName="X"]))`},
		{&Op{Class: "PatchOperationFindMod", Known: true, mods: []string{"Mod A", "Mod B"}}, "Verse.PatchOperationFindMod(Mod A, Mod B)"},
		{&Op{Class: "PatchOperationAttributeSet", Known: true, XPath: "Defs/Z", attribute: "Abstract"}, "Verse.PatchOperationAttributeSet(Defs/Z)(Abstract)"},
		{&Op{Class: "MyMod.CustomOp", XPath: "Defs/Z"}, "MyMod.CustomOp"},
	} {
		if got := c.op.String(); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}
