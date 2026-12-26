package app

import (
	"path/filepath"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// folderFacts answers the questions about RimArcho's folders (ownDir, downloadDir) for one
// call: each table is read from the database at most once, and each folder is worked out
// once. ManagedDirectories asks about a dozen folders on every build of Can it run, and
// most of them depend on the same few rows. It is made for one call and dropped with it,
// never kept, so a change by this or another process shows at the next call; the folders
// on disk are looked at every time. Not for concurrent use.
type folderFacts struct {
	a *App
	// all: every "cfg:" and "directory." value, read together (readAll); nil: one at a time
	all map[string]string

	sources, envs, counts func() // each reads once
	ss                    []*source.Source
	ssErr                 error
	es                    []*env.Environment
	esErr                 error
	live                  map[string]int
	liveErr               error

	own      map[ownFolder]string
	download map[downloadFolder]string
}

func (a *App) folders() *folderFacts {
	f := &folderFacts{a: a, own: map[ownFolder]string{}, download: map[downloadFolder]string{}}
	f.sources = onceRead(func() { f.ss, f.ssErr = a.Store.AllSources() })
	f.envs = onceRead(func() { f.es, f.esErr = a.Store.Envs() })
	f.counts = onceRead(func() { f.live, f.liveErr = a.Store.LiveCounts() })
	return f
}

func onceRead(read func()) func() {
	done := false
	return func() {
		if !done {
			done = true
			read()
		}
	}
}

// readAll reads every value the folders ask for with one query, for a caller that asks
// about all of them; a failed read leaves them to be read one at a time.
func (f *folderFacts) readAll() {
	if all, err := f.a.Store.MetaWithPrefix("cfg:", "directory."); err == nil {
		f.all = all
	}
}

// meta is a "cfg:" or "directory." value.
func (f *folderFacts) meta(key string) string {
	if f.all != nil {
		return f.all[key]
	}
	return f.a.storeMeta(key)
}

func (f *folderFacts) allSources() ([]*source.Source, error) {
	f.sources()
	return f.ss, f.ssErr
}

func (f *folderFacts) allEnvs() ([]*env.Environment, error) {
	f.envs()
	return f.es, f.esErr
}

func (f *folderFacts) liveCounts() (map[string]int, error) {
	f.counts()
	return f.live, f.liveErr
}

func (f *folderFacts) localDir() string {
	if p := f.meta("cfg:local.dir"); p != "" {
		return p
	}
	return f.a.defaultLocalDir()
}

func (f *folderFacts) sourceDir() string {
	if p := f.meta("cfg:source.dir"); p != "" {
		return p
	}
	return filepath.Join(f.localDir(), "source")
}

func (f *folderFacts) steamCMDDir() string {
	if p := f.meta("cfg:steamcmd.path"); p != "" {
		return filepath.Dir(p)
	}
	return filepath.Join(f.localDir(), "steamcmd")
}

func (f *folderFacts) saveBackupDir() string {
	if v := f.meta("cfg:" + saveBackupKey); v != "" {
		return v
	}
	return f.a.defaultSaveBackupDir()
}
