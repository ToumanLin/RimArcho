package analyze

import (
	"fmt"
	"testing"
)

// A failed patch target with thousands of possible names in one enabled owner (#34).
func BenchmarkMissingPatchOwner(b *testing.B) {
	mods := []*Mod{{Instance: "owner", Pkg: "fixture.owner", Pos: 1}}
	defs := map[string][]DefFact{}
	for i := range 4096 {
		defs["owner"] = append(defs["owner"], DefFact{Type: "ThingDef", DefName: fmt.Sprintf("Fixture_Weapon_%06d_Secondary", i)})
	}
	k := newKnowledge(mods, defs, nil)
	tg := target{typ: "ThingDef", key: "Fixture_Weapon_004200_Secondary"}
	_ = similar(tg, mods, k)
	b.ReportAllocs()
	for b.Loop() {
		if len(similar(tg, mods, k)) != 3 {
			b.Fatal("missing suggestions")
		}
	}
}

func referencePatchDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			c := 1
			if ra[i-1] == rb[j-1] {
				c = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+c)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}

func TestPatchDistanceSharedEnds(t *testing.T) {
	names := []string{"", "a", "aa", "bb", "éaλβøß", "éλβøß", "éλβ", "éλβøß2", "😀xx😀", "😀x😀", "aaaabbbbb", "{{SECRET_ufyutzaj}}", "{{SECRET_oydfawbe}}"}
	for _, a := range names {
		for _, b := range names {
			if got, want := editDistance(a, b), referencePatchDistance(a, b); got != want {
				t.Fatalf("%q vs %q: got %d, want %d", a, b, got, want)
			}
		}
	}
}
