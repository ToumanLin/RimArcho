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
// (the Game Configs', each pack's and the test runs'), and deletes only three kinds: the cache
// of a data folder whose pack or Game Config no longer exists, the cache versions the game left
// behind after an update, and, when asked for it, the test runs' caches. It never deletes
// anything else in a data folder.

// Kinds of data folder.
const (
	CacheGame = "game" // a Game Config's data folder
	CachePack = "pack" // a pack's userdata
	CacheTest = "test" // a Game Config's test runs' data folder (20 §2)
	CacheGone = "gone" // the pack or Game Config that used it no longer exists
)

// TextureCacheFolder is one data folder and its cache.
type TextureCacheFolder struct {
	Kind string `json:"kind"`
	Name string `json:"name"` // the Game Config or pack ("" unknown)
	Data string `json:"data"` // the data folder
	// Err distinguishes an unreadable cache from a missing one.
	Err error `json:"-"`
	// Cache: nil when absent or unreadable.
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
	Bytes   int64                 `json:"bytes"`           // all caches
	Clean   int64                 `json:"cleanable"`       // what cleaning removes
	Tests   int64                 `json:"tests,omitempty"` // the test runs' caches: what cleaning those removes
	DryRun  bool                  `json:"dryRun,omitempty"`
	Removed int64                 `json:"removed,omitempty"` // what a clean removed
}

// cacheDataFolder is one data folder that may hold a texture cache.
type cacheDataFolder struct {
	kind, name, data string
	game17           bool
}

