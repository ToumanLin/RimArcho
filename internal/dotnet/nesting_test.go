package dotnet

import (
	"testing"

	"github.com/saferwall/pe"
)

// A crafted assembly whose TypeRef is nested in itself, and whose TypeDef encloses itself,
// gives a name instead of overflowing the stack.
func TestSelfNestedNames(t *testing.T) {
	a := &Assembly{
		strs:     []byte("\x00T\x00"),
		typeRefs: []pe.TypeRefTableRow{{ResolutionScope: 1<<2 | 3, TypeName: 1}},
		typeDefs: []pe.TypeDefTableRow{{TypeName: 1}},
		nestedIn: map[uint32]uint32{1: 1},
	}
	if n := a.typeRefName(1); len(n) == 0 || n[0] != '?' {
		t.Fatalf("typeRef %q", n)
	}
	if n := a.typeDefName(1); len(n) == 0 || n[0] != '?' {
		t.Fatalf("typeDef %q", n)
	}
	if refs := a.APIRefs(); len(refs) != 0 {
		t.Fatalf("refs %+v", refs)
	}
}
