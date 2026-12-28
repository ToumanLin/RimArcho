package analyze

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/content"
	"github.com/ToumanLin/RimArcho/internal/harmony"
)

// memPacks is a FileCache in memory.
type memPacks struct {
	mu    sync.Mutex
	m     map[string][]byte
	saves int
}

func (c *memPacks) LoadPack(inst string) []byte { c.mu.Lock(); defer c.mu.Unlock(); return c.m[inst] }
func (c *memPacks) SavePack(inst string, b []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.saves++
	c.m[inst] = b
}

// packHome is two enabled Mods and a disabled one with Defs, a patch that fails and one
// whose target is only in another version's folder; every file is an hour old.
func packHome(t *testing.T) []*Mod {
	root := t.TempDir()
	var mods []*Mod
	for i, n := range []string{"a", "b", "off"} {
		m := &Mod{Instance: n, Pkg: "t." + n, Name: n, Pos: (i + 1) % 3, Dir: filepath.Join(root, n), SnapHash: []byte(n)}
		if n == "off" {
			m.Pos = 0
		} else {
			m.Pos = i + 1
		}
		mods = append(mods, m)
		for j := range 5 {
			write(t, filepath.Join(m.Dir, "Defs", string(rune('a'+j))+".xml"),
				"<Defs><ThingDef><defName>"+n+string(rune('A'+j))+"</defName><label>x</label></ThingDef></Defs>")
		}
	}
	write(t, filepath.Join(mods[0].Dir, "1.7", "Defs", "Old.xml"), "<Defs><ThingDef><defName>OldOnly</defName></ThingDef></Defs>")
	write(t, filepath.Join(mods[0].Dir, "1.6", "x.txt"), "") // the folder that loads
	op := func(def string) string {
		return `<Operation Class="PatchOperationReplace"><xpath>Defs/ThingDef[defName="` + def + `"]/label</xpath><value><label>y</label></value></Operation>`
	}
	write(t, filepath.Join(mods[0].Dir, "Patches", "P.xml"), "<Patch>"+op("bB")+op("OldOnly")+op("offA")+op("Nowhere")+"</Patch>")
	age(t, root)
	return mods
}

func age(t *testing.T, root string) {
	old := time.Now().Add(-time.Hour)
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			err = os.Chtimes(p, old, old)
		}
		if err != nil {
			t.Fatal(err)
		}
		return nil
	})
}

// countReads counts the files a run opens, by base name.
func countReads(t *testing.T, in *Input) func() string {
	var mu sync.Mutex
	var got []string
	add := func(p string) {
		mu.Lock()
		got = append(got, filepath.Base(filepath.Dir(filepath.Dir(p)))+"/"+filepath.Base(p))
		mu.Unlock()
	}
	in.read = func(p string, now func() time.Time) fileRead { add(p); return timedRead(p, now) }
	old := readFile
	readFile = func(p string) ([]byte, error) { add(p); return old(p) }
	t.Cleanup(func() { readFile = old })
	return func() string { mu.Lock(); defer mu.Unlock(); return strings.Join(got, " ") }
}

// TestRule05PackedFiles: a check opens an enabled Mod's Def and patch files once, and later
// checks take them from the Mod's pack with the same result (05 §5.1, #34): the files of
// another version's folder that a failed patch is explained by, too. A file whose time or
// size changed is read again, alone; a Mod with another snapshot is read again whole,
// whatever its times say; a damaged pack, too.
func TestRule05PackedFiles(t *testing.T) {
	mods := packHome(t)
	run := func(c FileCache) (out, opened string, st Stats) {
		t.Helper()
		in := Input{Mods: mods, MM: "1.6", Workers: 2, Files: c}
		reads := countReads(t, &in)
		o, err := Run(in)
		if err != nil {
			t.Fatal(err)
		}
		return outputJSON(t, o), reads(), o.Stats
	}
	want, opened, _ := run(nil)
	if !strings.Contains(opened, "1.7/Old.xml") {
		t.Fatalf("the other version's file was not read: %s", opened)
	}
	c := &memPacks{m: map[string][]byte{}}
	if got, _, st := run(c); got != want || st.DefTimes.Enabled.Packed != 0 || c.saves != 2 {
		t.Errorf("first check: same %v, %d packed, %d saved", got == want, st.DefTimes.Enabled.Packed, c.saves)
	}
	const off = 5 // the disabled Mod's facts have no store here
	if got, opened, st := run(c); got != want || len(strings.Fields(opened)) != off || st.DefTimes.Enabled.Packed != 10 || st.DefTimes.Enabled.Files != 10 || c.saves != 2 {
		t.Errorf("repeat: same %v, %d packed of %d, %d saved, opened %s", got == want, st.DefTimes.Enabled.Packed, st.DefTimes.Enabled.Files, c.saves, opened)
	}

	// changed since, not scanned yet: the time says so
	f := filepath.Join(mods[1].Dir, "Defs", "b.xml")
	write(t, f, "<Defs><ThingDef><defName>bZ</defName><label>x</label></ThingDef></Defs>") // same size
	at := time.Now().Add(-time.Minute)
	os.Chtimes(f, at, at)
	want, _, _ = run(nil)
	if got, opened, _ := run(c); got != want || len(strings.Fields(opened)) != off+1 {
		t.Errorf("a changed file: same %v, opened %s", got == want, opened)
	}
	// changed with its time kept: the scan's snapshot says so
	write(t, f, "<Defs><ThingDef><defName>bB</defName><label>x</label></ThingDef></Defs>")
	os.Chtimes(f, at, at)
	mods[1].SnapHash = []byte("b2")
	want, _, _ = run(nil)
	if got, opened, _ := run(c); got != want || len(strings.Fields(opened)) != off+5 {
		t.Errorf("another snapshot: same %v, opened %s", got == want, opened)
	}
	for i, b := range [][]byte{nil, []byte("RAFP1"), c.m["a"][:len(c.m["a"])-3], append([]byte(nil), c.m["a"]...)} {
		if i == 3 {
			b[len(b)-2] ^= 0xff // inside a file's frame: its checksum
		}
		c.m["a"] = b
		if got, _, _ := run(c); got != want {
			t.Errorf("damaged pack %d: another result", i)
		}
	}
	// changed within the clock's step: not packed
	now := time.Now()
	os.Chtimes(f, now, now)
	run(c)
	if _, opened, _ := run(c); !strings.Contains(opened, "b/b.xml") {
		t.Errorf("a file changed just now was packed: opened %s", opened)
	}
}