// textureDataFolders are the data folders of the Game Configs and packs, then the folders of
// gone ones that launch records or RimArcho's own saves folder still name, each once.
func (a *App) textureDataFolders() ([]cacheDataFolder, error) {
	var out []cacheDataFolder
	at := map[string]int{}
	add := func(kind, name, data string, game17 bool) {
		if data == "" {
			return
		}
		k := store.PathKey(data)
		if i, ok := at[k]; ok {
			out[i].game17 = out[i].game17 || game17
			return
		}
		at[k] = len(out)
		out = append(out, cacheDataFolder{kind: kind, name: name, data: data, game17: game17})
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
	names := map[string]string{}
	for _, e := range es {
		names[e.ID] = e.Name
	}
	for _, t := range a.testDataFolders() {
		if name, ok := names[t.env]; ok {
			add(CacheTest, name, t.data, false)
		} else {
			add(CacheGone, "", t.data, false)
		}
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
	return out, nil
}

// testDataFolder is one data folder of the test runs of the Game Config env.
type testDataFolder struct{ env, data string }

// testDataFolders are the data folders under <home>/tests: per Game Config the test runs'
// (lag analyses and recordings use it too), the run without Mods' and the resident session's.
// One that is reached through a link is left out: it may be the player's own (20 §2).
func (a *App) testDataFolders() []testDataFolder {
	root := filepath.Join(a.Home, "tests")
	real := filepath.Join(realOrAbs(a.Home), "tests")
	var out []testDataFolder
	ents, _ := os.ReadDir(root)
	for _, d := range ents {
		for _, sub := range []string{"userdata", testBaselineData, filepath.Join(residentDir, "userdata")} {
			data := filepath.Join(root, d.Name(), sub)
			p, err := source.RealPath(data)
			if err != nil || !dirExists(data) || env.PathKey(p) != env.PathKey(filepath.Join(real, d.Name(), sub)) {
				continue
			}
			out = append(out, testDataFolder{env: d.Name(), data: data})
		}
	}
	return out
}

// TextureCaches lists the data folders of the Game Configs, packs and test runs, and the folders of gone
// ones that launch records or RimArcho's own saves folder still name, with their caches.
func (a *App) TextureCaches() (*TextureCacheReport, error) {
	folders, err := a.textureDataFolders()
	if err != nil {
		return nil, err
	}
	r := &TextureCacheReport{}
	for _, d := range folders {
		f := &TextureCacheFolder{Kind: d.kind, Name: d.name, Data: d.data, Game17: d.game17}
		f.Cache, f.Err = textures.ReadGameCache(d.data)
		if (d.kind == CacheGone || !d.game17) && f.Cache == nil && f.Err == nil {
			continue // nothing to show or clean; an older game never makes one
		}
		if f.Err == nil && d.kind == CachePack && d.game17 && (f.Cache == nil || f.Cache.Files == 0) {
			f.Bakes = true
		}
		r.Folders = append(r.Folders, f)
	}
	order := map[string]int{CacheGame: 0, CachePack: 1, CacheTest: 2, CacheGone: 3}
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
		if f.Kind == CacheTest {
			r.Tests += f.Bytes()
		}
	}
	return r, nil
}

// CleanTextureCaches moves the caches of gone data folders and the old cache versions of the
// others (TextureCaches says which) to the recycle bin (02 §3), each a row in the operation
// log. The game is never running while it does: it may be writing.
func (a *App) CleanTextureCaches(dryRun bool) (*TextureCacheReport, error) {
	return a.cleanTextureCaches(dryRun, func(f *TextureCacheFolder) (all, old bool) { return f.Kind == CacheGone, f.Kind != CacheGone })
}

// CleanTestTextureCaches moves the whole caches of the test runs to the recycle bin the same
// way; the next test run fills them again.
func (a *App) CleanTestTextureCaches(dryRun bool) (*TextureCacheReport, error) {
	if !dryRun {
		unlock, err := a.lockLaunch() // no test run starts meanwhile
		if err != nil {
			return nil, err
		}
		defer unlock()
	}
	return a.cleanTextureCaches(dryRun, func(f *TextureCacheFolder) (all, old bool) { return f.Kind == CacheTest, false })
}

// cleanTextureCaches moves what to the recycle bin: of each folder the whole cache or its old
// versions.
func (a *App) cleanTextureCaches(dryRun bool, what func(*TextureCacheFolder) (all, old bool)) (*TextureCacheReport, error) {
	if !dryRun {
		if g, err := a.RunningGame(); err != nil {
			return nil, err
		} else if g != nil {
			return nil, fmt.Errorf("%w: %s; close it first (it may be writing its texture cache)", ErrGameRuns, g.Describe(nil))
		}
	}
	r, err := a.TextureCaches()
	if err != nil {
		return nil, err
	}
	r.DryRun = dryRun
	var errs []error
	for _, f := range r.Folders {
		all, old := what(f)
		if f.Err != nil && (all || old) {
			errs = append(errs, f.Err)
		}
		if dryRun || f.Cache == nil {
			continue
		}
		if all {
			if err := a.trashCacheDir(f.Cache.Dir, f.Data, textures.GameCacheDir); err != nil {
				errs = append(errs, err)
				continue
			}
			r.Removed += f.Cache.Bytes
			continue
		}
		for _, v := range f.Cache.Versions {
			if !old || !v.Old {
				continue
			}
			if err := a.trashCacheDir(v.Path, f.Cache.Dir, v.Name); err != nil {
				errs = append(errs, err)
				continue
			}
			r.Removed += v.Bytes
		}
	}
	return r, errors.Join(errs...)
}

// trashCacheDir moves dir, which must be parent/name, to the recycle bin; a folder already
// gone is no error.
func (a *App) trashCacheDir(dir, parent, name string) error {
	if !strings.EqualFold(filepath.Clean(dir), filepath.Join(filepath.Clean(parent), name)) {
		return fmt.Errorf("not a texture cache folder: %s", dir)
	}
	if _, err := os.Lstat(dir); os.IsNotExist(err) {
		return nil
	}
	return a.ToTrash(dir)
}

// textureCacheTrashable: p is a real folder TextureCache, or a version v<N> directly in one,
// directly in a data folder TextureCaches knows (02 §3).
func (a *App) textureCacheTrashable(p string) bool {
	data := filepath.Dir(p)
	if _, ok := textures.CacheVersionNumber(filepath.Base(p)); ok && strings.EqualFold(filepath.Base(data), textures.GameCacheDir) {
		data = filepath.Dir(data)
	} else if !strings.EqualFold(filepath.Base(p), textures.GameCacheDir) {
		return false
	}
	if fi, err := os.Lstat(p); err != nil || !fi.IsDir() || source.IsLink(p) {
		return false
	}
	folders, err := a.textureDataFolders()
	if err != nil {
		return false
	}
	for _, f := range folders {
		if samePath(data, f.data) {
			return true
		}
	}
	return false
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
