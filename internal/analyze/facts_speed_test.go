package analyze

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
)

// similarScan is similar as it was before #34: every enabled Def name, filtered by owner.
func similarScan(tg target, owners []*Mod, k *knowledge) []string {
	inOwner := map[string]bool{}
	for _, m := range owners {
		inOwner[m.Instance] = true
	}
	type cand struct {
		name string
		d    int
	}
	var cs []cand
	src := k.byDefName
	if tg.attr {
		src = k.byName
	}
	limit := max(3, len(tg.key)/3)
	for name, locs := range src {
		if abs(len(name)-len(tg.key)) > limit {
			continue
		}
		for _, l := range locs {
			if !inOwner[l.mod.Instance] || (tg.typ != "*" && l.fact.Type != tg.typ) {
				continue
			}
			if d := editDistance(strings.ToLower(name), strings.ToLower(tg.key)); d <= limit {
				cs = append(cs, cand{name, d})
			}
			break
		}
	}
	sort.Slice(cs, func(i, j int) bool {
		if cs[i].d != cs[j].d {
			return cs[i].d < cs[j].d
		}
		return cs[i].name < cs[j].name
	})
	var out []string
	for i := 0; i < len(cs) && i < 3; i++ {
		out = append(out, cs[i].name)
	}
	return out
}

// The owner index gives similar's answer of the full scan: same names, same order, for
// Def names and Name attributes, one type or any, names several Mods define.
func TestSimilarByOwnerMatchesScan(t *testing.T) {
	rnd := rand.New(rand.NewSource(34))
	types := []string{"ThingDef", "RecipeDef", "HediffDef"}
	var mods []*Mod
	defs := map[string][]DefFact{}
	for i := range 12 {
		m := &Mod{Instance: fmt.Sprintf("m%02d", i), Pkg: fmt.Sprintf("p.m%d", i), Pos: i + 1}
		if i%5 == 4 {
			m.Pos = 0 // disabled: never a candidate
		}
		mods = append(mods, m)
		for j := range 60 {
			f := DefFact{Type: types[rnd.Intn(len(types))]}
			name := fmt.Sprintf("Gun_%c%d", 'A'+rune(rnd.Intn(6)), rnd.Intn(40))
			if j%3 == 0 {
				f.Name = name + "Base"
			} else {
				f.DefName = name
			}
			defs[m.Instance] = append(defs[m.Instance], f)
		}
	}
	k := newKnowledge(mods, defs, nil)
	for trial := range 400 {
		var owners []*Mod
		for _, m := range mods {
			if m.Pos > 0 && rnd.Intn(3) == 0 {
				owners = append(owners, m)
			}
		}
		typ := "*"
		if trial%2 == 0 {
			typ = types[rnd.Intn(len(types))]
		}
		tg := target{typ: typ, key: fmt.Sprintf("Gun_%c%d", 'A'+rune(rnd.Intn(7)), rnd.Intn(45)), attr: trial%3 == 0}
		if tg.attr {
			tg.key += "Base"
		}
		got, want := similar(tg, owners, k), similarScan(tg, owners, k)
		if !slices.Equal(got, want) {
			t.Fatalf("%v owners %d: similar = %v, scan = %v", tg, len(owners), got, want)
		}
	}
}

// creator finds the operation whose run allocated a node, as the pass over every operation did.
func TestCreatorMatchesScan(t *testing.T) {
	rnd := rand.New(rand.NewSource(7))
	var tops []*topOp
	n := int32(100)
	for i := range 300 {
		o := &topOp{mod: &Mod{Instance: fmt.Sprint(i)}}
		if rnd.Intn(4) > 0 { // others ran but allocated nothing, or never ran (0, 0)
			o.allocFrom = n
			n += int32(rnd.Intn(5))
			o.allocTo = n
		}
		tops = append(tops, o)
	}
	s := &sim{}
	for node := int32(0); node < n+10; node++ {
		var want *topOp
		for _, o := range tops {
			if node >= o.allocFrom && node < o.allocTo {
				want = o
				break
			}
		}
		if got := s.creator(tops, node); got != want {
			t.Fatalf("node %d: creator = %v, scan = %v", node, got, want)
		}
	}
}

// otherDefs lists a Mod's folder once per run: later failed targets reuse the listing.
func TestOtherDefsListsOnce(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "1.5", "Defs", "Old.xml")
	if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old, []byte("<Defs/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := &Mod{Instance: "a", Dir: dir}
	s := &sim{folderOf: map[string][]string{"a": {filepath.Join(dir, "1.6")}}}
	first := s.otherDefs(m)
	if len(first) != 1 || first[0].Rel != "1.5/Defs/Old.xml" {
		t.Fatalf("otherDefs = %+v", first)
	}
	if err := os.RemoveAll(filepath.Join(dir, "1.5")); err != nil {
		t.Fatal(err)
	}
	if again := s.otherDefs(m); len(again) != 1 {
		t.Fatalf("second call listed the folder again: %+v", again)
	}
}

// folderDefs lists a conditional folder once per run: later failed targets reuse it.
func TestFolderDefsListsOnce(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "Mods", "VE", "Defs", "A.xml")
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f, []byte("<Defs/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := &Mod{Instance: "a", Dir: dir}
	s := &sim{}
	folder := filepath.Join(dir, "Mods", "VE")
	if first := s.folderDefs(m, folder); len(first) != 1 {
		t.Fatalf("folderDefs = %+v", first)
	}
	if err := os.RemoveAll(filepath.Join(dir, "Mods")); err != nil {
		t.Fatal(err)
	}
	if again := s.folderDefs(m, folder); len(again) != 1 {
		t.Fatalf("second call listed the folder again: %+v", again)
	}
}
