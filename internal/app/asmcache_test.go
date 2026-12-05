package app

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/harmony"
)

// The Harmony fact cache (05 §5.3): what Put stores Get returns; a check's prune keeps what
// it used and what was used lately, and removes the rest and stale temporary files.
func TestAssemblyFileCache(t *testing.T) {
	a := &App{Home: t.TempDir()}
	c := a.assemblyCache()
	asm := &harmony.Assembly{Types: []string{"A.B", "A.B+C"}, Patches: []harmony.Patch{{PatchType: "P", PatchMethod: "Pre", Kind: harmony.Prefix,
		TargetType: "Verse.Pawn", TargetMethod: "Tick", Skips: true}}, Manual: true, UsesHarm: true, IDs: []string{"x.y"},
		ManualCalls: 2, ManualResolved: 1, Unresolved: map[string]int{"field": 1}}
	if _, ok := c.Get("k1"); ok {
		t.Fatal("empty cache hit")
	}
	c.Put("k1", asm)
	got, ok := c.Get("k1")
	if !ok || !reflect.DeepEqual(got, asm) {
		t.Fatalf("Get = %+v, %v; want %+v", got, ok, asm)
	}
	old := time.Now().Add(-asmCacheUnused - time.Hour)
	for _, k := range []string{"k1", "used-lately"} {
		c.Put(k, asm)
	}
	c.Put("unused", asm)
	os.Chtimes(c.file("unused"), old, old)
	os.Chtimes(c.file("k1"), old, old)
	tmp := filepath.Join(c.dir, "123.tmp")
	os.WriteFile(tmp, nil, 0o644)
	os.Chtimes(tmp, old, old)

	next := a.assemblyCache() // the next check uses only k1, whose old time Get refreshes
	if _, ok := next.Get("k1"); !ok {
		t.Fatal("k1 gone")
	}
	next.prune()
	for name, want := range map[string]bool{"k1.json": true, "used-lately.json": true, "unused.json": false, "123.tmp": false} {
		if _, err := os.Stat(filepath.Join(c.dir, name)); (err == nil) != want {
			t.Errorf("%s kept = %v, want %v", name, err == nil, want)
		}
	}
	if fi, _ := os.Stat(c.file("k1")); time.Since(fi.ModTime()) > time.Minute {
		t.Error("a used entry's time was not refreshed")
	}
	var none *asmCache
	none.prune() // no data directory
	if (&App{}).assemblyCache() != nil {
		t.Error("a cache without a data directory")
	}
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
