package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/buildinfo"
)

// The reference index after a check (06 §5, 18 §2). Only the Game log's attribution reads
// it, so a check gives its result without it, and a program that stays open (the window, the
// terminal interface, the MCP server) has a background child (`archo analyze --index`) build
// it next. A one-shot command starts nothing: the log query that needs the index builds it.

// RefBuilds is the index build that follows a program's checks; its sessions share it
// (ReadOptions). At most one runs: a new check stops the one before, whose list is no longer
// the newest and whose reading would slow the check down. Its methods do nothing on nil.
type RefBuilds struct {
	mu     sync.Mutex
	run    *refRun
	closed bool
	jobs   sync.WaitGroup
}

type refRun struct{ cancel context.CancelFunc }

// Stop ends the running build: a check begins. Nothing of it is kept.
func (r *RefBuilds) Stop() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stopLocked()
}

func (r *RefBuilds) stopLocked() {
	if r.run != nil {
		r.run.cancel()
		r.run = nil
	}
}

// Start builds the index of the list that from names, after its check, in place of a build
// still running. done (may be nil) hears the end: built, failed or stopped. from is the caller's copy (AnalyzeFrom): only its options are read.
func (r *RefBuilds) Start(from *App, exe string, done func()) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	r.stopLocked()
	ctx, cancel := context.WithCancel(context.Background())
	run := &refRun{cancel}
	r.run = run
	r.jobs.Add(1)
	go func() {
		defer r.jobs.Done()
		defer cancel()
		from.buildRefIndexAside(ctx, exe) // a failure leaves it to the query that needs it
		r.mu.Lock()
		if r.run == run {
			r.run = nil
		}
		r.mu.Unlock()
		if done != nil {
			done()
		}
	}()
}

// Busy reports whether a build runs: who needs the index waits for it and builds none.
func (r *RefBuilds) Busy() bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.run != nil
}

func (r *RefBuilds) isClosed() bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.closed
}

// Close stops the build and everyone who waits for it or builds the index themselves.
func (r *RefBuilds) Close() {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.closed = true
	r.stopLocked()
	r.mu.Unlock()
	r.jobs.Wait()
}

// buildRefIndexAside runs RefIndexRunner, by default the background child, which ends with
// ctx and when RimArcho updates itself (backgroundHelpers).
func (a *App) buildRefIndexAside(ctx context.Context, exe string) error {
	if a.RefIndexRunner != nil {
		return a.RefIndexRunner(ctx, a)
	}
	exe, err := savesIndexExe(exe) // never a test binary
	if err != nil {
		return err
	}
	args := []string{"analyze", "--index", "--background"}
	if a.PlanName != "" {
		args = append(args, "--open-plan", a.PlanName)
	}
	if a.GameVersion != "" {
		args = append(args, "--game-version", a.GameVersion)
	}
	out, err := childProgress(ctx, exe, a.Home, a.EnvName, args, nil)
	if err != nil && ctx.Err() == nil {
		log.Printf("reference index after the check: %v: %s", err, strings.TrimSpace(out))
	}
	return err
}

// BuildRefIndex is the child's work: the index of the current list, built unless it is there.
// It returns how many files the index covers.
func (a *App) BuildRefIndex() (files int, err error) {
	st, err := a.analysisLoadout()
	if err != nil {
		return 0, err
	}
	began := time.Now()
	x, err := a.RefIndex(st)
	if err != nil {
		return 0, err
	}
	b := RefIndexBuild{Version: buildinfo.Version, Ms: time.Since(began).Milliseconds(), Files: len(x.files), Read: x.read}
	if cpu, ok := processCPU(); ok {
		b.CPUMs = msSince(cpu, 0)
	}
	if x.built {
		a.saveRefIndexBuild(b)
	}
	return len(x.files), nil
}

// refBuildMeta holds the newest RefIndexBuild (JSON).
const refBuildMeta = "check:index"

// RefIndexBuild is what the newest build of the reference index after a check took: it runs
// after the check's row and report, so the next slow-check report carries it (16 §2.14).
type RefIndexBuild struct {
	Version string `json:"version"` // RimArcho's, which built it
	Ms      int64  `json:"ms"`
	CPUMs   *int64 `json:"cpu_ms,omitempty"` // its whole process
	Files   int    `json:"files"`            // in the index
	Read    int    `json:"read"`             // of Files, those read; the others come from an earlier index
}

func (a *App) saveRefIndexBuild(b RefIndexBuild) {
	j, err := json.Marshal(b)
	if err == nil {
		err = a.Store.SetMeta(refBuildMeta, string(j))
	}
	if err != nil {
		log.Printf("reference index: %v", err)
	}
}

// LastRefIndexBuild is the newest build by this version.
func (a *App) LastRefIndexBuild() (b RefIndexBuild, ok bool) {
	if a.Store == nil || json.Unmarshal([]byte(a.Store.Meta(refBuildMeta)), &b) != nil || b.Version != buildinfo.Version {
		return RefIndexBuild{}, false
	}
	return b, true
}

// ErrRefIndexBuilding: the log needs the reference index, and another process was still
// building it after App.RefIndexWait or AnalyzeWait, the reader leaves it to others
// (NoRefIndexWait), or the program is closing.
var ErrRefIndexBuilding = errors.New("the index of Def references this log needs is still being built in the background; call again in a few seconds")

// NoRefIndexWait as App.RefIndexWait: an index that is not there is neither waited for nor
// built.
const NoRefIndexWait = time.Nanosecond

const refIndexPoll = 50 * time.Millisecond

// awaitRefIndex returns the index at path once it is there, or the right to build it
// (x nil): one process builds at a time, the others wait for it, as long as RefIndexWait or
// else AnalyzeWait says (0: until it ends). The lock goes with its process, so a stopped build blocks nobody.
func (a *App) awaitRefIndex(path, key string) (x *refIndex, release func(), err error) {
	wait := cmp.Or(a.RefIndexWait, a.AnalyzeWait)
	if wait == NoRefIndexWait {
		return nil, nil, ErrRefIndexBuilding // RefIndex has just looked
	}
	start := time.Now()
	for {
		building := a.Refs.Busy()
		var unlock func()
		var lerr error
		if !building {
			if os.MkdirAll(filepath.Dir(path), 0o755) == nil {
				unlock, lerr = lockSourceLibraryFile(filepath.Join(filepath.Dir(path), "build.lock"), true)
			}
			building = lerr != nil && sourceLockBusy(lerr)
		}
		// what a build that ended meanwhile wrote
		if x, err := readRefIndex(path, key); err == nil {
			if unlock != nil {
				unlock()
			}
			return x, nil, nil
		}
		if a.Refs.isClosed() {
			if unlock != nil {
				unlock()
			}
			return nil, nil, ErrRefIndexBuilding
		}
		if !building {
			if unlock == nil {
				unlock = func() {} // no lock to be had (a read-only folder): build without it
			}
			return nil, unlock, nil
		}
		if wait > 0 && time.Since(start) >= wait {
			return nil, nil, ErrRefIndexBuilding
		}
		time.Sleep(refIndexPoll)
	}
}
