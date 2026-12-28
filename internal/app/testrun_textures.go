package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/textures"
)

// A 1.7 test run has a data folder of its own, so its first run on a large list encoded every
// texture again: minutes, and as much disk as this copy takes. It now starts with copies of
// what the player's game has encoded (20 §2). The player's cache is only read: the test game
// writes its zips in place, so nothing of it may be linked.

// TestRunTextures is what a test run copied from the player's texture cache.
type TestRunTextures struct {
	Copied  int     `json:"copied"` // zips: one per Mod, Core's and the DLCs', the atlas pages
	Bytes   int64   `json:"bytes"`
	Skipped int     `json:"skipped,omitempty"` // could not be read or changed meanwhile
	Seconds float64 `json:"seconds"`
	Note    string  `json:"note,omitempty"` // why nothing was copied
}

// testTexturesSpare is the free space a copy leaves on the drive.
const testTexturesSpare = 5 << 30

// copyTestTextures copies into data, an offline run's data folder, the cache zips it lacks of
// the Mods linked in mods and of the game's own content. Whatever goes wrong with a zip, the
// game encodes that Mod itself; only a cancelled ctx is an error. nil: nothing to copy.
func (a *App) copyTestTextures(ctx context.Context, e *env.Environment, data, mods string, links []LinkChange, progress func(string)) (*TestRunTextures, error) {
	from := e.UserDataRoot
	if from == "" {
		from = a.DefaultUserData(e.GameRoot)
	}
	if from == "" {
		return nil, nil
	}
	dir, dst := newestCacheSettings(from), ""
	if dir == "" {
		return nil, nil
	}
	if rel, err := filepath.Rel(from, dir); err == nil {
		dst = filepath.Join(data, rel)
	}
	// data was checked before (testRunPath); the folders in it may be links too
	if dst == "" || testRunPath(a.Home, dst, []string{e.GameRoot, from, e.UserDataRoot, a.DefaultUserData(e.GameRoot)}) != nil {
		return nil, nil
	}
	if old, _ := filepath.Glob(filepath.Join(dst, "*"+textures.GameZipTemp)); len(old) > 0 { // a killed copy's
		for _, p := range old {
			os.Remove(p)
		}
	}
	jobs, need, skipped := testTextureJobs(e.GameRoot, dir, dst, mods, links)
	if len(jobs) == 0 {
		return nil, nil
	}
	r := &TestRunTextures{Skipped: skipped}
	if g, err := a.RunningGame(); g != nil || err != nil {
		r.Note = "a game is running and may be writing its texture cache"
		return r, nil
	}
	free := a.FreeSpace
	if free == nil {
		free = DiskFree
	}
	if n := free(data); n < need+testTexturesSpare { // unknown (-1) too
		r.Note = fmt.Sprintf("not enough free space for a copy of %d MB", need>>20)
		return r, nil
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		r.Note = err.Error()
		return r, nil
	}
	if progress != nil {
		progress(fmt.Sprintf("copying the textures the game has already encoded: %d MB", need>>20))
	}
	start := time.Now()
	for _, j := range jobs {
		n, err := textures.CopyGameZip(ctx, j.src, j.dst, j.path)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			r.Skipped++
			continue
		}
		r.Copied++
		r.Bytes += n
	}
	r.Seconds = time.Since(start).Seconds()
	return r, nil
}

// newestCacheSettings is the folder of data's texture cache the game wrote last, among the
// encoder settings of the newest cache version a game install names; "" for none.
func newestCacheSettings(data string) string {
	c, err := textures.ReadGameCache(data)
	if err != nil || c == nil {
		return ""
	}
	for _, v := range c.Versions { // newest first
		if v.Old {
			continue
		}
		var dir string
		var newest time.Time
		zips, _ := filepath.Glob(filepath.Join(v.Path, "*", "*.zip"))
		for _, p := range zips {
			if fi, err := os.Stat(p); err == nil && fi.ModTime().After(newest) {
				dir, newest = filepath.Dir(p), fi.ModTime()
			}
		}
		return dir
	}
	return ""
}

// textureJob copies one zip as the zip of the content folder path.
type textureJob struct {
	src, dst, path string
	size           int64
	mtime          time.Time
}

// testTextureJobs are the zips of dir to copy to dst: those of a folder a link leads to, under
// the link's path in mods, and the game's own, whose path is the same in a test run. One the
// run already has stays; of two for one folder the later one counts.
func testTextureJobs(gameRoot, dir, dst, mods string, links []LinkChange) (jobs []textureJob, need int64, skipped int) {
	byTarget := map[string]string{} // the real folder → its path in the run
	for _, l := range links {
		byTarget[env.PathKey(realOrAbs(l.Target))] = filepath.Join(mods, l.Name)
	}
	at := map[string]int{}
	ents, _ := os.ReadDir(dir)
	for _, de := range ents {
		fi, err := de.Info()
		if err != nil || !fi.Mode().IsRegular() || !strings.EqualFold(filepath.Ext(de.Name()), ".zip") || fi.Size() == 0 {
			continue
		}
		src := filepath.Join(dir, de.Name())
		path, err := textures.GameZipPath(src)
		if err != nil {
			skipped++
			continue
		}
		name := de.Name()
		if p, ok := byTarget[env.PathKey(realOrAbs(path))]; ok {
			path, name = p, textures.GameZipName(p)
		} else if !source.Within(path, filepath.Join(gameRoot, "Data")) && !source.Within(path, filepath.Join(gameRoot, "RimWorld_Data")) {
			continue // a Mod this run does not load
		}
		j := textureJob{src, filepath.Join(dst, name), path, fi.Size(), fi.ModTime()}
		if _, err := os.Lstat(j.dst); err == nil {
			continue
		}
		if i, ok := at[name]; ok {
			if j.mtime.After(jobs[i].mtime) {
				need += j.size - jobs[i].size
				jobs[i] = j
			}
			continue
		}
		at[name] = len(jobs)
		jobs = append(jobs, j)
		need += j.size
	}
	return jobs, need, skipped
}
