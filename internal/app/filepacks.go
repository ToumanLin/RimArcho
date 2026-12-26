package app

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
)

// filePackDir keeps the enabled Mods' Def and patch files for checks (analyze.FileCache),
// one value per Mod in <data>/cache/xml/packs.db (cacheDB). A pack in use gets a new time at
// most once per asmCacheTouch; after each check, packs that nothing used for asmCacheUnused
// go. Earlier versions kept a file per Mod: those move into the database when read and age
// out by asmCache's rules.
type filePackDir struct {
	c  *asmCache // the files of earlier versions
	db *cacheDB
}

const filePackDB = "packs.db"

// filePacks is nil without a data folder.
func (a *App) filePacks() *filePackDir {
	if a.Home == "" {
		return nil
	}
	dir := a.cacheDir("xml")
	return &filePackDir{&asmCache{dir: dir, used: map[string]bool{filePackDB: true, filePackDB + "-wal": true, filePackDB + "-shm": true}},
		&cacheDB{path: filepath.Join(dir, filePackDB), write: true, touch: asmCacheTouch}}
}

func packName(instance string) string {
	h := sha256.Sum256([]byte(instance))
	return fmt.Sprintf("%x.pack", h[:16])
}

// LoadPack implements analyze.FileCache.
func (d *filePackDir) LoadPack(instance string) []byte {
	n := packName(instance)
	if b, ok := d.db.get(n); ok {
		return b
	}
	b, err := os.ReadFile(filepath.Join(d.c.dir, n))
	if err != nil {
		return nil
	}
	d.db.put(n, b)
	return b
}

// SavePack implements analyze.FileCache.
func (d *filePackDir) SavePack(instance string, b []byte) { d.db.put(packName(instance), b) }

// save ends the check's use of the packs: it prunes and closes them.
func (d *filePackDir) save() {
	if d != nil {
		d.db.prune(asmCacheUnused)
		d.db.close()
		d.c.prune()
	}
}

// close ends the use of the packs without pruning (a failed check).
func (d *filePackDir) close() {
	if d != nil {
		d.db.close()
	}
}
