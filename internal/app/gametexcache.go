package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/textures"
)

// RimWorld 1.7's texture cache (10 §2; textures.GameCache): the game encodes PNG textures
// itself and keeps them per data folder. RimArcho shows how big each data folder's cache is
// (the Game Configs' and each pack's), and deletes only two kinds: the cache of a data folder
// whose pack or Game Config no longer exists, and the cache versions the game left behind
// after an update. It never deletes anything else in a data folder.

// Kinds of data folder.
const (
	CacheGame = "game" // a Game Config's data folder
	CachePack = "pack" // a pack's userdata
	CacheGone = "gone" // the pack or Game Config that used it no longer exists
)

// TextureCacheFolder is one data folder and its cache.
type TextureCacheFolder struct {
	Kind string `json:"kind"`
	Name string `json:"name"` // the Game Config or pack ("" unknown)
	Data string `json:"data"` // the data folder
	// Cache: nil when the folder has none.
	Cache *textures.GameCache `json:"cache,omitempty"`
	// Game17: the folder belongs to a 1.7 game (a Game Config or a pack built for 1.7).
	Game17 bool `json:"game17,omitempty"`
	// Bakes: a 1.7 pack without a cache: its next launch encodes every texture first.
	Bakes bool `json:"bakes,omitempty"`
}

// Bytes is the cache's size.
func (f *TextureCacheFolder) Bytes() int64 {
	if f.Cache == nil {
		return 0
	}
	return f.Cache.Bytes
}

// Cleanable is what cleaning removes here: everything for a gone owner, else the old versions.
func (f *TextureCacheFolder) Cleanable() int64 {
	switch {
	case f.Cache == nil:
		return 0
	case f.Kind == CacheGone:
		return f.Cache.Bytes
	}
	return f.Cache.OldBytes()
}

// TextureCacheReport is every data folder RimArcho knows, biggest cache first.
type TextureCacheReport struct {
	Folders []*TextureCacheFolder `json:"folders"`
	Bytes   int64                 `json:"bytes"`     // all caches
	Clean   int64                 `json:"cleanable"` // what cleaning removes
	DryRun  bool                  `json:"dryRun,omitempty"`
	Removed int64                 `json:"removed,omitempty"` // what a clean removed
}

// TextureCaches lists the data folders of the Game Configs and packs, and the folders of gone
// ones that launch records or RimArcho's own saves folder still name, with their caches.
func (a *App) TextureCaches() (*TextureCacheReport, error) {
	r := &TextureCacheReport{}
	seen := map[string]bool{}
	add := func(kind, name, data string, game17 bool) {
		if data == "" {
			return
		}
		k := store.PathKey(data)
		if seen[k] {
			if game17 {
				for _, f := range r.Folders {
					if store.PathKey(f.Data) == k {
						f.Game17 = true
					}
				}
			}
			return
		}
		seen[k] = true
		f := &TextureCacheFolder{Kind: kind, Name: name, Data: data, Game17: game17}
		if c, err := textures.ReadGameCache(data); err == nil {
			f.Cache = c
		}
		if kind == CacheGone && f.Cache == nil {
			return // nothing to show or clean
		}
		if kind != CacheGame && kind != CachePack && kind != CacheGone {
			return
		}
		if kind == CachePack && game17 && (f.Cache == nil || f.Cache.Files == 0) {
			f.Bakes = true
		}
		r.Folders = append(r.Folders, f)
	}
	es, err := a.Store.Envs()
	if err != nil {
		return nil, err
	}
	for _, e := range es {
		data := e.UserDataRoot
		if data == "" {
			data = a.DefaultUserData(e.GameRoot)
		}
		add(CacheGame, e.Name, data, isWaylith(e))
	}
	packs, err := a.Packs()
	if err != nil {
		return nil, err
	}
	for _, p := range packs {
		add(CachePack, p.Name, filepath.Join(p.Dir, "userdata"), env.WaylithVersion(p.Game))
	}
	// Only now: the folders above are never gone, whatever an old launch record says.
	defaults := map[string]bool{store.PathKey(a.DefaultUserData()): true}
	for _, e := range es {
		defaults[store.PathKey(a.DefaultUserData(e.GameRoot))] = true
	}
	gone := func(name, data string) {
		if data == "" || defaults[store.PathKey(data)] || !dirExists(data) {
			return
		}
		add(CacheGone, name, data, false)
	}
	if roots, err := a.Store.LaunchedDataRoots(); err == nil {
		for _, l := range roots {
			name := l.EnvName
			if p, ok := strings.CutPrefix(l.Method, "pack:"); ok {
				name = p
			}
			gone(name, l.Root)
		}
	}
	if ents, err := os.ReadDir(a.OwnSavesRoot()); err == nil {
		for _, d := range ents {
			if d.IsDir() {
				gone(d.Name(), filepath.Join(a.OwnSavesRoot(), d.Name()))
			}
		}
	}
	order := map[string]int{CacheGame: 0, CachePack: 1, CacheGone: 2}
	sort.SliceStable(r.Folders, func(i, j int) bool {
		x, y := r.Folders[i], r.Folders[j]
		if order[x.Kind] != order[y.Kind] {
			return order[x.Kind] < order[y.Kind]
		}
		return x.Bytes() > y.Bytes()
	})
	for _, f := range r.Folders {
		r.Bytes += f.Bytes()
		r.Clean += f.Cleanable()
	}
	return r, nil
}

