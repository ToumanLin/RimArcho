package dotnet

import (
	"path/filepath"
	"reflect"
	"testing"
)

// The memoized Member and MethodIL answer as the uncached reads do, on every token and
// method of a real compiled assembly, the first time and again.
func TestMemberAndILMemo(t *testing.T) {
	dlls, _ := filepath.Glob(filepath.Join("..", "..", "testdata", "dotnet", "bin", "*.dll"))
	if len(dlls) == 0 {
		t.Fatal("no fixture assemblies")
	}
	for _, p := range dlls {
		a, err := Open(p)
		if err != nil {
			t.Fatal(err)
		}
		sizes := map[uint32]int{0x06: len(a.methods), 0x0A: len(a.members), 0x2B: len(a.methSpecs), 0x04: len(a.fields)}
		for table, n := range sizes {
			for row := 0; row <= n+1; row++ { // row 0 and n+1 are out of range
				tok := table<<24 | uint32(row)
				want, wok := a.member(tok)
				for range 2 {
					got, ok := a.Member(tok)
					if ok != wok || !reflect.DeepEqual(got, want) {
						t.Fatalf("%s token %#x: %+v %v, want %+v %v", filepath.Base(p), tok, got, ok, want, wok)
					}
				}
			}
		}
		for row := uint32(0); row <= uint32(a.MethodCount())+1; row++ {
			want := DecodeIL(a.Body(row))
			for range 2 {
				if got := a.MethodIL(row); len(got)+len(want) > 0 && !reflect.DeepEqual(got, want) {
					t.Fatalf("%s method %d: IL differs", filepath.Base(p), row)
				}
			}
		}
	}
}
