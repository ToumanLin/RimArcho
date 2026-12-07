package analyze

import (
	"os"
	"regexp"
	"testing"
)

// 17 §7.4 "Repeated work in a check": not-found reasons keep at most 64 MiB of files read
// once per run (sim.readOnce, TestReadOnce), and the Mods a patch depends on are searched
// in package ID order, so the evidence names them in the same order every run; Harmony and
// the official content are not searched.
func TestRule17DependencyOwnersInPackageIDOrder(t *testing.T) {
	if readOnceCap != 64<<20 {
		t.Errorf("readOnceCap %d, want 64 MiB", readOnceCap)
	}
	pkgs := []string{"z.last", "a.first", "m.middle", "brrainz.harmony", "ludeon.rimworld.ideology"}
	k := &knowledge{byPkg: map[string][]*Mod{}}
	deps := map[string]bool{}
	for _, p := range pkgs {
		k.byPkg[p] = []*Mod{{Instance: p, Pkg: p}}
		deps[p] = true
	}
	s := &sim{}
	for range 20 { // map order differs between runs
		var got []string
		for _, m := range s.intendedOwners(guard{}, deps, k) {
			got = append(got, m.Instance)
		}
		if len(got) != 3 || got[0] != "a.first" || got[1] != "m.middle" || got[2] != "z.last" {
			t.Fatalf("dependency Mods searched as %v, want [a.first m.middle z.last]", got)
		}
	}
}

// 17 §7.4 "Parsing pipeline": with the disk type unknown a check opens 8 files at once, or
// twice the workers, at most 16 (CONFLICT: spec stale, test follows code: the spec omits the
// cap of 16); the disabled Mods' Defs parse on half the workers, at least one.
func TestRule17ReadersAndDisabledWorkers(t *testing.T) {
	for _, c := range []struct{ workers, want int }{{2, 8}, {6, 12}, {12, 16}} {
		if got := DefaultReaders(c.workers); got != c.want {
			t.Errorf("DefaultReaders(%d) = %d, want %d", c.workers, got, c.want)
		}
	}
	b, err := os.ReadFile("inactive.go")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`parseOrdered\(paths, max\(1, in\.Workers/2\),`).Match(b) {
		t.Error("inactive.go: the disabled Mods' Defs no longer parse on max(1, Workers/2) workers")
	}
}
