package app

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

// Different flights (even a CLI and a window) can target one cache file.
// Lock only the read/compare/replace, never a network request. Keep the
// lock file in place so all processes lock the same inode. Cache writes
// are best effort if the home is read-only or another process stalls.
var workshopCommitMu sync.Mutex

func (a *App) commitWorkshopCache(write func()) {
	if a.Home == "" {
		return
	}
	workshopCommitMu.Lock()
	defer workshopCommitMu.Unlock()
	dir := a.cacheDir("steam")
	if os.MkdirAll(dir, 0o755) != nil {
		return
	}
	path := filepath.Join(dir, "workshop.lock")
	for attempt := 0; attempt < 6; attempt++ {
		if unlock, ok := lockUpdate(path); ok {
			defer unlock()
			write()
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Detached readers of the same home share public requests, never another
// home's cache, a different endpoint or a test's private transport.
type workshopScope struct {
	network   netcfg.Generation
	home, api string
	client    *http.Client
}

// A detached reader may be reused with new settings before revalidation
// completes. Snapshot only the options needed by steamDo and the disk cache.
func (a *App) workshopReader() *App {
	return &App{Home: a.Home, SteamAPI: a.SteamAPI, WorkshopSearch: a.WorkshopSearch,
		HTTP: a.HTTP, Now: a.Now, Store: a.Store, SelfUpdateAPI: a.SelfUpdateAPI,
		borrowedSteam: a.workshopSession(), SelfVersion: a.SelfVersion, SelfProgram: a.SelfProgram}
}

type workshopReadKey struct {
	workshopScope
	id string
}

type workshopRead[T any] struct {
	d   T
	err error
}

type workshopFlight[T any] struct {
	background bool
	ids        []string
	readers    int
	cancel     context.CancelFunc
	done       chan struct{}
	result     map[string]workshopRead[T]
}

type workshopReads[T any] struct {
	mu      sync.Mutex
	active  map[workshopReadKey]*workshopFlight[T]
	pending map[workshopScope]*workshopFlight[T]
}

// A window can wait for the refresh notification while showing the old
// answer. Queue that work with detached revalidations, not visible misses.
type workshopRecheckKey struct{}

func workshopRecheck(ctx context.Context) context.Context {
	return context.WithValue(ctx, workshopRecheckKey{}, true)
}

// run joins in-flight IDs and packs new ones into a short collection window.
// A background refresh owns a reader until completion. Other readers can
// leave independently, including the caller that started the HTTP request.
func (g *workshopReads[T]) run(ctx context.Context, a *App, ids []string, limit int, background bool,
	load func(context.Context, []string) map[string]workshopRead[T]) map[string]workshopRead[T] {
	scope := workshopScope{netcfg.NetworkGeneration(), a.Home, a.SteamAPI, a.HTTP}
	out := make(map[string]workshopRead[T], len(ids))
	if err := ctx.Err(); err != nil {
		for _, id := range ids {
			out[id] = workshopRead[T]{err: err}
		}
		return out
	}
	wait := make(map[*workshopFlight[T]][]string)
	waitForRefresh, _ := ctx.Value(workshopRecheckKey{}).(bool)
	lowPriority := background || waitForRefresh
	if lowPriority {
		ctx = netcfg.WithPriority(ctx, netcfg.PriorityBackground)
	}
	g.mu.Lock()
	if g.active == nil {
		g.active = make(map[workshopReadKey]*workshopFlight[T])
		g.pending = make(map[workshopScope]*workshopFlight[T])
	}
	// Keep a full update-check chunk together so a single transport failure
	// is retried by one caller, not split across adjacent chunks.
	if len(ids) >= limit {
		delete(g.pending, scope)
	}
	for _, id := range ids {
		k := workshopReadKey{scope, id}
		f := g.active[k]
		if f == nil {
			f = g.pending[scope]
			// A new visible ID should not queue behind a stale refresh, nor
			// should new background IDs ride a visible request's priority.
			if f == nil || f.background != lowPriority {
				// Keep scheduler hints, not the first reader's lifetime.
				work, cancel := context.WithTimeout(context.WithoutCancel(ctx), 45*time.Second)
				f = &workshopFlight[T]{background: lowPriority, cancel: cancel, done: make(chan struct{})}
				g.pending[scope] = f
				go g.send(work, scope, f, limit, load)
			}
			f.ids = append(f.ids, id)
			g.active[k] = f
			if len(f.ids) == limit {
				delete(g.pending, scope)
			}
		}
		if wait[f] == nil {
			f.readers++
		}
		wait[f] = append(wait[f], id)
	}
	g.mu.Unlock()
	if background {
		return nil
	}
	for f, keys := range wait {
		select {
		case <-f.done:
			for _, id := range keys {
				out[id] = f.result[id]
			}
		case <-ctx.Done():
			g.mu.Lock()
			f.readers--
			if f.readers == 0 {
				g.forget(scope, f)
				f.cancel()
			}
			g.mu.Unlock()
			for _, id := range keys {
				out[id] = workshopRead[T]{err: ctx.Err()}
			}
		}
	}
	return out
}

func (g *workshopReads[T]) send(ctx context.Context, scope workshopScope, f *workshopFlight[T], limit int,
	load func(context.Context, []string) map[string]workshopRead[T]) {
	defer f.cancel()
	if limit > 1 {
		select {
		case <-time.After(8 * time.Millisecond):
		case <-ctx.Done():
		}
	}
	g.mu.Lock()
	if g.pending[scope] == f {
		delete(g.pending, scope)
	}
	g.mu.Unlock()
	if ctx.Err() == nil {
		f.result = load(ctx, f.ids)
	} else {
		f.result = make(map[string]workshopRead[T])
		for _, id := range f.ids {
			f.result[id] = workshopRead[T]{err: ctx.Err()}
		}
	}
	g.mu.Lock()
	g.forget(scope, f)
	close(f.done)
	g.mu.Unlock()
}

// Called under mu. A replacement may already own a cancelled flight's keys.
func (g *workshopReads[T]) forget(scope workshopScope, f *workshopFlight[T]) {
	if g.pending[scope] == f {
		delete(g.pending, scope)
	}
	for _, id := range f.ids {
		k := workshopReadKey{scope, id}
		if g.active[k] == f {
			delete(g.active, k)
		}
	}
}

// A community page has no bulk endpoint, but still shares one read and cache fill.
func (g *workshopReads[T]) one(ctx context.Context, a *App, key string, background bool, load func(context.Context) (T, error)) (T, error) {
	got := g.run(ctx, a, []string{key}, 1, background, func(work context.Context, _ []string) map[string]workshopRead[T] {
		d, err := load(work)
		return map[string]workshopRead[T]{key: {d, err}}
	})
	return got[key].d, got[key].err
}