// sumCache is a memCache that knows DLLs by their listing.
type sumCache struct {
	memCache
	sums map[string]string
}

func sumKey(f DLLFile) string {
	return strings.Join([]string{f.Instance, f.Rel, string(f.Snap), time.Unix(0, f.MTime).String()}, "|")
}
func (c *sumCache) Sum(f DLLFile) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, ok := c.sums[sumKey(f)]
	return s, ok
}
func (c *sumCache) PutSum(f DLLFile, s string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sums[sumKey(f)] = s
}

// TestRule05UnchangedDLLsStayClosed: a check does not open a DLL that is listed as it was
// when an earlier check read it, and has the same facts and sum (05 §5.3, #34); one with
// another time or another snapshot of its Mod is opened.
func TestRule05UnchangedDLLsStayClosed(t *testing.T) {
	root := t.TempDir()
	m := &Mod{Instance: "a", Pkg: "t.a", Name: "a", Pos: 1, Dir: filepath.Join(root, "a"), SnapHash: []byte("a")}
	for _, n := range []string{"ModA.dll", "ModManual.dll"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "dotnet", "bin", n))
		if err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(m.Dir, "Assemblies", n), string(b))
	}
	age(t, root)
	var opened atomic.Int32
	oldFile, oldRead := readDLLFile, readDLL
	readDLLFile = func(p string) ([]byte, error) { opened.Add(1); return oldFile(p) }
	readDLL = func(p string, s bool) (*harmony.Assembly, error) { opened.Add(1); return oldRead(p, s) }
	t.Cleanup(func() { readDLLFile, readDLL = oldFile, oldRead })
	c := &sumCache{memCache{m: map[string][]byte{}}, map[string]string{}}
	run := func(want int32) string {
		t.Helper()
		opened.Store(0)
		o, err := Run(Input{Mods: []*Mod{m}, MM: "1.6", Assemblies: c})
		if err != nil {
			t.Fatal(err)
		}
		if n := opened.Load(); n != want {
			t.Errorf("%d opens of DLLs, want %d", n, want)
		}
		for _, a := range o.Assemblies {
			if a.Sum == "" {
				t.Errorf("%s has no sum", a.File)
			}
		}
		return outputJSON(t, o)
	}
	first := run(4) // each for its sum, then for its facts
	if got := run(0); got != first {
		t.Error("another result without opening the DLLs")
	}
	at := time.Now().Add(-time.Minute)
	os.Chtimes(filepath.Join(m.Dir, "Assemblies", "ModA.dll"), at, at)
	run(1) // the same content: its facts are known
	m.SnapHash = []byte("a2")
	run(2)
	readDLLFile = func(string) ([]byte, error) { return nil, errors.New("opened") }
	run(0)
}

// TestRule18PacksKeepOnlyTheirFrames: the packs stay in memory while the document is built, so
// each file's frame takes its own size there, not the room the encoder made for the whole file
// (a big list: 60 MB instead of 17; 18 §2).
func TestRule18PacksKeepOnlyTheirFrames(t *testing.T) {
	t.Parallel()
	body := []byte("<Defs>" + strings.Repeat("<ThingDef><label>x</label></ThingDef>", 400) + "</Defs>")
	m := &Mod{Instance: "a", SnapHash: []byte("a")}
	start := time.Now()
	ps := newPacks(&memPacks{m: map[string][]byte{}}, []*Mod{m}, start)
	var as []content.Asset
	for _, n := range []string{"A", "B"} {
		as = append(as, content.Asset{Rel: n, Path: n, Size: int64(len(body)), MTime: start.Add(-time.Hour).UnixNano()})
	}
	ps.list(m, as)
	for _, a := range as {
		ps.keep(a.Path, body)
	}
	for _, a := range as {
		if z := ps.mods["a"].files[a.Rel].z; len(z) == 0 || cap(z) > len(z)+64 || cap(z) > len(body)/4 {
			t.Errorf("%s: a frame of %d bytes holds %d for a file of %d", a.Rel, len(z), cap(z), len(body))
		}
		if b, ok := ps.get(a.Path); !ok || string(b) != string(body) {
			t.Errorf("%s reads back differently (%v)", a.Rel, ok)
		}
	}
}
