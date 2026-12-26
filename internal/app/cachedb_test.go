package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/modsec"
)

func report() *modsec.Report { return &modsec.Report{Version: modsec.Version} }

// TestRule05ReportsOfTwoWriters: two processes store reports at once and neither loses one,
// also when they end without closing the cache (05 §5.7 "Storage").
func TestRule05ReportsOfTwoWriters(t *testing.T) {
	a := &App{Home: t.TempDir()}
	const n = 100
	var wg sync.WaitGroup
	for w := range 2 {
		c := a.securityCache(true)
		t.Cleanup(c.shut) // after the reads below: a stopped process never gets here
		wg.Go(func() {
			for i := range n {
				c.PutMod(fmt.Sprintf("w%d-%d", w, i), report())
			}
		})
	}
	wg.Wait()
	r := a.securityCache(false)
	defer r.shut()
	if k := r.keys("mod"); len(k) != 2*n {
		t.Fatalf("%d reports, want %d", len(k), 2*n)
	}
	if _, ok := r.Mod("w1-99"); !ok {
		t.Error("the last report is not readable")
	}
}

// TestRule05CacheMadeByManyAtOnce: processes that make the cache at the same moment all store
// in it; none goes on without a cache (05 §5.7 "Storage").
func TestRule05CacheMadeByManyAtOnce(t *testing.T) {
	for i := range 100 {
		p := filepath.Join(t.TempDir(), "reports.db")
		var wg sync.WaitGroup
		start := make(chan struct{})
		var cs []*cacheDB
		for w := range 4 {
			c := &cacheDB{path: p, write: true, touch: time.Hour}
			cs = append(cs, c)
			wg.Go(func() {
				<-start
				c.put(fmt.Sprint("w", w), []byte("x"))
			})
		}
		close(start)
		wg.Wait()
		n := 0
		cs[0].each("w", func(string, bool) { n++ })
		for _, c := range cs {
			c.close()
		}
		if n != len(cs) {
			t.Fatalf("round %d: %d values, want %d", i, n, len(cs))
		}
	}
}

// TestRule05OldReportFiles: reports an earlier version kept as files are still read; a scan
// moves them into the database; one dropped for a rescan does not come back from its file;
// and the files go a few at a time, not all at once (05 §5.7 "Storage").
func TestRule05OldReportFiles(t *testing.T) {
	a := &App{Home: t.TempDir()}
	dir := filepath.Join(a.cacheDir("security"), "mod")
	os.MkdirAll(dir, 0o755)
	total := oldFilesAtOnce + 10
	past := time.Now().Add(-secCacheUnused - time.Hour)
	for i := range total {
		b, _ := json.Marshal(report())
		p := filepath.Join(dir, fmt.Sprintf("k%d-v%d.json", i, modsec.Version))
		os.WriteFile(p, b, 0o644)
		os.Chtimes(p, past, past)
	}
	r := a.securityCache(false)
	if _, ok := r.Mod("k0"); !ok || len(r.keys("mod")) != total {
		t.Fatal("a file of an earlier version was not read")
	}
	r.shut()
	if _, err := os.Stat(r.db.path); err == nil {
		t.Error("a reader made the database")
	}
	os.Chtimes(r.path("mod", "k0"), past, past) // reading it gave it a new time

	c := a.securityCache(true)
	for i := range total {
		c.Mod(fmt.Sprint("k", i))
	}
	c.drop("mod", "k1")
	if _, ok := c.Mod("k1"); ok || c.keys("mod")["k1"] || len(c.keys("mod")) != total-1 {
		t.Error("a dropped report came back from its file")
	}
	c.prune()
	if es, _ := os.ReadDir(dir); len(es) != 10 {
		t.Errorf("%d files left after one scan, want 10", len(es))
	}
	c.prune()
	c.shut()
	if _, err := os.Stat(dir); err == nil {
		t.Error("the empty folder was left")
	}
	r = a.securityCache(false)
	defer r.shut()
	if _, ok := r.Mod("k2"); !ok || len(r.keys("mod")) != total-1 {
		t.Error("a moved report was lost with its file")
	}
}

// Packs of an earlier version's files move into the database; packs nothing used for
// asmCacheUnused go, one in use stays (05 §5.1).
func TestFilePacks(t *testing.T) {
	a := &App{Home: t.TempDir()}
	d := a.filePacks()
	os.MkdirAll(d.c.dir, 0o755)
	os.WriteFile(filepath.Join(d.c.dir, packName("file")), []byte("file"), 0o644)
	for _, k := range []string{"used", "unused"} {
		d.SavePack(k, []byte(k))
	}
	d.db.db.Exec("UPDATE entry SET used = ?", time.Now().Add(-asmCacheUnused-time.Hour).Unix())
	for _, k := range []string{"used", "file"} {
		if b := d.LoadPack(k); string(b) != k {
			t.Fatalf("LoadPack(%s) = %q", k, b)
		}
	}
	d.save()
	os.Remove(filepath.Join(d.c.dir, packName("file")))
	d = a.filePacks()
	defer d.close()
	for k, want := range map[string]string{"used": "used", "file": "file", "unused": ""} {
		if b := d.LoadPack(k); string(b) != want {
			t.Errorf("LoadPack(%s) = %q, want %q", k, b, want)
		}
	}
	var none *filePackDir
	none.save()
	none.close()
}

// A damaged cache file is replaced: at the next opening, or after the one that met it.
func TestCacheDBDamaged(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.db")
	open := func() *cacheDB { return &cacheDB{path: p, write: true, touch: time.Hour} }
	os.WriteFile(p, []byte("this is not a database, and longer than its header of a hundred bytes, which SQLite reads before all else"), 0o644)
	c := open()
	c.put("k", []byte("v"))
	if v, _ := c.get("k"); string(v) != "v" {
		t.Fatalf("after a damaged file: %q", v)
	}
	for i := range 200 {
		c.put(fmt.Sprint("k", i), make([]byte, 2000))
	}
	c.close()
	b, _ := os.ReadFile(p)
	for i := 4096; i < len(b); i++ {
		b[i] = 0xff
	}
	os.WriteFile(p, b, 0o644)
	for range 2 {
		c = open()
		c.put("k", []byte("w"))
		c.get("k")
		c.close()
	}
	c = open()
	defer c.close()
	if v, _ := c.get("k"); string(v) != "w" {
		t.Errorf("the damaged file was kept: %q", v)
	}
}
