package textures

import (
	"bufio"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// RimWorld 1.7's own texture cache (measured on 1.7.5028, 2026-12-09): the game encodes each
// Mod's PNGs on the GPU and keeps the result per data folder in <data>/TextureCache:
//
//	TextureCache/v<N>/<encoder settings>/<Mod folder name>-<hash>.zip (+ .zip.lock)
//	TextureCache/installs/<hash of the game folder>: "v<N>", then one content folder per line
//
// v<N> is the cache format; a game update that changes it starts a new v<N> folder. The
// installs files name the version each game install uses. A pack started with its own
// -savedatafolder has its own TextureCache, so its first launch encodes every texture again.
// 1.6 has no such cache.

// GameCacheDir is the name of the folder in a data folder.
const GameCacheDir = "TextureCache"

// GameCache is one data folder's TextureCache.
type GameCache struct {
	Dir      string         `json:"dir"` // <data>/TextureCache
	Bytes    int64          `json:"bytes"`
	Files    int            `json:"files"`
	Versions []CacheVersion `json:"versions,omitempty"`
}

// CacheVersion is one v<N> folder.
type CacheVersion struct {
	Name  string `json:"name"` // "v47"
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"`
	Files int    `json:"files"`
	// Old: no game install names it any more (installs/); the game does not read it again.
	Old bool `json:"old,omitempty"`
}

// OldBytes is what the old versions take.
func (c *GameCache) OldBytes() int64 {
	var n int64
	for _, v := range c.Versions {
		if v.Old {
			n += v.Bytes
		}
	}
	return n
}

// ReadGameCache measures data's TextureCache (nil, nil when there is none).
func ReadGameCache(data string) (*GameCache, error) {
	dir := filepath.Join(data, GameCacheDir)
	ents, err := os.ReadDir(dir)
	if err != nil {
		// On Windows ReadDir can report path not found for an existing file.
		if os.IsNotExist(err) {
			if _, statErr := os.Stat(dir); os.IsNotExist(statErr) {
				return nil, nil
			}
		}
		return nil, err
	}
	c := &GameCache{Dir: dir}
	named := installVersions(filepath.Join(dir, "installs"))
	newest := -1
	for _, e := range ents {
		p := filepath.Join(dir, e.Name())
		files, bytes := treeSize(p, e)
		c.Files += files
		c.Bytes += bytes
		n, ok := CacheVersionNumber(e.Name())
		if !ok || !e.IsDir() {
			continue
		}
		newest = max(newest, n)
		c.Versions = append(c.Versions, CacheVersion{Name: e.Name(), Path: p, Bytes: bytes, Files: files})
	}
	sort.Slice(c.Versions, func(i, j int) bool {
		a, _ := CacheVersionNumber(c.Versions[i].Name)
		b, _ := CacheVersionNumber(c.Versions[j].Name)
		return a > b
	})
	for i := range c.Versions {
		v := &c.Versions[i]
		if len(named) > 0 {
			v.Old = !named[strings.ToLower(v.Name)]
		} else {
			// no installs file: only the newest is the game's
			n, _ := CacheVersionNumber(v.Name)
			v.Old = n != newest
		}
	}
	return c, nil
}

// CacheVersionNumber reads "v47" (false: not a version folder).
func CacheVersionNumber(name string) (int, bool) {
	if len(name) < 2 || (name[0] != 'v' && name[0] != 'V') {
		return 0, false
	}
	n, err := strconv.Atoi(name[1:])
	return n, err == nil && n >= 0
}

// installVersions are the versions the installs files name on their first line.
func installVersions(dir string) map[string]bool {
	out := map[string]bool{}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		f, err := os.Open(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		if sc.Scan() {
			if v := strings.TrimSpace(sc.Text()); func() bool { _, ok := CacheVersionNumber(v); return ok }() {
				out[strings.ToLower(v)] = true
			}
		}
		f.Close()
	}
	return out
}

func treeSize(p string, e fs.DirEntry) (files int, bytes int64) {
	if !e.IsDir() {
		if fi, err := e.Info(); err == nil {
			return 1, fi.Size()
		}
		return 0, 0
	}
	filepath.WalkDir(p, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if fi, err := d.Info(); err == nil {
			files++
			bytes += fi.Size()
		}
		return nil
	})
	return
}
