package app

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// filePackDir keeps the enabled Mods' Def and patch files for checks (analyze.FileCache),
// one file per Mod in <data>/cache/xml/. It goes by the Harmony cache's rules: a pack in use
// gets a new time at most once per asmCacheTouch; after each check, packs that nothing used
// for asmCacheUnused go.
type filePackDir struct{ c *asmCache }

// filePacks is nil without a data folder.
func (a *App) filePacks() *filePackDir {
	if a.Home == "" {
		return nil
	}
	return &filePackDir{&asmCache{dir: a.cacheDir("xml"), used: map[string]bool{}}}
}

func packName(instance string) string {
	h := sha256.Sum256([]byte(instance))
	return fmt.Sprintf("%x.pack", h[:16])
}

// LoadPack implements analyze.FileCache.
func (d *filePackDir) LoadPack(instance string) []byte {
	n := packName(instance)
	d.c.noteFile(n)
	p := filepath.Join(d.c.dir, n)
	b, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	if fi, err := os.Stat(p); err == nil && time.Since(fi.ModTime()) > asmCacheTouch {
		now := time.Now()
		os.Chtimes(p, now, now)
	}
	return b
}

// SavePack implements analyze.FileCache.
func (d *filePackDir) SavePack(instance string, b []byte) {
	n := packName(instance)
	d.c.noteFile(n)
	d.c.writeFile(n, b)
}

func (d *filePackDir) prune() {
	if d != nil {
		d.c.prune()
	}
}
