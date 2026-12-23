package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/analyze"
	"github.com/ToumanLin/RimArcho/internal/harmony"
)

// The Harmony fact cache (05 §5.3): one pack a check reads once and writes once; what one
// check stores the next returns, facts and sums; a file of an earlier version moves into
// the pack; entries nothing used for asmCacheUnused go; a check that changed nothing writes
// nothing; a damaged pack is an empty one.
func TestDLLPack(t *testing.T) {
	a := &App{Home: t.TempDir()}
	c := a.assemblyCache()
	asm := &harmony.Assembly{Types: []string{"A.B", "A.B+C"}, Patches: []harmony.Patch{{PatchType: "P", PatchMethod: "Pre", Kind: harmony.Prefix,
		TargetType: "Verse.Pawn", TargetMethod: "Tick", Skips: true}}, Manual: true, UsesHarm: true, IDs: []string{"x.y"},
		ManualCalls: 2, ManualResolved: 1, Unresolved: map[string]int{"field": 1}}
	if _, ok := c.Get("k1"); ok {
		t.Fatal("empty cache hit")
	}
	f := analyze.DLLFile{Instance: "i", Rel: "Assemblies/A.dll", Snap: []byte{1, 2}, Size: 10, MTime: 20}
	c.Put("k1", asm)
	c.PutSum(f, "s1")
	c.facts["old"] = packEntry{used: time.Now().Add(-asmCacheUnused - time.Hour).Unix(), value: []byte("v")}
	c.save()
	legacy := filepath.Join(c.c.dir, "legacy.json")
	b, _ := json.Marshal(asm)
	os.WriteFile(legacy, b, 0o644)

	next := a.assemblyCache()
	for _, k := range []string{"k1", "legacy"} {
		if got, ok := next.Get(k); !ok || !reflect.DeepEqual(got, asm) {
			t.Errorf("next check: Get(%s) = %+v, %v; want %+v", k, got, ok, asm)
		}
	}
	if s, ok := next.Sum(f); !ok || s != "s1" {
		t.Errorf("next check: Sum = %q, %v", s, ok)
	}
	for name, g := range map[string]analyze.DLLFile{
		"size":     {Instance: "i", Rel: f.Rel, Snap: f.Snap, Size: 11, MTime: 20},
		"time":     {Instance: "i", Rel: f.Rel, Snap: f.Snap, Size: 10, MTime: 21},
		"snapshot": {Instance: "i", Rel: f.Rel, Snap: []byte{1, 3}, Size: 10, MTime: 20},
	} {
		if _, ok := next.Sum(g); ok {
			t.Errorf("a DLL with another %s has a sum", name)
		}
	}
	if _, ok := next.Get("old"); ok {
		t.Error("an entry nothing used was kept")
	}
	next.save()
	os.Remove(legacy)
	third := a.assemblyCache()
	if got, ok := third.Get("legacy"); !ok || !reflect.DeepEqual(got, asm) {
		t.Errorf("a file of an earlier version did not move into the pack: %+v, %v", got, ok)
	}
	pack := filepath.Join(c.c.dir, dllPackFile)
	old := time.Now().Add(-time.Hour)
	os.Chtimes(pack, old, old)
	third.save() // nothing changed
	if fi, _ := os.Stat(pack); time.Since(fi.ModTime()) < 30*time.Minute {
		t.Error("a check that changed nothing wrote the pack")
	}
	b, _ = os.ReadFile(pack)
	b[len(b)/2] ^= 0xff
	os.WriteFile(pack, b, 0o644)
	if _, ok := a.assemblyCache().Get("k1"); ok {
		t.Error("a damaged pack was read")
	}
	var none *dllPack
	none.save() // no data directory
	if (&App{}).assemblyCache() != nil {
		t.Error("a cache without a data directory")
	}
}

// A cache folder's prune keeps what a check used and what was used lately, and removes the
// rest and stale temporary files (asmCache); a pack in use gets a new time.
func TestCacheFolderPrune(t *testing.T) {
	a := &App{Home: t.TempDir()}
	d := a.filePacks()
	for _, k := range []string{"used", "lately", "unused"} {
		d.SavePack(k, []byte(k))
	}
	at := func(k string) string { return filepath.Join(d.c.dir, packName(k)) }
	old := time.Now().Add(-asmCacheUnused - time.Hour)
	tmp := filepath.Join(d.c.dir, "123.tmp")
	os.WriteFile(tmp, nil, 0o644)
	for _, p := range []string{at("used"), at("unused"), tmp} {
		os.Chtimes(p, old, old)
	}
	next := a.filePacks()
	if b := next.LoadPack("used"); string(b) != "used" {
		t.Fatalf("LoadPack = %q", b)
	}
	next.prune()
	for p, want := range map[string]bool{at("used"): true, at("lately"): true, at("unused"): false, tmp: false} {
		if _, err := os.Stat(p); (err == nil) != want {
			t.Errorf("%s kept = %v, want %v", filepath.Base(p), err == nil, want)
		}
	}
	if fi, _ := os.Stat(at("used")); time.Since(fi.ModTime()) > time.Minute {
		t.Error("a used pack's time was not refreshed")
	}
	var none *filePackDir
	none.prune()
}

// The API check cache (05 §5.3): one pack file a check reads once and writes once; a later
// check reads what an earlier one stored, a file of an earlier version moves into the pack,
// entries nothing used for asmCacheUnused go, and a check that changed nothing writes
// nothing.
func TestAPICachePack(t *testing.T) {
	a := &App{Home: t.TempDir()}
	c := a.apiCheckCache()
	if _, ok := c.Get("k1"); ok {
		t.Fatal("empty cache hit")
	}
	c.Put("k1", []byte(`{"Deps":{"A":"x"}}`))
	c.Put("name-1", []byte("Some.Assembly"))
	c.Put("bad", []byte("a\tb"))
	if b, ok := c.Get("k1"); !ok || string(b) != `{"Deps":{"A":"x"}}` {
		t.Fatalf("Get = %q, %v", b, ok)
	}
	// an entry of an earlier check that nothing used for a long time, and a file of an
	// earlier version
	c.pack["old"] = apiEntry{used: time.Now().Add(-asmCacheUnused - time.Hour).Unix(), value: []byte("v")}
	legacy := filepath.Join(c.c.dir, "legacy.json")
	c.save()
	os.WriteFile(legacy, []byte(`{"Result":{}}`), 0o644)

	next := a.apiCheckCache()
	for k, want := range map[string]string{"k1": `{"Deps":{"A":"x"}}`, "name-1": "Some.Assembly", "legacy": `{"Result":{}}`} {
		if b, ok := next.Get(k); !ok || string(b) != want {
			t.Errorf("next check: Get(%s) = %q, %v; want %q", k, b, ok, want)
		}
	}
	for _, k := range []string{"bad", "old"} {
		if _, ok := next.Get(k); ok {
			t.Errorf("next check: %s kept", k)
		}
	}
	next.save()
	os.Remove(legacy)
	third := a.apiCheckCache()
	if b, ok := third.Get("legacy"); !ok || string(b) != `{"Result":{}}` {
		t.Errorf("a file of an earlier version did not move into the pack: %q, %v", b, ok)
	}
	pack := filepath.Join(c.c.dir, apiPackFile)
	old := time.Now().Add(-time.Hour)
	os.Chtimes(pack, old, old)
	third.save() // nothing changed
	if fi, _ := os.Stat(pack); time.Since(fi.ModTime()) < 30*time.Minute {
		t.Error("a check that changed nothing wrote the pack")
	}
	var none *apiCache
	none.save()
}
