package looks

import (
	"reflect"
	"testing"
)

// stamped gives each Mod a stamp, as the app does from its snapshot and load folders.
func stamped(mods []Mod, gen string) []Mod {
	out := append([]Mod(nil), mods...)
	for i := range out {
		out[i].Stamp = out[i].ID + "|" + gen
	}
	return out
}

// A Build that reuses the Mods' scans from a ScanCache gives the index a Build without it
// gives, also after the cache was filled for another order (positions, overrides, identical
// copies and inherited Defs are per Build), and reads only the Mods whose stamp changed
// (18 §2 "Common operations": a save with a generated Mod builds the index after each edit).
func TestScanCacheSameIndexReadsOnlyChanged(t *testing.T) {
	base := t.TempDir()
	core, a, b, c := newMod(t, base, "Core"), newMod(t, base, "A"), newMod(t, base, "B"), newMod(t, base, "C")
	core.defs("core.xml", defsCore)
	a.defs("Sub/a.xml", defsA)
	a.tex(1, "T/X_south.png", "T/X_east.png", "T/Y.png", "Things/Item/Gun.png")
	b.tex(1, "T/X_south.png", "T/Y.png") // identical copies of A's
	c.tex(2, "T/X_south.png", "Things/Item/GunFancy_south.png")
	c.defs("c.xml", `<ThingDef ParentName="GunParent"><defName>CGun</defName></ThingDef>`)
	order := plan(core, a, b, c)
	order[0].Official = true
	want := build(t, order, Options{})

	cache := &ScanCache{}
	other := stamped([]Mod{order[3], order[2], order[1], order[0]}, "1")
	for i := range other {
		other[i].Pos = i
	}
	build(t, other, Options{Scans: cache})
	if cache.Len() != 4 {
		t.Fatalf("kept %d scans", cache.Len())
	}
	h := headerReads.Load()
	got := build(t, stamped(order, "1"), Options{Scans: cache})
	if n := headerReads.Load() - h; n != 0 {
		t.Fatalf("unchanged Mods read %d texture headers again", n)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatal("the index from kept scans differs from a full build")
	}
	// the cache's scans are not the index's: a second reuse still gives the same index
	if again := build(t, stamped(order, "1"), Options{Scans: cache}); !reflect.DeepEqual(again, want) {
		t.Fatal("a second reuse differs")
	}
	// C changed (a new stamp): only C is read again, and its new texture is in the index
	c.tex(3, "T/New.png")
	next := stamped(order, "1")
	next[3].Stamp = "C|2"
	h = headerReads.Load()
	idx := build(t, next, Options{Scans: cache})
	if n := headerReads.Load() - h; n != 3 {
		t.Fatalf("read %d headers, want C's 3", n)
	}
	if idx.ByID["t/new"] == nil {
		t.Fatal("C's new texture is missing")
	}
	cache.Drop()
	if cache.Len() != 0 {
		t.Fatal("drop kept scans")
	}
}
