package app

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/harmony"
)

// The Harmony fact cache of checks (analyze.AssemblyCache, 05 §5.3): one JSON file per DLL
// content and skip flag in <data>/cache/harmony/. A file in use gets a new time at most once
// per asmCacheTouch; after each check, files that nothing used for asmCacheUnused go.
const (
	asmCacheUnused = 30 * 24 * time.Hour
	asmCacheTouch  = 7 * 24 * time.Hour
)

type asmCache struct {
	dir  string
	mu   sync.Mutex
	used map[string]bool
}

func (a *App) assemblyCache() *asmCache {
	if a.Home == "" {
		return nil
	}
	return &asmCache{dir: a.cacheDir("harmony"), used: map[string]bool{}}
}

func (c *asmCache) file(key string) string { return filepath.Join(c.dir, key+".json") }

func (c *asmCache) note(key string) {
	c.mu.Lock()
	c.used[key+".json"] = true
	c.mu.Unlock()
}

// apiCache keeps the missing game API check's result of each DLL and each DLL's assembly
// name (analyze.APICache, 05 §5.3) in one file, <data>/cache/apicheck/pack.txt: a line per
// key, "key<TAB>last used (Unix seconds)<TAB>value". A check reads it once and writes it
// once at its end (save), when it added or refreshed an entry. One file per key, as the
// Harmony facts are kept, cost a large list two file opens per DLL on every check, each
// one scanned by the antivirus: 1–2 s of 1,500 DLLs (#34). Those files, from earlier
// versions, are still read when the pack has no such key, and age out by the Harmony
// cache's rules.
type apiCache struct {
	c    *asmCache
	once sync.Once
	mu   sync.Mutex
	pack map[string]apiEntry
	// dirty: an entry was added or its time refreshed since the pack was read
	dirty bool
	now   time.Time
}

type apiEntry struct {
	used  int64 // Unix seconds
	value []byte
}

const apiPackFile = "pack.txt"

func (a *App) apiCheckCache() *apiCache {
	if a.Home == "" {
		return nil
	}
	return &apiCache{c: &asmCache{dir: a.cacheDir("apicheck"), used: map[string]bool{apiPackFile: true}}, now: time.Now()}
}

func (c *apiCache) load() {
	c.pack = map[string]apiEntry{}
	b, err := os.ReadFile(filepath.Join(c.c.dir, apiPackFile))
	if err != nil {
		return
	}
	for len(b) > 0 {
		line := b
		if i := bytes.IndexByte(b, '\n'); i >= 0 {
			line, b = b[:i], b[i+1:]
		} else {
			b = nil
		}
		k, rest, ok := bytes.Cut(line, []byte{'\t'})
		if !ok {
			continue
		}
		ts, v, ok := bytes.Cut(rest, []byte{'\t'})
		used, err := strconv.ParseInt(string(ts), 10, 64)
		if !ok || err != nil {
			continue
		}
		c.pack[string(k)] = apiEntry{used: used, value: v}
	}
}

// Get returns the value stored under key.
func (c *apiCache) Get(key string) ([]byte, bool) {
	c.once.Do(c.load)
	c.mu.Lock()
	e, ok := c.pack[key]
	if ok {
		if c.now.Sub(time.Unix(e.used, 0)) > asmCacheTouch {
			e.used = c.now.Unix()
			c.pack[key] = e
			c.dirty = true
		}
		c.mu.Unlock()
		return e.value, true
	}
	c.mu.Unlock()
	// a file from an earlier version: into the pack
	c.c.note(key)
	b, err := os.ReadFile(c.c.file(key))
	if err != nil {
		return nil, false
	}
	c.Put(key, b)
	return b, true
}

// Put stores a value; the pack is written when the check ends (save). A key or value with
// a line break or a tab is not stored: no value the check writes has one (JSON, an
// assembly name).
func (c *apiCache) Put(key string, b []byte) {
	if strings.ContainsAny(key, "\t\n") || bytes.ContainsAny(b, "\t\n") {
		return
	}
	c.once.Do(c.load)
	c.mu.Lock()
	c.pack[key] = apiEntry{used: c.now.Unix(), value: append([]byte(nil), b...)}
	c.dirty = true
	c.mu.Unlock()
}

// save writes the pack when the check changed it, without the entries nothing used for
// asmCacheUnused, through a temporary file; then it prunes the files of earlier versions.
// Two checks at once: the last to end writes, and the other's new entries are checked
// again by a later check.
func (c *apiCache) save() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dirty {
		var b bytes.Buffer
		w := bufio.NewWriter(&b)
		for k, e := range c.pack {
			if c.now.Sub(time.Unix(e.used, 0)) > asmCacheUnused {
				continue
			}
			w.WriteString(k)
			w.WriteByte('\t')
			w.WriteString(strconv.FormatInt(e.used, 10))
			w.WriteByte('\t')
			w.Write(e.value)
			w.WriteByte('\n')
		}
		w.Flush()
		c.c.writeFile(apiPackFile, b.Bytes())
		c.dirty = false
	}
	c.c.prune()
}

// Get reads the facts stored under key.
func (c *asmCache) Get(key string) (*harmony.Assembly, bool) {
	c.note(key)
	p := c.file(key)
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, false
	}
	var asm harmony.Assembly
	if json.Unmarshal(b, &asm) != nil {
		return nil, false
	}
	if fi, err := os.Stat(p); err == nil && time.Since(fi.ModTime()) > asmCacheTouch {
		now := time.Now()
		os.Chtimes(p, now, now)
	}
	return &asm, true
}

// Put stores the facts of a DLL; a failed write only costs the next check a read.
func (c *asmCache) Put(key string, asm *harmony.Assembly) {
	b, err := json.Marshal(asm)
	if err != nil {
		return
	}
	c.write(key, b)
}

func (c *asmCache) write(key string, b []byte) {
	c.note(key)
	c.writeFile(key+".json", b)
}

// writeFile writes name in the cache directory through a temporary file.
func (c *asmCache) writeFile(name string, b []byte) {
	if os.MkdirAll(c.dir, 0o755) != nil {
		return
	}
	tmp, err := os.CreateTemp(c.dir, "*.tmp")
	if err != nil {
		return
	}
	_, err = tmp.Write(b)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), filepath.Join(c.dir, name))
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
}

// prune removes the files this check did not use that nothing used for asmCacheUnused, and
// temporary files left by a check that stopped (an hour old).
func (c *asmCache) prune() {
	if c == nil {
		return
	}
	ents, err := os.ReadDir(c.dir)
	if err != nil {
		return
	}
	for _, e := range ents {
		if c.used[e.Name()] {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		age := time.Since(fi.ModTime())
		if age > asmCacheUnused || strings.HasSuffix(e.Name(), ".tmp") && age > time.Hour {
			os.Remove(filepath.Join(c.dir, e.Name()))
		}
	}
}