// CleanTextureCaches deletes the caches of gone data folders and the old cache versions of the
// others (TextureCaches says which). The game is never running while it does: it may be writing.
func (a *App) CleanTextureCaches(dryRun bool) (*TextureCacheReport, error) {
	if g, _ := a.RunningGame(); g != nil && !dryRun {
		return nil, fmt.Errorf("%w: %s; close it first (it may be writing its texture cache)", ErrGameRuns, g.Describe(nil))
	}
	r, err := a.TextureCaches()
	if err != nil {
		return nil, err
	}
	r.DryRun = dryRun
	if dryRun {
		return r, nil
	}
	var errs []error
	for _, f := range r.Folders {
		if f.Cache == nil {
			continue
		}
		if f.Kind == CacheGone {
			if err := removeCacheDir(f.Cache.Dir, f.Data, textures.GameCacheDir); err != nil {
				errs = append(errs, err)
				continue
			}
			r.Removed += f.Cache.Bytes
			continue
		}
		for _, v := range f.Cache.Versions {
			if !v.Old {
				continue
			}
			if err := removeCacheDir(v.Path, f.Cache.Dir, v.Name); err != nil {
				errs = append(errs, err)
				continue
			}
			r.Removed += v.Bytes
		}
	}
	return r, errors.Join(errs...)
}

// removeCacheDir deletes dir, which must be parent/name and a real folder (not a link).
func removeCacheDir(dir, parent, name string) error {
	if !strings.EqualFold(filepath.Clean(dir), filepath.Join(filepath.Clean(parent), name)) {
		return fmt.Errorf("not a texture cache folder: %s", dir)
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 || source.IsLink(dir) {
		return fmt.Errorf("not a texture cache folder (a link): %s", dir)
	}
	return os.RemoveAll(dir)
}

// ErrGame17Textures: RimWorld 1.7 encodes PNG textures itself, so RimArcho converts nothing
// for it. Measured on 1.7.5028 (2026-12-09, 955 Mods, 0.7 GB of PNG converted): the game
// decodes a DDS and encodes it again, and first launches took a median 248 s to load instead of 217 s.
var ErrGame17Textures = errors.New("RimWorld 1.7 encodes PNG textures itself and caches them; it decodes a DDS and encodes it again, which made the first launch slower, so RimArcho converts no textures for 1.7 (archo textures clean --all takes back the DDS it made earlier)")

// GameEncodesTextures reports whether the current Game Config's game encodes PNG textures
// itself (1.7, Waylith): there a DDS made by RimArcho keeps the game from choosing the format.
func (a *App) GameEncodesTextures() bool {
	e, err := a.Env()
	return err == nil && e != nil && isWaylith(e)
}
