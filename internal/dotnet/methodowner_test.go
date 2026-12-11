package dotnet

import (
	"math/rand"
	"testing"

	"github.com/saferwall/pe"
)

// methodOwner's index answers as the row-by-row scan does, for ordered MethodList columns and
// for the disordered ones and zeros a DLL made to mislead may carry.
func TestMethodOwnerIndexIsTheScan(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for n := 0; n < 3000; n++ {
		a := &Assembly{}
		ordered := n%2 == 0
		var next uint32 = 1
		for k := r.Intn(12); k > 0; k-- {
			var ml uint32
			switch {
			case r.Intn(6) == 0:
				ml = 0
			case ordered:
				next += uint32(r.Intn(3))
				ml = next
			default:
				ml = uint32(r.Intn(20))
			}
			a.typeDefs = append(a.typeDefs, pe.TypeDefTableRow{MethodList: ml})
		}
		a.indexOwners()
		for m := uint32(0); m < 25; m++ {
			if got, want := a.methodOwner(m), a.methodOwnerScan(m); got != want {
				t.Fatalf("MethodList %v, method %d: index %d, scan %d", a.typeDefs, m, got, want)
			}
		}
	}
}
