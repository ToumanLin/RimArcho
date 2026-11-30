package modsec

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/dotnet"
)

// memCache is a Cache in memory (tests and the false-positive pass).
type memCache struct {
	mu   sync.Mutex
	dlls map[string]*DLL
	mods map[string]*Report
	// parts are kept as JSON, as on disk: a Part's report goes on changing
	parts map[string][]byte
}

func newMemCache() *memCache {
	return &memCache{dlls: map[string]*DLL{}, mods: map[string]*Report{}, parts: map[string][]byte{}}
}

func (c *memCache) DLL(sha string) (*DLL, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	d, ok := c.dlls[sha]
	return d, ok
}
func (c *memCache) PutDLL(d *DLL) { c.mu.Lock(); c.dlls[d.SHA256] = d; c.mu.Unlock() }
func (c *memCache) Mod(key string) (*Report, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	r, ok := c.mods[key]
	return r, ok
}
func (c *memCache) PutMod(key string, r *Report) { c.mu.Lock(); c.mods[key] = r; c.mu.Unlock() }
func (c *memCache) Part(key string) (*Part, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var p Part
	b, ok := c.parts[key]
	return &p, ok && json.Unmarshal(b, &p) == nil
}
func (c *memCache) PutPart(key string, p *Part) {
	b, _ := json.Marshal(p)
	c.mu.Lock()
	c.parts[key] = b
	c.mu.Unlock()
}
func (c *memCache) DropPart(key string) { c.mu.Lock(); delete(c.parts, key); c.mu.Unlock() }

// TestRealWorkshop is the false-positive pass over real Mods (05 §5.7, 18 §2): it reads every
// subfolder of RIMARCHO_MODSEC_REAL in place, read-only, and writes one JSON line per Mod to
// RIMARCHO_MODSEC_OUT (a file outside the repository: real Mod names stay out of commits).
// Opt-in; nothing is written into the Mod folders.
func TestRealWorkshop(t *testing.T) {
	root, out := os.Getenv("RIMARCHO_MODSEC_REAL"), os.Getenv("RIMARCHO_MODSEC_OUT")
	if root == "" || out == "" {
		t.Skip("set RIMARCHO_MODSEC_REAL and RIMARCHO_MODSEC_OUT")
	}
	ents, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	var dirs []string
	for _, e := range ents {
		if e.IsDir() {
			dirs = append(dirs, filepath.Join(root, e.Name()))
		}
	}
	type line struct {
		Dir    string        `json:"dir"`
		Name   string        `json:"name"`
		Level  Level         `json:"level"`
		Hits   []Hit         `json:"hits,omitempty"`
		Bits   [][]string    `json:"hitbits,omitempty"`
		Caps   []string      `json:"caps,omitempty"`
		Inc    []string      `json:"incomplete,omitempty"`
		Ms     int64         `json:"ms"`
		DLLs   int           `json:"dlls"`
		MB     float64       `json:"mb"`
		Err    string        `json:"err,omitempty"`
		Signs  []string      `json:"signs,omitempty"`
		Libs   []string      `json:"libs,omitempty"`
		Shas   []string      `json:"shas,omitempty"`
		Dur    time.Duration `json:"-"`
		Report *Report       `json:"-"`
	}
	c := newMemCache()
	lines := make([]line, len(dirs))
	t0 := time.Now()
	var wg sync.WaitGroup
	next := make(chan int)
	workers := 2
	if w := os.Getenv("RIMARCHO_MODSEC_WORKERS"); w != "" {
		fmt.Sscan(w, &workers)
	}
	var m0, m1 runtime.MemStats
	runtime.ReadMemStats(&m0)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				d := dirs[i]
				s := time.Now()
				r, err := ScanMod(context.Background(), d, "", c)
				l := line{Dir: filepath.Base(d), Name: aboutName(d), Ms: time.Since(s).Milliseconds()}
				if err != nil {
					l.Err = err.Error()
				} else {
					l.Level, l.Hits, l.Caps, l.Inc, l.DLLs, l.MB = r.Level, r.Hits, r.Caps.Names(), r.Incomplete, len(r.DLLs), float64(r.Bytes)/1e6
					for _, h := range r.Hits {
						l.Bits = append(l.Bits, h.Bits.Names())
					}
					for j := range r.DLLs {
						if x := r.DLLOf(j); x != nil {
							l.Signs = append(l.Signs, x.Signs...)
							if x.Library != "" {
								l.Libs = append(l.Libs, x.Library)
							}
							if strings.EqualFold(filepath.Base(r.DLLs[j].Rel), "0Harmony.dll") {
								l.Shas = append(l.Shas, r.DLLs[j].Rel+"="+x.SHA256)
							}
						}
					}
				}
				lines[i] = l
			}
		}()
	}
	for i := range dirs {
		next <- i
	}
	close(next)
	wg.Wait()
	runtime.ReadMemStats(&m1)
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	count := map[string]int{}
	levels := map[Level]int{}
	var total int64
	for _, l := range lines {
		enc.Encode(l)
		levels[l.Level]++
		total += l.Ms
		for _, h := range l.Hits {
			count[h.Rule+" "+string(h.Level)]++
		}
	}
	var keys []string
	for k := range count {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		t.Logf("%-28s %d", k, count[k])
	}
	t.Logf("levels %v; %d mods, %d DLLs scanned, wall %v, sum %d ms, alloc %d MB", levels, len(dirs), len(c.dlls), time.Since(t0).Round(time.Millisecond), total, (m1.TotalAlloc-m0.TotalAlloc)>>20)
	// A second pass: everything from the cache except the folder walk.
	t1 := time.Now()
	for _, d := range dirs {
		ScanMod(context.Background(), d, "", c)
	}
	t.Logf("second pass (DLLs cached, folders walked): %v", time.Since(t1).Round(time.Millisecond))
}

func aboutName(dir string) string {
	b, err := os.ReadFile(filepath.Join(dir, "About", "About.xml"))
	if err != nil {
		return ""
	}
	s := string(b)
	i := strings.Index(s, "<name>")
	j := strings.Index(s, "</name>")
	if i < 0 || j < i {
		return ""
	}
	return s[i+6 : j]
}

// TestRealNames prints the names of one DLL the scan finds unreadable (RIMARCHO_MODSEC_DLL).
func TestRealNames(t *testing.T) {
	p := os.Getenv("RIMARCHO_MODSEC_DLL")
	if p == "" {
		t.Skip("set RIMARCHO_MODSEC_DLL")
	}
	b, _ := os.ReadFile(p)
	a, err := dotnet.OpenBytes(b)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for row := uint32(1); row <= uint32(a.MethodCount()) && n < 30; row++ {
		if name := a.MethodName(row); unreadable(name) {
			t.Logf("%q %U", name, []rune(name))
			n++
		}
	}
}
