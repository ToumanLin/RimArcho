package app

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/content"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// naiveRef is the search refScan replaced: one bytes.Index per name and form.
func naiveRef(b []byte, name string) int {
	k := bytes.Index(b, []byte(">"+name+"<"))
	if k2 := bytes.Index(b, []byte("<"+name+">")); k2 >= 0 && (k < 0 || k2 < k) {
		k = k2
	}
	if k < 0 {
		return 0
	}
	return bytes.Count(b[:k], []byte{'\n'}) + 1
}

func TestRefScan(t *testing.T) {
	t.Parallel()
	b := []byte(`<?xml version="1.0"?>
<Defs>
  <!-- >Steel< in a comment counts, as it did -->
  <ThingDef ParentName="BuildingBase">
    <defName>Wall</defName>
    <costList>
      <Steel>5</Steel>
      <WoodLog>2</WoodLog>
    </costList>
    <li>ComponentIndustrial</li>
    <thingDef>Gun_Revolver</thingDef>
    <label>a > b</label><x>Gun_Revolver</x>
  </ThingDef>
</Defs>`)
	names := []string{"Steel", "WoodLog", "ComponentIndustrial", "Gun_Revolver", "Wall", "BuildingBase", "Missing", "costList"}
	want := map[string]int{}
	for i, n := range names {
		want[n] = i
	}
	got := map[int]int{}
	refScan(b, want, func(i, line int) {
		if _, dup := got[i]; dup {
			t.Errorf("%s reported twice", names[i])
		}
		got[i] = line
	})
	for i, n := range names {
		if got[i] != naiveRef(b, n) {
			t.Errorf("%s: line %d, the per-name search says %d", n, got[i], naiveRef(b, n))
		}
	}
}

func TestRefIndexFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(name, s string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	files := []refFile{
		{"a", "Defs/A.xml", write("A.xml", "<Defs><ThingDef><costList><Steel>1</Steel></costList></ThingDef></Defs>")},
		{"b", "Defs/B.xml", write("B.xml", "<Defs><RecipeDef><li>Steel</li><li>Plasteel</li><description>no Gold here</description></RecipeDef></Defs>")},
		{"b", "Defs/gone.xml", filepath.Join(dir, "gone.xml")},
	}
	var read []refRead
	for i, f := range files {
		read = append(read, refRead{at: i, m: &store.Mod{ID: f.Inst}, as: content.Asset{Rel: f.Rel, Path: f.Path}})
	}
	ents, failed, _ := readRefEntries(read, refSource{workers: 8})
	if len(failed) != 1 || failed[0] != 2 {
		t.Fatalf("not read: %v, want the missing file", failed)
	}
	x := &refIndex{key: "k1", mods: []refMod{{"sa", 1}, {"sb", 2}}, files: files, ents: ents}
	check := func(x *refIndex, name string, want ...int) {
		t.Helper()
		got := x.filesWith(name)
		if len(got) != len(want) {
			t.Fatalf("%s: files %v, want %v", name, got, want)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("%s: files %v, want %v", name, got, want)
			}
		}
	}
	check(x, "Steel", 0, 1)
	check(x, "Plasteel", 1)
	check(x, "Gold") // inside text with spaces: not a reference
	check(x, "Uranium")
	a := &App{Home: dir}
	path := filepath.Join(dir, "refindex", "k1.idx")
	if err := a.writeRefIndex(path, x); err != nil {
		t.Fatal(err)
	}
	y, err := readRefIndex(path, "k1")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(y.mods, x.mods) || len(y.files) != 3 || y.files[1] != files[1] || len(y.ents) != len(x.ents) {
		t.Fatalf("read back %+v", y)
	}
	check(y, "Steel", 0, 1)
	if _, err := readRefIndex(path, "k2"); err == nil {
		t.Fatal("an index read under another set's key")
	}
	b, _ := os.ReadFile(path)
	os.WriteFile(path, b[:len(b)-3], 0o644)
	if _, err := readRefIndex(path, "k1"); err == nil {
		t.Fatal("a truncated index was read")
	}
	// only refIndexKeep indexes stay
	for i := 0; i < refIndexKeep+3; i++ {
		a.writeRefIndex(filepath.Join(dir, "refindex", string(rune('a'+i))+".idx"), x)
	}
	es, _ := os.ReadDir(filepath.Join(dir, "refindex"))
	if len(es) != refIndexKeep {
		t.Fatalf("%d indexes kept, want %d", len(es), refIndexKeep)
	}
}

// 18 §2: a check of a list in which one Mod changed indexes that Mod's files and takes the
// others' entries from the newest index, instead of opening every Def and patch file of the
// list again after each edit (5,400 files for 200 Mods). The index is the one a full build
// makes. A file that could not be read is read again the next time.
func TestRule18RefIndexReadsOnlyTheChangedMods(t *testing.T) {
	dir := t.TempDir()
	st := &LoadoutState{Ix: &Index{Env: &env.Environment{GameVersion: "1.6.4633"}}}
	var mods []*store.Mod
	for i := range 6 {
		m := &store.Mod{ID: fmt.Sprint("m", i), SnapID: int64(i + 1), PackageID: fmt.Sprint("t.m", i), RealPath: filepath.Join(dir, fmt.Sprint(i))}
		for _, sub := range []string{"Defs", "Patches"} {
			os.MkdirAll(filepath.Join(m.RealPath, sub), 0o755)
			os.WriteFile(filepath.Join(m.RealPath, sub, "x.xml"), fmt.Appendf(nil, "<Defs><li>Shared</li><li>Own%d%s</li></Defs>", i, sub), 0o644)
		}
		mods = append(mods, m)
	}
	var mu sync.Mutex
	var read []string
	locked := ""
	refReadFile = func(p string) ([]byte, error) {
		mu.Lock()
		defer mu.Unlock()
		read = append(read, p)
		if p == locked {
			return nil, os.ErrPermission
		}
		return os.ReadFile(p)
	}
	defer func() { refReadFile = os.ReadFile }()
	build := func(old *refIndex, opened int, mods ...*store.Mod) *refIndex {
		t.Helper()
		read = nil
		x := buildRefIndex(st, "k", mods, old, refSource{workers: 8})
		if len(read) != opened {
			t.Fatalf("opened %d files, want %d: %v", len(read), opened, read)
		}
		if x.read != opened { // what the slow-check report says (RefIndexBuild)
			t.Fatalf("says it read %d files, opened %d", x.read, opened)
		}
		if locked == "" {
			full := buildRefIndex(st, "k", mods, nil, refSource{workers: 8})
			if full.read = x.read; !reflect.DeepEqual(x, full) {
				t.Fatalf("not the index of a full build:\n%+v\n%+v", x, full)
			}
		}
		return x
	}
	five := build(nil, 10, mods[:5]...)
	build(five, 2, mods...)                                                                                     // one enabled
	build(five, 0, mods[0], mods[1], mods[3], mods[4])                                                          // one disabled
	build(five, 0, mods[4], mods[2], mods[0], mods[1], mods[3])                                                 // moved
	build(five, 2, mods[5], mods[3], mods[2])                                                                   // all at once
	changed := &store.Mod{ID: mods[2].ID, SnapID: 99, PackageID: mods[2].PackageID, RealPath: mods[2].RealPath} // updated
	build(five, 2, mods[0], mods[1], changed, mods[3], mods[4])
	locked = filepath.Join(mods[5].RealPath, "Defs", "x.xml")
	six := build(five, 2, mods...)
	locked = ""
	build(six, 2, mods...)
}
